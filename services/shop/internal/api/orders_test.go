package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"marketplace/shop/internal/auth"
	"marketplace/shop/internal/catalog"
	"marketplace/shop/internal/orders"
	"marketplace/shop/internal/users"
)

type fakeCatalog struct {
	offers map[string]catalog.Offer
	err    error
}

func (f fakeCatalog) Offer(_ context.Context, ref string) (catalog.Offer, error) {
	if f.err != nil {
		return catalog.Offer{}, f.err
	}
	o, ok := f.offers[ref]
	if !ok {
		return catalog.Offer{}, catalog.ErrNotFound
	}
	return o, nil
}

func intp(n int) *int { return &n }

func testCatalog() fakeCatalog {
	vat := 6.0
	return fakeCatalog{offers: map[string]catalog.Offer{
		"A-00001": {Supplier: "A", Ref: "A-00001", Name: "Leite A", PriceExclVat: 0.6604, VatRate: &vat, Stock: intp(10), Available: true},
		"B-7001":  {Supplier: "B", Ref: "B-7001", Name: "Leite B", PriceExclVat: 0.65, Available: true}, // sem IVA nem stock
		"A-00004": {Supplier: "A", Ref: "A-00004", Name: "Leite esgotado", PriceExclVat: 0.58, Stock: intp(0), Available: false},
	}}
}

type env struct {
	h      http.Handler
	alice  string
	bob    string
	admin  string
	orders *orders.MemoryStore
}

func newEnv(t *testing.T, cat catalog.Source) env {
	t.Helper()
	us, os := users.NewMemoryStore(), orders.NewMemoryStore()
	iss, _ := auth.NewIssuer(secret, time.Hour)
	h, err := New(Deps{Users: us, Orders: os, Catalog: cat, Issuer: iss, BcryptCost: bcrypt.MinCost,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(id, role string) string {
		_ = us.Create(context.Background(), users.User{ID: id, Email: id + "@x.pt", Name: id, PasswordHash: "x", Role: role})
		return id
	}
	return env{h: h, alice: mk("alice", users.RoleBuyer), bob: mk("bob", users.RoleBuyer), admin: mk("root", users.RoleAdmin), orders: os}
}

func (e env) do(method, path, uid, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if uid != "" {
		req.Header.Set("X-User-Id", uid)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return w
}

const twoLines = `{"lines":[{"ref":"A-00001","quantity":2},{"ref":"B-7001","quantity":1}]}`

func TestCreateOrderUsesCatalogPrices(t *testing.T) {
	e := newEnv(t, testCatalog())
	w := e.do("POST", "/api/v1/orders", e.alice, twoLines)
	if w.Code != http.StatusCreated {
		t.Fatalf("esperado 201, obtido %d: %s", w.Code, w.Body)
	}
	m := asMap(t, w)
	// A: 0,6604 × 1,06 × 2 = 1,40 €; B: 0,65 × 1,06 (IVA por omissão 6 %) = 0,69 € → 2,09 €
	if m["status"] != "placed" || m["totalCents"] != float64(209) {
		t.Errorf("total/estado errados: %v", m)
	}
	lines := m["lines"].([]any)
	if len(lines) != 2 || lines[1].(map[string]any)["vatRate"] != float64(6) {
		t.Errorf("linhas: %v", lines)
	}
}

func TestClientCannotChoosePrice(t *testing.T) {
	e := newEnv(t, testCatalog())
	for name, body := range map[string]string{
		"preço":      `{"lines":[{"ref":"A-00001","quantity":1,"price":0.01}]}`,
		"total":      `{"lines":[{"ref":"A-00001","quantity":1}],"total":1}`,
		"utilizador": `{"lines":[{"ref":"A-00001","quantity":1}],"userId":"bob"}`,
	} {
		if w := e.do("POST", "/api/v1/orders", e.alice, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: esperado 400, obtido %d", name, w.Code)
		}
	}
	if list, _ := e.orders.ListByUser(context.Background(), e.alice, 10); len(list) != 0 {
		t.Error("não devia ter criado nenhuma encomenda")
	}
}

func TestCreateOrderValidationAndCatalogRules(t *testing.T) {
	e := newEnv(t, testCatalog())
	cases := []struct {
		name, body string
		want       int
	}{
		{"sem linhas", `{"lines":[]}`, 400},
		{"quantidade 0", `{"lines":[{"ref":"A-00001","quantity":0}]}`, 400},
		{"quantidade 100", `{"lines":[{"ref":"A-00001","quantity":100}]}`, 400},
		{"oferta repetida", `{"lines":[{"ref":"A-00001","quantity":1},{"ref":"A-00001","quantity":1}]}`, 400},
		{"ref vazia", `{"lines":[{"ref":" ","quantity":1}]}`, 400},
		{"oferta inexistente", `{"lines":[{"ref":"Z-9","quantity":1}]}`, 422},
		{"indisponível", `{"lines":[{"ref":"A-00004","quantity":1}]}`, 409},
		{"stock insuficiente", `{"lines":[{"ref":"A-00001","quantity":11}]}`, 409},
	}
	for _, c := range cases {
		if w := e.do("POST", "/api/v1/orders", e.alice, c.body); w.Code != c.want {
			t.Errorf("%s: esperado %d, obtido %d (%s)", c.name, c.want, w.Code, w.Body)
		}
	}
	if w := e.do("POST", "/api/v1/orders", "", twoLines); w.Code != http.StatusUnauthorized {
		t.Errorf("sem utilizador: esperado 401, obtido %d", w.Code)
	}
	if w := e.do("POST", "/api/v1/orders", "fantasma", twoLines); w.Code != http.StatusUnauthorized {
		t.Errorf("utilizador apagado: esperado 401, obtido %d", w.Code)
	}
}

func TestCatalogDownDoesNotLeak(t *testing.T) {
	e := newEnv(t, fakeCatalog{err: errors.New("dial tcp 10.0.0.9:8081: SEGREDO")})
	w := e.do("POST", "/api/v1/orders", e.alice, twoLines)
	if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "SEGREDO") || strings.Contains(w.Body.String(), "10.0.0.9") {
		t.Errorf("esperado 502 sem detalhes internos: %d %s", w.Code, w.Body)
	}
}

func TestOrderVisibility(t *testing.T) {
	e := newEnv(t, testCatalog())
	id := asMap(t, e.do("POST", "/api/v1/orders", e.alice, twoLines))["id"].(string)

	if w := e.do("GET", "/api/v1/orders/"+id, e.alice, ""); w.Code != 200 {
		t.Errorf("dono: %d", w.Code)
	}
	if w := e.do("GET", "/api/v1/orders/"+id, e.bob, ""); w.Code != 404 {
		t.Errorf("outro comprador devia ver 404, obtido %d", w.Code)
	}
	if w := e.do("GET", "/api/v1/orders/"+id, e.admin, ""); w.Code != 200 {
		t.Errorf("admin: %d", w.Code)
	}
	if w := e.do("GET", "/api/v1/orders/inexistente", e.alice, ""); w.Code != 404 {
		t.Errorf("inexistente: %d", w.Code)
	}
	if w := e.do("GET", "/api/v1/orders", e.bob, ""); w.Code != 200 || strings.Contains(w.Body.String(), id) {
		t.Errorf("a lista do bob não pode conter encomendas da alice: %s", w.Body)
	}
	if w := e.do("GET", "/api/v1/orders", e.alice, ""); !strings.Contains(w.Body.String(), id) {
		t.Errorf("a lista da alice devia conter a encomenda: %s", w.Body)
	}
}

func TestDeliverFlow(t *testing.T) {
	e := newEnv(t, testCatalog())
	id := asMap(t, e.do("POST", "/api/v1/orders", e.alice, twoLines))["id"].(string)

	if w := e.do("POST", "/api/v1/orders/"+id+"/deliver", e.bob, ""); w.Code != 404 {
		t.Errorf("outro utilizador não pode entregar: %d", w.Code)
	}
	if w := e.do("POST", "/api/v1/orders/"+id+"/deliver", e.admin, ""); w.Code != 404 {
		t.Errorf("nem o admin entrega encomendas alheias (a entrega é do comprador): %d", w.Code)
	}
	w := e.do("POST", "/api/v1/orders/"+id+"/deliver", e.alice, "")
	if w.Code != 200 || asMap(t, w)["status"] != "delivered" {
		t.Fatalf("entregar: %d %s", w.Code, w.Body)
	}
	if w := e.do("POST", "/api/v1/orders/"+id+"/deliver", e.alice, ""); w.Code != 409 {
		t.Errorf("segunda entrega: esperado 409, obtido %d", w.Code)
	}
}
