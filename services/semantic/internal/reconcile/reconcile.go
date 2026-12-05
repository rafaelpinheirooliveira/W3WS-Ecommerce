// Package reconcile decide que ofertas de fornecedores diferentes são sobre o mesmo produto.
//
// Duas fases:
//  1. Âncora por GTIN: ofertas com o mesmo GTIN são o mesmo produto (certo, sem heurística).
//  2. Ofertas sem GTIN: tentam ligar-se a um produto já existente de OUTRO fornecedor, por
//     marca + quantidade + semelhança do nome. Só se aceita um candidato claramente melhor
//     que os restantes; com dúvida, a oferta fica como produto próprio (preferimos não
//     juntar a juntar mal, porque uma junção errada compara preços de produtos diferentes).
package reconcile

import (
	"math"
	"regexp"
	"sort"

	"marketplace/semantic/internal/ingest"
	"marketplace/semantic/internal/textutil"
)

const (
	MethodGTIN  = "gtin"
	MethodFuzzy = "fuzzy"
	MethodNone  = "none"

	MinScore  = 0.6  // semelhança mínima para aceitar um candidato
	MinMargin = 0.15 // diferença mínima para o segundo melhor candidato
)

type Assignment struct {
	ProductKey string
	Method     string
	Confidence float64
}

type Product struct {
	Key    string
	GTIN   string
	Offers []ingest.Offer
}

type Candidate struct {
	Supplier string  `json:"supplier"`
	Ref      string  `json:"ref"`
	Name     string  `json:"name"`
	Score    float64 `json:"score,omitempty"`
}

type Match struct {
	Supplier   string  `json:"supplier"`
	Ref        string  `json:"ref"`
	Name       string  `json:"name"`
	ProductKey string  `json:"productKey"`
	MatchedRef string  `json:"matchedRef"` // oferta (do outro fornecedor) com que foi juntada
	Score      float64 `json:"score"`
}

type Ambiguity struct {
	Supplier   string      `json:"supplier"`
	Ref        string      `json:"ref"`
	Name       string      `json:"name"`
	Reason     string      `json:"reason"`
	Candidates []Candidate `json:"candidates,omitempty"`
}

type Result struct {
	Assign    map[string]Assignment `json:"-"`
	Products  map[string]*Product   `json:"-"`
	Matches   []Match               `json:"matches"`
	Ambiguous []Ambiguity           `json:"ambiguous"`
	Unmatched []Candidate           `json:"unmatched"`
}

func Run(in []ingest.Offer) Result {
	offers := append([]ingest.Offer(nil), in...)
	sort.Slice(offers, func(i, j int) bool {
		if offers[i].Supplier != offers[j].Supplier {
			return offers[i].Supplier < offers[j].Supplier
		}
		return offers[i].Ref < offers[j].Ref
	})
	res := Result{
		Assign: map[string]Assignment{}, Products: map[string]*Product{},
		Matches: []Match{}, Ambiguous: []Ambiguity{}, Unmatched: []Candidate{},
	}

	// Fase 1: GTIN
	var noEAN []ingest.Offer
	for _, o := range offers {
		if o.EAN == "" {
			noEAN = append(noEAN, o)
			continue
		}
		key := "gtin-" + o.EAN
		p := res.Products[key]
		if p == nil {
			p = &Product{Key: key, GTIN: o.EAN}
			res.Products[key] = p
		}
		p.Offers = append(p.Offers, o)
		res.Assign[o.Key()] = Assignment{ProductKey: key, Method: MethodGTIN, Confidence: 1}
	}
	anchored := make([]string, 0, len(res.Products))
	for k := range res.Products {
		anchored = append(anchored, k)
	}
	sort.Strings(anchored)

	// Fase 2: ofertas sem GTIN
	type scored struct {
		o     ingest.Offer
		key   string
		score float64
		with  string
	}
	var accepted []scored
	for _, o := range noEAN {
		var cands []scored
		for _, key := range anchored {
			p := res.Products[key]
			if hasSupplier(p, o.Supplier) {
				continue // um produto não tem duas ofertas do mesmo fornecedor
			}
			best, with := 0.0, ""
			for _, po := range p.Offers {
				if s := Score(o, po); s > best {
					best, with = s, po.Ref
				}
			}
			if best > 0 {
				cands = append(cands, scored{o: o, key: key, score: best, with: with})
			}
		}
		sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })

		if len(cands) == 0 || cands[0].score < MinScore {
			res.Unmatched = append(res.Unmatched, Candidate{Supplier: o.Supplier, Ref: o.Ref, Name: o.Name})
			continue
		}
		if len(cands) > 1 && cands[0].score-cands[1].score < MinMargin {
			amb := Ambiguity{Supplier: o.Supplier, Ref: o.Ref, Name: o.Name,
				Reason: "vários candidatos com semelhança parecida"}
			for i := 0; i < len(cands) && i < 3; i++ {
				amb.Candidates = append(amb.Candidates, Candidate{
					Supplier: res.Products[cands[i].key].Offers[0].Supplier, Ref: cands[i].with,
					Name: res.Products[cands[i].key].Offers[0].Name, Score: round(cands[i].score)})
			}
			res.Ambiguous = append(res.Ambiguous, amb)
			continue
		}
		accepted = append(accepted, cands[0])
	}

	// Conflitos: duas ofertas do mesmo fornecedor a disputar o mesmo produto; ganha a mais parecida.
	sort.SliceStable(accepted, func(i, j int) bool { return accepted[i].score > accepted[j].score })
	for _, a := range accepted {
		p := res.Products[a.key]
		if hasSupplier(p, a.o.Supplier) {
			res.Ambiguous = append(res.Ambiguous, Ambiguity{Supplier: a.o.Supplier, Ref: a.o.Ref, Name: a.o.Name,
				Reason: "o produto candidato já foi atribuído a outra oferta do mesmo fornecedor"})
			continue
		}
		p.Offers = append(p.Offers, a.o)
		res.Assign[a.o.Key()] = Assignment{ProductKey: a.key, Method: MethodFuzzy, Confidence: round(a.score)}
		res.Matches = append(res.Matches, Match{Supplier: a.o.Supplier, Ref: a.o.Ref, Name: a.o.Name,
			ProductKey: a.key, MatchedRef: a.with, Score: round(a.score)})
	}

	// O que sobrou fica como produto próprio.
	for _, o := range noEAN {
		if _, ok := res.Assign[o.Key()]; ok {
			continue
		}
		key := "ref-" + textutil.Slug(o.Supplier) + "-" + textutil.Slug(o.Ref)
		res.Products[key] = &Product{Key: key, Offers: []ingest.Offer{o}}
		res.Assign[o.Key()] = Assignment{ProductKey: key, Method: MethodNone}
	}
	return res
}

func hasSupplier(p *Product, supplier string) bool {
	for _, o := range p.Offers {
		if o.Supplier == supplier {
			return true
		}
	}
	return false
}

// Score mede de 0 a 1 o quanto duas ofertas parecem o mesmo produto.
func Score(a, b ingest.Offer) float64 {
	if a.QuantityUnit != b.QuantityUnit || !sameQuantity(a.QuantityValue, b.QuantityValue) {
		return 0
	}
	brand := 0.85 // marca em falta num dos lados: penaliza um pouco
	ba, bb := textutil.Slug(a.Brand), textutil.Slug(b.Brand)
	if ba != "" && bb != "" {
		if ba != bb {
			return 0
		}
		brand = 1
	}
	return jaccard(core(a), core(b)) * brand
}

func sameQuantity(a, b float64) bool {
	m := math.Max(math.Abs(a), math.Abs(b))
	return math.Abs(a-b) <= 0.005*m || math.Abs(a-b) < 1e-9
}

var (
	stopwords = map[string]bool{"de": true, "do": true, "da": true, "dos": true, "das": true,
		"e": true, "com": true, "c": true, "a": true, "o": true, "em": true}
	unitWords = map[string]bool{"l": true, "lt": true, "litro": true, "litros": true,
		"ml": true, "cl": true, "g": true, "gr": true, "kg": true}
	glued   = regexp.MustCompile(`^\d+(ml|cl|lt|l|gr|g|kg)$`)
	numeric = regexp.MustCompile(`^\d+$`)
)

// core devolve as palavras que distinguem o produto: o nome sem marca, quantidade nem palavras vazias.
func core(o ingest.Offer) map[string]bool {
	brand := map[string]bool{}
	for _, w := range textutil.Words(o.Brand) {
		brand[w] = true
	}
	toks := textutil.Words(o.Name)
	out := map[string]bool{}
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case brand[t], stopwords[t], glued.MatchString(t), unitWords[t]:
		case numeric.MatchString(t) && i+1 < len(toks) && unitWords[toks[i+1]]:
			i++ // "1 l", "500 ml"
		default:
			out[t] = true
		}
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

func round(f float64) float64 { return math.Round(f*100) / 100 }
