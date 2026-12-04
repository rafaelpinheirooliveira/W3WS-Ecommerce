package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"marketplace/ingestion/internal/catalog"
)

func testRouter() http.Handler {
	st := catalog.NewMemoryStore()
	_ = st.Upsert(context.Background(), []catalog.Offer{
		{Supplier: "A", Ref: "A-1", EAN: "111", Name: "Leite", Brand: "Mimosa", Available: true},
		{Supplier: "B", Ref: "B-1", EAN: "111", Name: "Milk", Brand: "Mimosa"},
		{Supplier: "B", Ref: "B-2", Name: "Sem EAN", Brand: "X"},
	})
	return NewRouter(st, slog.New(slog.NewJSONHandler(io.Discard, nil)))
}

func get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	testRouter().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func TestHealth(t *testing.T) {
	if code, _ := get(t, "/health"); code != http.StatusOK {
		t.Fatalf("health devolveu %d", code)
	}
}

func TestListFilters(t *testing.T) {
	code, body := get(t, "/api/v1/offers?ean=111")
	if code != 200 || body["total"].(float64) != 2 {
		t.Fatalf("ean=111 devia dar 2 ofertas, deu %v (%d)", body["total"], code)
	}
	_, body = get(t, "/api/v1/offers?supplier=b")
	if body["total"].(float64) != 2 {
		t.Errorf("supplier=b devia dar 2, deu %v", body["total"])
	}
	_, body = get(t, "/api/v1/offers?limit=1")
	if len(body["items"].([]any)) != 1 || body["total"].(float64) != 3 {
		t.Errorf("paginação errada: %v", body)
	}
}

func TestListEmptyIsArray(t *testing.T) {
	_, body := get(t, "/api/v1/offers?ean=000")
	if items, ok := body["items"].([]any); !ok || len(items) != 0 {
		t.Errorf("sem resultados devia devolver [], obtido %v", body["items"])
	}
}

func TestBadParams(t *testing.T) {
	for _, p := range []string{"?supplier=C", "?limit=0", "?limit=abc", "?limit=9999", "?offset=-1"} {
		if code, _ := get(t, "/api/v1/offers"+p); code != http.StatusBadRequest {
			t.Errorf("%s devia dar 400, deu %d", p, code)
		}
	}
}

func TestGetOffer(t *testing.T) {
	if code, body := get(t, "/api/v1/offers/A-1"); code != 200 || body["name"] != "Leite" {
		t.Errorf("A-1 mal devolvida: %d %v", code, body)
	}
	if code, _ := get(t, "/api/v1/offers/nao-existe"); code != http.StatusNotFound {
		t.Errorf("referência inexistente devia dar 404, deu %d", code)
	}
}

// failingRepo simula uma base de dados em baixo: todas as operações falham.
type failingRepo struct{ catalog.Repository }

func (failingRepo) List(context.Context, catalog.Filter, int, int) ([]catalog.Offer, int, error) {
	return nil, 0, errors.New("pq: password authentication failed for user ingestion")
}
func (failingRepo) Get(context.Context, string) (catalog.Offer, bool, error) {
	return catalog.Offer{}, false, errors.New("boom")
}
func (failingRepo) Stats(context.Context) (map[string]catalog.SupplierStats, error) {
	return nil, errors.New("boom")
}
func (failingRepo) Ping(context.Context) error { return errors.New("down") }

func TestStorageFailures(t *testing.T) {
	h := NewRouter(failingRepo{}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	for path, want := range map[string]int{
		"/health":            http.StatusServiceUnavailable,
		"/api/v1/offers":     http.StatusInternalServerError,
		"/api/v1/offers/A-1": http.StatusInternalServerError,
		"/api/v1/stats":      http.StatusInternalServerError,
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Errorf("%s: esperado %d, obtido %d", path, want, w.Code)
		}
		// o erro interno (que menciona o utilizador da base de dados) não pode chegar ao cliente
		if strings.Contains(w.Body.String(), "password") || strings.Contains(w.Body.String(), "boom") {
			t.Errorf("%s: detalhe interno exposto ao cliente: %s", path, w.Body.String())
		}
	}
}
