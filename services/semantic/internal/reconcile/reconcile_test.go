package reconcile

import (
	"encoding/json"
	"os"
	"testing"

	"marketplace/semantic/internal/ingest"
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

func TestGTINGroupsOffersAcrossSuppliers(t *testing.T) {
	res := Run(fixture(t))
	a, b := res.Assign["A|A-00001"], res.Assign["B|B-7001"]
	if a.ProductKey != "gtin-5601244500162" || a.ProductKey != b.ProductKey {
		t.Fatalf("o mesmo GTIN devia dar o mesmo produto: %+v %+v", a, b)
	}
	if a.Method != MethodGTIN || a.Confidence != 1 {
		t.Errorf("método errado: %+v", a)
	}
}

func TestFuzzyMatchWithoutGTIN(t *testing.T) {
	res := Run(fixture(t))
	a := res.Assign["B|B-7003"]
	if a.Method != MethodFuzzy || a.ProductKey != "gtin-5607047005835" {
		t.Fatalf("B-7003 devia juntar-se ao A-00003: %+v", a)
	}
	if a.Confidence < MinScore {
		t.Errorf("confiança baixa: %v", a.Confidence)
	}
	if len(res.Matches) != 1 || res.Matches[0].MatchedRef != "A-00003" {
		t.Errorf("relatório de junções: %+v", res.Matches)
	}
}

func TestAmbiguousOfferIsNotMerged(t *testing.T) {
	res := Run(fixture(t))
	a := res.Assign["B|B-7010"]
	if a.Method != MethodNone {
		t.Fatalf("a oferta ambígua não devia ser juntada: %+v", a)
	}
	if len(res.Ambiguous) != 1 || res.Ambiguous[0].Ref != "B-7010" || len(res.Ambiguous[0].Candidates) < 2 {
		t.Errorf("devia estar registada como ambígua com candidatos: %+v", res.Ambiguous)
	}
}

func TestNoCandidateStaysSeparate(t *testing.T) {
	res := Run(fixture(t))
	if a := res.Assign["B|B-7011"]; a.Method != MethodNone || a.ProductKey != "ref-b-b-7011" {
		t.Fatalf("sem candidato devia ficar como produto próprio: %+v", a)
	}
	if len(res.Unmatched) != 1 || res.Unmatched[0].Ref != "B-7011" {
		t.Errorf("devia estar em Unmatched: %+v", res.Unmatched)
	}
}

func TestSameSupplierNeverShareAProduct(t *testing.T) {
	// Uma oferta do B sem GTIN não pode juntar-se a um produto que já tem oferta do B.
	res := Run(fixture(t))
	for key, p := range res.Products {
		seen := map[string]bool{}
		for _, o := range p.Offers {
			if seen[o.Supplier] {
				t.Errorf("produto %s tem duas ofertas do fornecedor %s", key, o.Supplier)
			}
			seen[o.Supplier] = true
		}
	}
}

func TestDifferentQuantityOrBrandNeverMatch(t *testing.T) {
	base := ingest.Offer{Supplier: "A", Ref: "1", Name: "Leite Magro", Brand: "X", QuantityValue: 1000, QuantityUnit: "ML"}
	other := base
	other.Supplier, other.Ref = "B", "2"
	if Score(base, other) != 1 {
		t.Fatalf("ofertas iguais devem pontuar 1, obtido %v", Score(base, other))
	}
	other.QuantityValue = 500
	if Score(base, other) != 0 {
		t.Error("quantidades diferentes nunca podem ser o mesmo produto")
	}
	other.QuantityValue, other.Brand = 1000, "Y"
	if Score(base, other) != 0 {
		t.Error("marcas diferentes nunca podem ser o mesmo produto")
	}
}

func TestDeterministic(t *testing.T) {
	in := fixture(t)
	rev := make([]ingest.Offer, len(in))
	for i, o := range in {
		rev[len(in)-1-i] = o
	}
	a, b := Run(in), Run(rev)
	for k, v := range a.Assign {
		if b.Assign[k] != v {
			t.Errorf("a ordem de entrada alterou %s: %+v vs %+v", k, v, b.Assign[k])
		}
	}
}
