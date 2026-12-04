package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"marketplace/gateway/internal/auth"
)

const secret = "0123456789abcdef0123456789abcdef"

func init() { gin.SetMode(gin.TestMode) }

func makeToken(t *testing.T, key string, m jwt.SigningMethod, sub, role string, exp *time.Time) string {
	t.Helper()
	c := auth.Claims{Role: role, RegisteredClaims: jwt.RegisteredClaims{Subject: sub}}
	if exp != nil {
		c.ExpiresAt = jwt.NewNumericDate(*exp)
	}
	var k any = []byte(key)
	if m == jwt.SigningMethodNone {
		k = jwt.UnsafeAllowNoneSignatureType
	}
	s, err := jwt.NewWithClaims(m, c).SignedString(k)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// fixture: serviço interno falso que guarda o último pedido recebido.
type fixture struct {
	gw       *httptest.Server
	upstream *httptest.Server
	last     *http.Request
	calls    int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{}
	f.upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		f.last = r.Clone(r.Context())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(f.upstream.Close)

	v, err := auth.NewVerifier(secret)
	if err != nil {
		t.Fatal(err)
	}
	target, _ := url.Parse(f.upstream.URL)
	f.gw = httptest.NewServer(New(Config{
		Verifier: v,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Routes: []Route{
			{Method: http.MethodGet, Path: "/api/v1/offers", Target: target},
			{Method: http.MethodGet, Path: "/api/v1/offers/:ref", Target: target},
			{Method: http.MethodGet, Path: "/api/v1/public", Target: target, Public: true},
		},
	}))
	t.Cleanup(f.gw.Close)
	return f
}

// do faz um pedido HTTP real ao gateway (um servidor de teste a sério, porque o
// proxy precisa de um ResponseWriter verdadeiro e não do ResponseRecorder).
func (f *fixture) do(method, path string, hdr map[string]string) *http.Response {
	req, err := http.NewRequest(method, f.gw.URL+path, nil)
	if err != nil {
		panic(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	_ = resp.Body.Close()
	return resp
}

func bearer(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

func TestHealthIsPublic(t *testing.T) {
	f := newFixture(t)
	if w := f.do("GET", "/health", nil); w.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", w.StatusCode)
	}
}

func TestRejectsInvalidTokens(t *testing.T) {
	future := time.Now().Add(time.Hour)
	past := time.Now().Add(-time.Hour)
	cases := map[string]map[string]string{
		"sem cabeçalho":     nil,
		"esquema Basic":     {"Authorization": "Basic abc"},
		"lixo":              bearer("não.é.jwt"),
		"segredo errado":    bearer(makeToken(t, "outro-segredo-outro-segredo-outro!", jwt.SigningMethodHS256, "u1", "buyer", &future)),
		"expirado":          bearer(makeToken(t, secret, jwt.SigningMethodHS256, "u1", "buyer", &past)),
		"sem exp":           bearer(makeToken(t, secret, jwt.SigningMethodHS256, "u1", "buyer", nil)),
		"algoritmo HS384":   bearer(makeToken(t, secret, jwt.SigningMethodHS384, "u1", "buyer", &future)),
		"alg none":          bearer(makeToken(t, "", jwt.SigningMethodNone, "u1", "admin", &future)),
		"role desconhecido": bearer(makeToken(t, secret, jwt.SigningMethodHS256, "u1", "superuser", &future)),
		"sem sub":           bearer(makeToken(t, secret, jwt.SigningMethodHS256, "", "buyer", &future)),
	}
	for name, hdr := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			w := f.do("GET", "/api/v1/offers", hdr)
			if w.StatusCode != http.StatusUnauthorized {
				t.Fatalf("esperado 401, obtido %d", w.StatusCode)
			}
			if f.calls != 0 {
				t.Fatal("o pedido não devia chegar ao serviço interno")
			}
		})
	}
}

func TestValidTokenIsProxiedWithIdentity(t *testing.T) {
	f := newFixture(t)
	exp := time.Now().Add(time.Hour)
	tok := makeToken(t, secret, jwt.SigningMethodHS256, "u42", "buyer", &exp)

	hdr := bearer(tok)
	hdr["X-User-Role"] = "admin" // tentativa de falsificação
	hdr["X-User-Id"] = "outro"
	w := f.do("GET", "/api/v1/offers?brand=Mimosa", hdr)

	if w.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", w.StatusCode)
	}
	if f.last.URL.RequestURI() != "/api/v1/offers?brand=Mimosa" {
		t.Errorf("caminho/query alterados: %s", f.last.URL.RequestURI())
	}
	if got := f.last.Header.Get("X-User-Id"); got != "u42" {
		t.Errorf("X-User-Id = %q, esperado u42", got)
	}
	if got := f.last.Header.Get("X-User-Role"); got != "buyer" {
		t.Errorf("X-User-Role = %q, esperado buyer (o valor falsificado devia ser ignorado)", got)
	}
	if f.last.Header.Get("Authorization") != "" {
		t.Error("o token não devia seguir para o serviço interno")
	}
	if f.last.Header.Get("X-Request-Id") == "" || w.Header.Get("X-Request-Id") == "" {
		t.Error("falta X-Request-Id")
	}
}

func TestPathParamRoute(t *testing.T) {
	f := newFixture(t)
	exp := time.Now().Add(time.Hour)
	w := f.do("GET", "/api/v1/offers/A-123", bearer(makeToken(t, secret, jwt.SigningMethodHS256, "u1", "buyer", &exp)))
	if w.StatusCode != http.StatusOK || f.last.URL.Path != "/api/v1/offers/A-123" {
		t.Fatalf("código %d, caminho %v", w.StatusCode, f.last)
	}
}

func TestPublicRouteStripsSpoofedIdentity(t *testing.T) {
	f := newFixture(t)
	w := f.do("GET", "/api/v1/public", map[string]string{"X-User-Role": "admin"})
	if w.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", w.StatusCode)
	}
	if f.last.Header.Get("X-User-Role") != "" {
		t.Error("cabeçalho de identidade falsificado chegou ao serviço interno")
	}
}

func TestUnlistedRouteAndMethod(t *testing.T) {
	f := newFixture(t)
	exp := time.Now().Add(time.Hour)
	hdr := bearer(makeToken(t, secret, jwt.SigningMethodHS256, "u1", "admin", &exp))
	if w := f.do("GET", "/api/v1/interno", hdr); w.StatusCode != http.StatusNotFound {
		t.Errorf("rota não listada: esperado 404, obtido %d", w.StatusCode)
	}
	if w := f.do("DELETE", "/api/v1/offers", hdr); w.StatusCode == http.StatusOK || f.calls != 0 {
		t.Errorf("método não listado chegou ao serviço (código %d)", w.StatusCode)
	}
}

func TestUpstreamDownGives502(t *testing.T) {
	f := newFixture(t)
	f.upstream.Close()
	exp := time.Now().Add(time.Hour)
	w := f.do("GET", "/api/v1/offers", bearer(makeToken(t, secret, jwt.SigningMethodHS256, "u1", "buyer", &exp)))
	if w.StatusCode != http.StatusBadGateway {
		t.Fatalf("esperado 502, obtido %d", w.StatusCode)
	}
}

func TestShortSecretRejected(t *testing.T) {
	if _, err := auth.NewVerifier("curto"); err == nil {
		t.Fatal("um segredo curto devia ser recusado")
	}
}
