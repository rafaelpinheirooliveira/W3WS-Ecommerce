package service

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"marketplace/semantic/internal/fuseki"
	"marketplace/semantic/internal/ingest"
)

type fakeFuseki struct {
	mu     sync.Mutex
	bodies [][]byte
	graphs map[string]string
	fail   bool
}

func (f *fakeFuseki) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}
	if r.Method == http.MethodPut {
		b, _ := io.ReadAll(r.Body)
		if r.URL.RawQuery == "default" {
			f.bodies = append(f.bodies, b)
		} else {
			f.graphs[r.URL.Query().Get("graph")] = string(b)
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_, _ = w.Write([]byte(`{"head":{"vars":["n"]},"results":{"bindings":[{"n":{"type":"literal","value":"3","datatype":"http://www.w3.org/2001/XMLSchema#integer"}}]}}`))
}

func setup(t *testing.T, ontology string) (*Service, *fakeFuseki, *httptest.Server) {
	t.Helper()
	fx := &fakeFuseki{graphs: map[string]string{}}
	fs := httptest.NewServer(http.HandlerFunc(fx.handler))
	t.Cleanup(fs.Close)
	ing := httptest.NewServer(http.FileServer(http.Dir("../../testdata")))
	t.Cleanup(ing.Close)
	// o ingestion real responde em /api/v1/offers; aqui servimos o ficheiro da fixture
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/offers", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := os.ReadFile("../../testdata/offers.json")
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	im := httptest.NewServer(mux)
	t.Cleanup(im.Close)

	svc := New(ingest.NewClient(im.URL), fuseki.NewClient(fs.URL+"/ds"), ontology,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	return svc, fx, im
}

func TestLoadIsIdempotentAndReportsStats(t *testing.T) {
	ttl := filepath.Join(t.TempDir(), "o.ttl")
	_ = os.WriteFile(ttl, []byte("@prefix : <urn:x#> . :a a :B ."), 0o644)
	svc, fx, _ := setup(t, ttl)

	st, err := svc.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !st.Loaded || st.Offers != 16 || st.Products != 11 || st.ByGTIN != 13 || st.ByFuzzy != 1 || st.Ambiguous != 1 || st.Unmatched != 1 {
		t.Errorf("estado inesperado: %+v", st)
	}
	if !st.OntologyIn || fx.graphs[OntologyGraph] == "" {
		t.Error("a ontologia devia ter sido carregada num grafo com nome")
	}
	if len(st.Warnings) != 1 {
		t.Errorf("devia haver o aviso da categoria DAI-99: %v", st.Warnings)
	}

	if _, err := svc.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fx.bodies) != 2 || string(fx.bodies[0]) != string(fx.bodies[1]) {
		t.Error("duas cargas seguidas têm de enviar exatamente o mesmo RDF (idempotente)")
	}
	if rep := svc.Report(); len(rep.Matches) != 1 || len(rep.Ambiguous) != 1 {
		t.Errorf("relatório de reconciliação: %+v", rep)
	}
}

func TestMissingOntologyIsNotFatal(t *testing.T) {
	svc, _, _ := setup(t, "/nao/existe.ttl")
	st, err := svc.Load(context.Background())
	if err != nil || !st.Loaded || st.OntologyIn {
		t.Fatalf("sem ontologia devia carregar os dados na mesma: %+v %v", st, err)
	}
}

func TestFusekiFailureIsReported(t *testing.T) {
	svc, fx, _ := setup(t, "")
	fx.fail = true
	if _, err := svc.Load(context.Background()); err == nil {
		t.Fatal("devia falhar quando o Fuseki devolve erro")
	}
	if svc.Status().Loaded || svc.Status().LastError == "" {
		t.Errorf("o estado devia mostrar o erro: %+v", svc.Status())
	}
}

func TestIngestionDown(t *testing.T) {
	svc := New(ingest.NewClient("http://127.0.0.1:1"), fuseki.NewClient("http://127.0.0.1:1/ds"), "",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := svc.Load(context.Background()); err == nil {
		t.Fatal("devia falhar sem ingestion")
	}
}

func TestRunParsesResults(t *testing.T) {
	svc, _, _ := setup(t, "")
	res, err := svc.Run(context.Background(), "SELECT ?n WHERE {}")
	if err != nil || len(res.Rows) != 1 || res.Rows[0]["n"] != int64(3) {
		t.Fatalf("resultado: %+v %v", res, err)
	}
}
