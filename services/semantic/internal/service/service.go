// Package service orquestra o ETL: ingestion -> reconciliação -> RDF -> Fuseki.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"marketplace/semantic/internal/fuseki"
	"marketplace/semantic/internal/ingest"
	"marketplace/semantic/internal/rdf"
	"marketplace/semantic/internal/reconcile"
	"marketplace/semantic/internal/sparql"
)

// Grafo com nome onde fica a ontologia (os dados ficam no grafo por omissão).
const OntologyGraph = "https://example.org/marketplace/graph/ontology"

var ErrBusy = errors.New("já existe um carregamento em curso")

type Status struct {
	Loaded     bool      `json:"loaded"`
	LoadedAt   time.Time `json:"loadedAt,omitempty"`
	DurationMs int64     `json:"durationMs,omitempty"`
	Offers     int       `json:"offers"`
	Products   int       `json:"products"`
	Triples    int       `json:"triples"`
	ByGTIN     int       `json:"matchedByGtin"`
	ByFuzzy    int       `json:"matchedByFuzzy"`
	Unmatched  int       `json:"withoutMatch"`
	Ambiguous  int       `json:"ambiguous"`
	Warnings   []string  `json:"warnings"`
	OntologyIn bool      `json:"ontologyLoaded"`
	LastError  string    `json:"lastError,omitempty"`
}

type Service struct {
	ing          *ingest.Client
	fu           *fuseki.Client
	ontologyFile string
	log          *slog.Logger

	loading sync.Mutex // garante um carregamento de cada vez
	mu      sync.RWMutex
	status  Status
	report  reconcile.Result
}

func New(ing *ingest.Client, fu *fuseki.Client, ontologyFile string, log *slog.Logger) *Service {
	return &Service{ing: ing, fu: fu, ontologyFile: ontologyFile, log: log,
		status: Status{Warnings: []string{}}, report: reconcile.Result{
			Matches: []reconcile.Match{}, Ambiguous: []reconcile.Ambiguity{}, Unmatched: []reconcile.Candidate{}}}
}

// Load lê as ofertas, reconcilia, gera o RDF e substitui o conteúdo do Fuseki.
func (s *Service) Load(ctx context.Context) (Status, error) {
	if !s.loading.TryLock() {
		return Status{}, ErrBusy
	}
	defer s.loading.Unlock()
	start := time.Now()

	st, err := s.load(ctx, start)
	if err != nil {
		s.mu.Lock()
		s.status.LastError = err.Error()
		s.mu.Unlock()
		s.log.Error("carregamento semântico falhou", "error", err.Error())
		return Status{}, err
	}
	s.mu.Lock()
	s.status = st
	s.mu.Unlock()
	s.log.Info("dados semânticos carregados", "offers", st.Offers, "products", st.Products,
		"triples", st.Triples, "matched_gtin", st.ByGTIN, "matched_fuzzy", st.ByFuzzy,
		"ambiguous", st.Ambiguous, "duration_ms", st.DurationMs)
	return st, nil
}

func (s *Service) load(ctx context.Context, start time.Time) (Status, error) {
	offers, err := s.ing.All(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("ler ofertas: %w", err)
	}
	if len(offers) == 0 {
		return Status{}, errors.New("o ingestion não devolveu ofertas")
	}
	rec := reconcile.Run(offers)
	out := rdf.Build(offers, rec)
	for _, w := range out.Warnings {
		s.log.Warn("aviso do alinhamento", "detail", w)
	}
	if err := s.fu.PutDefault(ctx, out.NTriples); err != nil {
		return Status{}, fmt.Errorf("carregar no Fuseki: %w", err)
	}

	ontology := false
	if s.ontologyFile != "" {
		if ttl, err := os.ReadFile(s.ontologyFile); err != nil {
			s.log.Warn("ontologia não carregada", "file", s.ontologyFile, "error", err.Error())
		} else if err := s.fu.PutGraph(ctx, OntologyGraph, ttl, "text/turtle"); err != nil {
			s.log.Warn("ontologia não carregada", "error", err.Error())
		} else {
			ontology = true
		}
	}

	byGTIN := 0
	for _, a := range rec.Assign {
		if a.Method == reconcile.MethodGTIN {
			byGTIN++
		}
	}
	s.mu.Lock()
	s.report = rec
	s.mu.Unlock()
	return Status{
		Loaded: true, LoadedAt: time.Now().UTC(), DurationMs: time.Since(start).Milliseconds(),
		Offers: out.Stats.Offers, Products: out.Stats.Products, Triples: out.Stats.Triples,
		ByGTIN: byGTIN, ByFuzzy: len(rec.Matches), Unmatched: len(rec.Unmatched), Ambiguous: len(rec.Ambiguous),
		Warnings: append([]string{}, out.Warnings...), OntologyIn: ontology,
	}, nil
}

// LoadWithRetry espera que o ingestion e o Fuseki estejam prontos (arrancam em paralelo).
func (s *Service) LoadWithRetry(ctx context.Context, every time.Duration, attempts int) error {
	var err error
	for i := 0; i < attempts; i++ {
		if _, err = s.Load(ctx); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(every):
		}
	}
	return err
}

func (s *Service) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

func (s *Service) Report() reconcile.Result {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.report
}

func (s *Service) Run(ctx context.Context, query string) (sparql.Result, error) {
	raw, err := s.fu.Query(ctx, query)
	if err != nil {
		return sparql.Result{}, err
	}
	return sparql.Parse(raw)
}

func (s *Service) Ping(ctx context.Context) error { return s.fu.Ping(ctx) }
