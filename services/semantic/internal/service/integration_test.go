package service

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"sort"
	"testing"

	"marketplace/semantic/internal/fuseki"
	"marketplace/semantic/internal/sparql"
)

// Teste de integração contra um Fuseki REAL: só corre com TEST_FUSEKI_URL definida
// (por exemplo http://localhost:3030/ds). Carrega a fixture e confere o resultado de cada
// consulta predefinida com testdata/expected.json, calculado com outro motor SPARQL (rdflib).
func TestPredefinedQueriesAgainstFuseki(t *testing.T) {
	url := os.Getenv("TEST_FUSEKI_URL")
	if url == "" {
		t.Skip("TEST_FUSEKI_URL não definida")
	}
	svc, _, im := setup(t, "")
	svc.fu = fuseki.NewClient(url)
	_ = im
	if _, err := svc.Load(context.Background()); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile("../../testdata/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string][]map[string]any
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	for _, q := range sparql.Predefined() {
		t.Run(q.ID, func(t *testing.T) {
			res, err := svc.Run(context.Background(), q.Text)
			if err != nil {
				t.Fatal(err)
			}
			got, want := canon(res.Rows), canon(expected[q.ID])
			if len(got) != len(want) {
				t.Fatalf("%d linhas, esperadas %d\nobtido:  %v\nesperado: %v", len(got), len(want), got, want)
			}
			for i := range got {
				if got[i] != want[i] {
					t.Errorf("linha %d\nobtido:   %s\nesperado: %s", i, got[i], want[i])
				}
			}
		})
	}
}

// canon torna as linhas comparáveis: números a 4 casas e ordem estável.
func canon(rows []map[string]any) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		norm := map[string]any{}
		for k, v := range r {
			switch n := v.(type) {
			case int64:
				norm[k] = float64(n)
			case float64:
				norm[k] = math.Round(n*1e4) / 1e4
			default:
				norm[k] = v
			}
		}
		b, _ := json.Marshal(norm) // json.Marshal ordena as chaves
		out = append(out, string(b))
	}
	sort.Strings(out)
	return out
}
