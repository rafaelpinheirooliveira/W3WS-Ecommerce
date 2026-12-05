package rdf

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"marketplace/semantic/internal/ingest"
	"marketplace/semantic/internal/reconcile"
)

func fixture(t *testing.T) []ingest.Offer {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/offers.json")
	if err != nil {
		t.Fatal(err)
	}
	var p struct{ Items []ingest.Offer }
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p.Items
}

func build(t *testing.T) Output {
	t.Helper()
	offers := fixture(t)
	return Build(offers, reconcile.Run(offers))
}

// Escreve o N-Triples da fixture para o validarmos com outro motor RDF (DUMP_NT=ficheiro).
func TestDump(t *testing.T) {
	if path := os.Getenv("DUMP_NT"); path != "" {
		if err := os.WriteFile(path, build(t).NTriples, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEveryLineIsANTriple(t *testing.T) {
	line := regexp.MustCompile(`^<[^<>" ]+> <[^<>" ]+> (<[^<>" ]+>|"(?:[^"\\]|\\.)*"(?:\^\^<[^<>" ]+>)?) \.$`)
	for _, l := range strings.Split(strings.TrimSpace(string(build(t).NTriples)), "\n") {
		if !line.MatchString(l) {
			t.Fatalf("linha inválida: %s", l)
		}
	}
}

func TestDeterministicAndIdempotent(t *testing.T) {
	a, b := build(t), build(t)
	if !bytes.Equal(a.NTriples, b.NTriples) {
		t.Fatal("a mesma entrada tem de dar sempre o mesmo RDF")
	}
	offers := fixture(t)
	for i, j := 0, len(offers)-1; i < j; i, j = i+1, j-1 {
		offers[i], offers[j] = offers[j], offers[i]
	}
	if c := Build(offers, reconcile.Run(offers)); !bytes.Equal(a.NTriples, c.NTriples) {
		t.Fatal("a ordem das ofertas não pode alterar o RDF")
	}
}

func TestMapping(t *testing.T) {
	out := build(t)
	rdf := string(out.NTriples)
	want := []string{
		// B reconciliado por GTIN aponta para o mesmo produto que o A
		`<https://example.org/marketplace/data/offer/B/B-7001> <https://example.org/marketplace#forProduct> <https://example.org/marketplace/data/product/gtin-5601244500162> .`,
		`<https://example.org/marketplace/data/offer/A/A-00001> <https://example.org/marketplace#forProduct> <https://example.org/marketplace/data/product/gtin-5601244500162> .`,
		// reconciliação por semelhança, com proveniência
		`<https://example.org/marketplace/data/offer/B/B-7003> <https://example.org/marketplace#matchMethod> "fuzzy" .`,
		`<https://example.org/marketplace/data/offer/B/B-7003> <https://example.org/marketplace#forProduct> <https://example.org/marketplace/data/product/gtin-5607047005835> .`,
		// categoria do B (código) alinhada com o caminho do A
		`<https://example.org/marketplace/data/category/mercearia-laticinios-leite> <https://example.org/marketplace#subCategoryOf> <https://example.org/marketplace/data/category/mercearia-laticinios> .`,
		`<https://example.org/marketplace/data/category/mercearia-laticinios-leite> <https://example.org/marketplace#categoryCode> "DAI-02" .`,
		`<https://example.org/marketplace/data/category/mercearia-laticinios-leite> <https://example.org/marketplace#categoryCode> "0401" .`,
		// B não tem stock nem IVA: não se inventam valores
		`<https://example.org/marketplace/data/offer/B/B-7001> <https://example.org/marketplace#declaredAvailable> "true"^^<http://www.w3.org/2001/XMLSchema#boolean> .`,
		// aspas escapadas
		`"Leite sem Lactose \"Especial\""`,
	}
	for _, w := range want {
		if !strings.Contains(rdf, w) {
			t.Errorf("falta no RDF: %s", w)
		}
	}
	for _, l := range strings.Split(rdf, "\n") {
		if strings.Contains(l, "offer/B/B-7001> <https://example.org/marketplace#stockLevel>") ||
			strings.Contains(l, "offer/B/B-7001> <https://example.org/marketplace#vatRate>") {
			t.Errorf("o fornecedor B não declara stock nem IVA: %s", l)
		}
	}
	if out.Stats.Offers != 16 || out.Stats.Products != 11 || out.Stats.Suppliers != 2 {
		t.Errorf("estatísticas inesperadas: %+v", out.Stats)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "DAI-99") {
		t.Errorf("devia avisar da categoria DAI-99 sem alinhamento: %v", out.Warnings)
	}
}
