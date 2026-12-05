package sparql

import (
	"errors"
	"strings"
	"testing"
)

func TestPredefinedQueriesAreWellFormed(t *testing.T) {
	qs := Predefined()
	if len(qs) < 5 {
		t.Fatalf("o R8 exige pelo menos 5 consultas, há %d", len(qs))
	}
	seen := map[string]bool{}
	for _, q := range qs {
		if q.Title == "" || q.Description == "" {
			t.Errorf("%s: falta # title: ou # question:", q.ID)
		}
		if seen[q.ID] {
			t.Errorf("id repetido: %s", q.ID)
		}
		seen[q.ID] = true
		// as consultas que fornecemos têm de passar a mesma validação que as livres
		if err := Validate(q.Text); err != nil {
			t.Errorf("%s: %v", q.ID, err)
		}
	}
	if _, ok := Find(qs[0].ID); !ok {
		t.Error("Find não encontra uma consulta existente")
	}
	if _, ok := Find("nao-existe"); ok {
		t.Error("Find encontrou uma consulta inexistente")
	}
}

func TestValidate(t *testing.T) {
	ok := []string{
		"SELECT * WHERE { ?s ?p ?o } LIMIT 5",
		"PREFIX : <https://example.org/marketplace#>\nSELECT ?p WHERE { ?p a :Product }",
		"# comentário\nASK { ?s ?p ?o }",
		"select ?s where { ?s ?p ?o }",
	}
	for _, q := range ok {
		if err := Validate(q); err != nil {
			t.Errorf("devia aceitar %q: %v", q, err)
		}
	}
	bad := map[string]string{
		"vazia":              "   ",
		"CONSTRUCT":          "CONSTRUCT { ?s ?p ?o } WHERE { ?s ?p ?o }",
		"INSERT":             "INSERT DATA { <a:b> <a:c> <a:d> }",
		"DROP":               "DROP ALL",
		"SERVICE (SSRF)":     "SELECT * WHERE { SERVICE <http://fuseki:3030/$/server> { ?s ?p ?o } }",
		"SERVICE minúsculas": "select * where { service <http://x> { ?s ?p ?o } }",
		"FROM":               "SELECT * FROM <http://x> WHERE { ?s ?p ?o }",
		"LOAD":               "SELECT * WHERE { ?s ?p ?o } ; LOAD <http://x>",
		"comentário engana":  "# SELECT\nDROP ALL",
		"demasiado longa":    "SELECT * WHERE { ?s ?p ?o } #" + strings.Repeat("x", MaxQueryLen),
	}
	for name, q := range bad {
		err := Validate(q)
		if err == nil || !errors.Is(err, ErrQuery) {
			t.Errorf("%s: devia recusar, obtido %v", name, err)
		}
	}
}

func TestParseConvertsTypes(t *testing.T) {
	raw := `{"head":{"vars":["a","b","c","d","e"]},"results":{"bindings":[{
	 "a":{"type":"literal","value":"7","datatype":"http://www.w3.org/2001/XMLSchema#integer"},
	 "b":{"type":"literal","value":"0.66","datatype":"http://www.w3.org/2001/XMLSchema#decimal"},
	 "c":{"type":"literal","value":"true","datatype":"http://www.w3.org/2001/XMLSchema#boolean"},
	 "d":{"type":"literal","value":"texto"},
	 "e":{"type":"uri","value":"https://example.org/x"}}]}}`
	res, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	row := res.Rows[0]
	if row["a"] != int64(7) || row["b"] != 0.66 || row["c"] != true || row["d"] != "texto" || row["e"] != "https://example.org/x" {
		t.Errorf("conversão errada: %#v", row)
	}
	ask, _ := Parse([]byte(`{"head":{},"boolean":true}`))
	if ask.Boolean == nil || !*ask.Boolean || len(ask.Rows) != 0 {
		t.Errorf("ASK mal convertido: %+v", ask)
	}
	if _, err := Parse([]byte(`não é json`)); err == nil {
		t.Error("devia falhar com JSON inválido")
	}
}
