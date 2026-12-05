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

	"marketplace/semantic/internal/reconcile"
	"marketplace/semantic/internal/service"
	"marketplace/semantic/internal/sparql"
)

type fakeBackend struct {
	runErr  error
	pingErr error
	loadErr error
	lastQ   string
}

func (f *fakeBackend) Load(context.Context) (service.Status, error) {
	return service.Status{Loaded: true, Offers: 16}, f.loadErr
}
func (f *fakeBackend) Status() service.Status { return service.Status{Loaded: true} }
func (f *fakeBackend) Report() reconcile.Result {
	return reconcile.Result{Matches: []reconcile.Match{{Ref: "B-7003"}}}
}
func (f *fakeBackend) Ping(context.Context) error { return f.pingErr }
func (f *fakeBackend) Run(_ context.Context, q string) (sparql.Result, error) {
	f.lastQ = q
	if f.runErr != nil {
		return sparql.Result{}, f.runErr
	}
	return sparql.Result{Vars: []string{"n"}, Rows: []map[string]any{{"n": int64(3)}}}, nil
}

func call(h http.Handler, method, path, role, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if role != "" {
		req.Header.Set("X-User-Role", role)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func newAPI(be *fakeBackend) http.Handler {
	return New(be, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestListAndRunPredefinedQuery(t *testing.T) {
	be := &fakeBackend{}
	h := newAPI(be)

	w := call(h, "GET", "/api/v1/semantic/queries", "buyer", "")
	var list struct{ Queries []sparql.Query }
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if w.Code != 200 || len(list.Queries) < 5 {
		t.Fatalf("lista: %d %s", w.Code, w.Body)
	}
	if list.Queries[0].Text != "" {
		t.Error("a lista não devia incluir o texto das consultas")
	}

	id := list.Queries[0].ID
	w = call(h, "GET", "/api/v1/semantic/queries/"+id, "buyer", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"count":1`) || !strings.Contains(be.lastQ, "SELECT") {
		t.Errorf("executar %s: %d %s", id, w.Code, w.Body)
	}
	if w := call(h, "GET", "/api/v1/semantic/queries/nao-existe", "buyer", ""); w.Code != 404 {
		t.Errorf("consulta inexistente: esperado 404, obtido %d", w.Code)
	}
}

func TestAdminOnlyRoutes(t *testing.T) {
	h := newAPI(&fakeBackend{})
	for _, tc := range []struct{ method, path, body string }{
		{"POST", "/api/v1/semantic/reload", ""},
		{"POST", "/api/v1/semantic/sparql", `{"query":"SELECT * WHERE {?s ?p ?o}"}`},
	} {
		for _, role := range []string{"", "buyer", "ADMIN"} {
			if w := call(h, tc.method, tc.path, role, tc.body); w.Code != http.StatusForbidden {
				t.Errorf("%s com papel %q: esperado 403, obtido %d", tc.path, role, w.Code)
			}
		}
		if w := call(h, tc.method, tc.path, "admin", tc.body); w.Code != http.StatusOK {
			t.Errorf("%s como admin: esperado 200, obtido %d: %s", tc.path, w.Code, w.Body)
		}
	}
}

func TestFreeQueryIsValidated(t *testing.T) {
	be := &fakeBackend{}
	h := newAPI(be)
	bad := []string{
		`{"query":"SELECT * WHERE { SERVICE <http://x> { ?s ?p ?o } }"}`,
		`{"query":"DROP ALL"}`,
		`{"query":"SELECT * WHERE {?s ?p ?o}","extra":1}`,
		`não é json`,
	}
	for _, b := range bad {
		if w := call(h, "POST", "/api/v1/semantic/sparql", "admin", b); w.Code != http.StatusBadRequest {
			t.Errorf("%s: esperado 400, obtido %d", b, w.Code)
		}
	}
	if be.lastQ != "" {
		t.Error("uma consulta recusada nunca pode chegar ao Fuseki")
	}
}

func TestErrorsDoNotLeak(t *testing.T) {
	be := &fakeBackend{runErr: errors.New("fuseki: 10.0.0.7 SEGREDO")}
	h := newAPI(be)
	id := sparql.Predefined()[0].ID
	w := call(h, "GET", "/api/v1/semantic/queries/"+id, "buyer", "")
	if w.Code != 500 || strings.Contains(w.Body.String(), "SEGREDO") || strings.Contains(w.Body.String(), "10.0.0.7") {
		t.Errorf("erro interno vazou detalhes: %d %s", w.Code, w.Body)
	}
	w = call(h, "POST", "/api/v1/semantic/sparql", "admin", `{"query":"SELECT * WHERE {?s ?p ?o}"}`)
	if w.Code != 400 || strings.Contains(w.Body.String(), "SEGREDO") {
		t.Errorf("consulta livre: %d %s", w.Code, w.Body)
	}
}

func TestReloadBusyAndHealth(t *testing.T) {
	h := newAPI(&fakeBackend{loadErr: service.ErrBusy})
	if w := call(h, "POST", "/api/v1/semantic/reload", "admin", ""); w.Code != http.StatusConflict {
		t.Errorf("carregamento em curso: esperado 409, obtido %d", w.Code)
	}
	if w := call(h, "GET", "/health", "", ""); w.Code != 200 {
		t.Errorf("health: %d", w.Code)
	}
	down := newAPI(&fakeBackend{pingErr: errors.New("down")})
	if w := call(down, "GET", "/health", "", ""); w.Code != http.StatusServiceUnavailable {
		t.Errorf("Fuseki em baixo: esperado 503, obtido %d", w.Code)
	}
	if w := call(h, "GET", "/api/v1/semantic/reconciliation", "buyer", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "B-7003") {
		t.Errorf("reconciliation: %d %s", w.Code, w.Body)
	}
}
