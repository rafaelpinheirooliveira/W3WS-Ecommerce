package fuseki

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPutDefaultReplacesDefaultGraph(t *testing.T) {
	var method, query, ctype, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, query, ctype = r.Method, r.URL.RawQuery, r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/ds/")
	if err := c.PutDefault(context.Background(), []byte("<a> <b> <c> .\n")); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut || query != "default" || ctype != "application/n-triples" || body != "<a> <b> <c> .\n" {
		t.Errorf("pedido inesperado: %s ?%s %s %q", method, query, ctype, body)
	}
}

func TestPutGraphEscapesName(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	if err := NewClient(srv.URL).PutGraph(context.Background(), "https://example.org/g", []byte("x"), "text/turtle"); err != nil {
		t.Fatal(err)
	}
	if query != "graph=https%3A%2F%2Fexample.org%2Fg" {
		t.Errorf("grafo mal codificado: %s", query)
	}
}

func TestQueryAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Header.Get("Accept") != "application/sparql-results+json" {
			t.Errorf("Accept inesperado: %s", r.Header.Get("Accept"))
		}
		if strings.Contains(r.Form.Get("query"), "ERRO") {
			http.Error(w, strings.Repeat("x", 1000), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"head":{},"boolean":true}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)

	if out, err := c.Query(context.Background(), "ASK {}"); err != nil || !strings.Contains(string(out), "boolean") {
		t.Fatalf("query: %s %v", out, err)
	}
	if err := c.Ping(context.Background()); err != nil {
		t.Errorf("ping: %v", err)
	}
	_, err := c.Query(context.Background(), "SELECT ERRO")
	if err == nil || len(err.Error()) > 400 {
		t.Errorf("o erro devia existir e vir truncado: %v", err)
	}
}

func TestUnreachableFuseki(t *testing.T) {
	if err := NewClient("http://127.0.0.1:1").Ping(context.Background()); err == nil {
		t.Error("devia falhar quando o Fuseki não responde")
	}
}
