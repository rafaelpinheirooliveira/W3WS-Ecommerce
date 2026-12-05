package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"marketplace/shop/internal/auth"
	"marketplace/shop/internal/users"
)

const secret = "0123456789abcdef0123456789abcdef"

func init() { gin.SetMode(gin.TestMode) }

func newRouter(t *testing.T, repo users.Repository) http.Handler {
	t.Helper()
	iss, err := auth.NewIssuer(secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(Deps{
		Users: repo, Issuer: iss, BcryptCost: bcrypt.MinCost, // MinCost: testes rápidos
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func post(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func asMap(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("resposta não é JSON: %q", w.Body.String())
	}
	return m
}

const validReg = `{"email":"Ana@Exemplo.pt","password":"segredo123","name":"Ana"}`

func TestRegister(t *testing.T) {
	h := newRouter(t, users.NewMemoryStore())

	w := post(h, "/api/v1/auth/register", validReg)
	if w.Code != http.StatusCreated {
		t.Fatalf("esperado 201, obtido %d: %s", w.Code, w.Body)
	}
	m := asMap(t, w)
	if m["email"] != "ana@exemplo.pt" || m["role"] != "buyer" {
		t.Errorf("resposta inesperada: %v", m)
	}
	if strings.Contains(w.Body.String(), "hash") || strings.Contains(w.Body.String(), "segredo123") {
		t.Error("a resposta não pode conter a palavra-passe nem o hash")
	}

	// o mesmo email com outras maiúsculas é duplicado
	if w := post(h, "/api/v1/auth/register", `{"email":"ANA@exemplo.pt","password":"outrasenha1","name":"X"}`); w.Code != http.StatusConflict {
		t.Errorf("email duplicado: esperado 409, obtido %d", w.Code)
	}
}

func TestRegisterValidation(t *testing.T) {
	long := strings.Repeat("a", 73)
	cases := map[string]string{
		"email inválido":      `{"email":"ana","password":"segredo123","name":"Ana"}`,
		"email com nome":      `{"email":"Ana <ana@exemplo.pt>","password":"segredo123","name":"Ana"}`,
		"palavra-passe curta": `{"email":"a@exemplo.pt","password":"1234567","name":"Ana"}`,
		"palavra-passe >72":   `{"email":"a@exemplo.pt","password":"` + long + `","name":"Ana"}`,
		"sem nome":            `{"email":"a@exemplo.pt","password":"segredo123","name":"  "}`,
		"role no pedido":      `{"email":"a@exemplo.pt","password":"segredo123","name":"Ana","role":"admin"}`,
		"JSON inválido":       `{não é json`,
		"corpo vazio":         ``,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			repo := users.NewMemoryStore()
			if w := post(newRouter(t, repo), "/api/v1/auth/register", body); w.Code != http.StatusBadRequest {
				t.Fatalf("esperado 400, obtido %d: %s", w.Code, w.Body)
			}
			if _, err := repo.ByEmail(context.Background(), "a@exemplo.pt"); err == nil {
				t.Error("não devia ter criado o utilizador")
			}
		})
	}
}

// Valida o token como o gateway o faz: só HS256, com sub, role e exp.
func parseLikeGateway(t *testing.T, raw string) *auth.Claims {
	t.Helper()
	c := &auth.Claims{}
	tok, err := jwt.ParseWithClaims(raw, c, func(*jwt.Token) (any, error) { return []byte(secret), nil },
		jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !tok.Valid {
		t.Fatalf("token inválido para o gateway: %v", err)
	}
	if c.Subject == "" || c.ExpiresAt == nil || (c.Role != "buyer" && c.Role != "admin") {
		t.Fatalf("faltam claims: %+v", c)
	}
	return c
}

func TestLoginIssuesTokenTheGatewayAccepts(t *testing.T) {
	h := newRouter(t, users.NewMemoryStore())
	reg := asMap(t, post(h, "/api/v1/auth/register", validReg))

	w := post(h, "/api/v1/auth/login", `{"email":"ana@exemplo.pt","password":"segredo123"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", w.Code, w.Body)
	}
	m := asMap(t, w)
	if m["token_type"] != "Bearer" || m["expires_in"] != float64(3600) {
		t.Errorf("resposta inesperada: %v", m)
	}
	c := parseLikeGateway(t, m["access_token"].(string))
	if c.Subject != reg["id"] || c.Role != "buyer" {
		t.Errorf("claims erradas: %+v", c)
	}
	if time.Until(c.ExpiresAt.Time) > time.Hour+time.Minute {
		t.Error("expiração superior ao TTL")
	}
}

func TestLoginFailuresAreIndistinguishable(t *testing.T) {
	h := newRouter(t, users.NewMemoryStore())
	post(h, "/api/v1/auth/register", validReg)

	wrong := post(h, "/api/v1/auth/login", `{"email":"ana@exemplo.pt","password":"errada1234"}`)
	unknown := post(h, "/api/v1/auth/login", `{"email":"nao@exemplo.pt","password":"segredo123"}`)
	if wrong.Code != http.StatusUnauthorized || unknown.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401 nos dois, obtido %d e %d", wrong.Code, unknown.Code)
	}
	if !bytes.Equal(wrong.Body.Bytes(), unknown.Body.Bytes()) {
		t.Errorf("respostas diferentes revelam se o email existe: %q vs %q", wrong.Body, unknown.Body)
	}
	if strings.Contains(wrong.Body.String(), "access_token") {
		t.Error("não devia emitir token")
	}
}

func TestMe(t *testing.T) {
	repo := users.NewMemoryStore()
	h := newRouter(t, repo)
	reg := asMap(t, post(h, "/api/v1/auth/register", validReg))

	get := func(id string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		if id != "" {
			req.Header.Set("X-User-Id", id)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	w := get(reg["id"].(string))
	if w.Code != http.StatusOK || asMap(t, w)["email"] != "ana@exemplo.pt" {
		t.Fatalf("/me: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "hash") {
		t.Error("/me não pode expor o hash")
	}
	if w := get(""); w.Code != http.StatusUnauthorized {
		t.Errorf("sem X-User-Id: esperado 401, obtido %d", w.Code)
	}
	if w := get("utilizador-apagado"); w.Code != http.StatusUnauthorized {
		t.Errorf("utilizador inexistente: esperado 401, obtido %d", w.Code)
	}
}

// repositório que falha sempre, para provar que os erros internos não vazam.
type brokenRepo struct{ users.Repository }

func (brokenRepo) Create(context.Context, users.User) error {
	return errors.New("pq: password=SEGREDO")
}
func (brokenRepo) ByEmail(context.Context, string) (users.User, error) {
	return users.User{}, errors.New("pq: ligação recusada em 10.0.0.5")
}
func (brokenRepo) Ping(context.Context) error { return errors.New("down") }

func TestInternalErrorsAreNotLeaked(t *testing.T) {
	h := newRouter(t, brokenRepo{})
	for _, tc := range []struct{ path, body string }{
		{"/api/v1/auth/register", validReg},
		{"/api/v1/auth/login", `{"email":"a@exemplo.pt","password":"segredo123"}`},
	} {
		w := post(h, tc.path, tc.body)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("%s: esperado 500, obtido %d", tc.path, w.Code)
		}
		if strings.Contains(w.Body.String(), "SEGREDO") || strings.Contains(w.Body.String(), "10.0.0.5") {
			t.Errorf("%s: a resposta vazou detalhes internos: %s", tc.path, w.Body)
		}
	}
}

func TestHealth(t *testing.T) {
	ok := httptest.NewRecorder()
	newRouter(t, users.NewMemoryStore()).ServeHTTP(ok, httptest.NewRequest(http.MethodGet, "/health", nil))
	if ok.Code != http.StatusOK {
		t.Errorf("esperado 200, obtido %d", ok.Code)
	}
	down := httptest.NewRecorder()
	newRouter(t, brokenRepo{}).ServeHTTP(down, httptest.NewRequest(http.MethodGet, "/health", nil))
	if down.Code != http.StatusServiceUnavailable {
		t.Errorf("BD em baixo: esperado 503, obtido %d", down.Code)
	}
}
