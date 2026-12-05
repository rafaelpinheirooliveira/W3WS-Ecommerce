// Package rdf transforma as ofertas (já reconciliadas) em RDF alinhado com a ontologia
// marketplace.ttl. Gera N-Triples ordenado, para que a mesma entrada dê sempre o mesmo
// ficheiro (o carregamento no Fuseki é assim idempotente e testável).
package rdf

import (
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"marketplace/semantic/internal/ingest"
	"marketplace/semantic/internal/reconcile"
	"marketplace/semantic/internal/textutil"
)

const (
	NS   = "https://example.org/marketplace#"      // termos da ontologia
	Data = "https://example.org/marketplace/data/" // indivíduos gerados pelo ETL
	xsd  = "http://www.w3.org/2001/XMLSchema#"
	typ  = "http://www.w3.org/1999/02/22-rdf-syntax-ns#type"
	lbl  = "http://www.w3.org/2000/01/rdf-schema#label"
)

type Stats struct {
	Triples    int `json:"triples"`
	Offers     int `json:"offers"`
	Products   int `json:"products"`
	Categories int `json:"categories"`
	Suppliers  int `json:"suppliers"`
}

type Output struct {
	NTriples []byte
	Stats    Stats
	Warnings []string
}

// Alinhamento de categorias. O fornecedor A publica o caminho completo; o B só um código
// interno, que aqui é traduzido para o mesmo caminho. É o alinhamento de esquemas (R7).
var codeToPath = map[string]string{
	"DAI-02": "Mercearia > Laticínios > Leite",
}

// Códigos da Nomenclatura Combinada (UE) das categorias folha. Alinhamento indicativo
// (posições do capítulo 04, produtos lácteos), não uma classificação aduaneira.
var ncCodes = map[string]string{
	"mercearia-laticinios-leite":   "0401",
	"mercearia-laticinios-iogurte": "0403",
}

var units = []struct{ id, symbol, class, factor string }{
	{"G", "g", "MassUnit", "1"}, {"KG", "kg", "MassUnit", "1000"},
	{"ML", "ml", "VolumeUnit", "1"}, {"L", "l", "VolumeUnit", "1000"},
}

type builder struct {
	lines map[string]struct{}
	warn  map[string]struct{}
	cats  map[string]bool
	sups  map[string]bool
}

func Build(offers []ingest.Offer, rec reconcile.Result) Output {
	b := &builder{lines: map[string]struct{}{}, warn: map[string]struct{}{}, cats: map[string]bool{}, sups: map[string]bool{}}

	for _, u := range units {
		s := Data + "unit/" + u.id
		b.add(iri(s), iri(typ), term(u.class))
		b.add(iri(s), term("unitSymbol"), str(u.symbol))
		b.add(iri(s), term("conversionFactorToBase"), typed(u.factor, "decimal"))
	}

	keys := make([]string, 0, len(rec.Products))
	for k := range rec.Products {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.product(rec.Products[k])
	}

	sorted := append([]ingest.Offer(nil), offers...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Key() < sorted[j].Key() })
	for _, o := range sorted {
		b.offer(o, rec.Assign[o.Key()])
	}

	all := make([]string, 0, len(b.lines))
	for l := range b.lines {
		all = append(all, l)
	}
	sort.Strings(all)
	warns := make([]string, 0, len(b.warn))
	for w := range b.warn {
		warns = append(warns, w)
	}
	sort.Strings(warns)

	return Output{
		NTriples: []byte(strings.Join(all, "\n") + "\n"),
		Stats: Stats{Triples: len(all), Offers: len(sorted), Products: len(keys),
			Categories: len(b.cats), Suppliers: len(b.sups)},
		Warnings: warns,
	}
}

func (b *builder) product(p *reconcile.Product) {
	pi := iri(Data + "product/" + p.Key)
	rep := p.Offers[0]
	brand := ""
	for _, o := range p.Offers {
		if o.Supplier < rep.Supplier || (o.Supplier == rep.Supplier && o.Ref < rep.Ref) {
			rep = o
		}
	}
	for _, o := range append([]ingest.Offer{rep}, p.Offers...) {
		if o.Brand != "" {
			brand = o.Brand
			break
		}
	}
	b.add(pi, iri(typ), term("Product"))
	b.add(pi, term("productName"), str(rep.Name))
	if brand != "" {
		b.add(pi, term("brand"), str(brand))
	}
	if p.GTIN != "" {
		b.add(pi, term("gtin"), str(p.GTIN))
	}
	for _, o := range p.Offers {
		if leaf, ok := b.category(o.Category); ok {
			b.add(pi, term("inCategory"), leaf)
		}
		q := b.quantity(o.QuantityValue, o.QuantityUnit)
		if q != "" {
			b.add(pi, term("hasQuantity"), q)
		}
	}
}

func (b *builder) offer(o ingest.Offer, a reconcile.Assignment) {
	oi := iri(Data + "offer/" + url.PathEscape(o.Supplier) + "/" + url.PathEscape(o.Ref))
	si := iri(Data + "supplier/" + url.PathEscape(o.Supplier))
	b.sups[o.Supplier] = true
	b.add(si, iri(typ), term("Supplier"))
	b.add(si, term("supplierName"), str("Fornecedor "+o.Supplier))

	b.add(oi, iri(typ), term("Offer"))
	b.add(oi, iri(lbl), str(o.Name)) // o título tal como o fornecedor o publica
	b.add(oi, term("forProduct"), iri(Data+"product/"+a.ProductKey))
	b.add(oi, term("offeredBy"), si)
	b.add(oi, term("supplierRef"), str(o.Ref))
	b.add(oi, term("priceExclVat"), dec(o.PriceExclVat))
	if o.VatRate != nil {
		b.add(oi, term("vatRate"), dec(*o.VatRate))
	}
	if o.Stock != nil && *o.Stock >= 0 {
		b.add(oi, term("stockLevel"), typed(strconv.Itoa(*o.Stock), "nonNegativeInteger"))
	}
	b.add(oi, term("declaredAvailable"), typed(strconv.FormatBool(o.Available), "boolean"))
	b.add(oi, term("matchMethod"), str(a.Method))
	if a.Method == reconcile.MethodFuzzy {
		b.add(oi, term("matchConfidence"), dec(a.Confidence))
	}
}

func (b *builder) quantity(v float64, unit string) string {
	u := strings.ToUpper(unit)
	known := false
	for _, k := range units {
		if k.id == u {
			known = true
		}
	}
	if !known {
		b.warn["unidade desconhecida: "+unit] = struct{}{}
		return ""
	}
	val := strconv.FormatFloat(round4(v), 'f', -1, 64)
	qi := iri(Data + "quantity/" + strings.ReplaceAll(val, ".", "_") + "-" + u)
	b.add(qi, iri(typ), term("QuantityValue"))
	b.add(qi, term("numericValue"), typed(val, "decimal"))
	b.add(qi, term("hasUnit"), iri(Data+"unit/"+u))
	return qi
}

// category devolve a categoria folha, criando a hierarquia (subCategoryOf) pelo caminho.
func (b *builder) category(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	code := ""
	if !strings.Contains(raw, ">") { // sem ">" é um código de fornecedor, não um caminho
		path, ok := codeToPath[raw]
		if !ok {
			b.warn["categoria sem alinhamento: "+raw] = struct{}{}
			id := iri(Data + "category/code-" + textutil.Slug(raw))
			b.cats[id] = true
			b.add(id, iri(typ), term("Category"))
			b.add(id, term("categoryName"), str(raw))
			b.add(id, term("categoryCode"), str(raw))
			return id, true
		}
		code, raw = raw, path
	}
	var slugs []string
	prev := ""
	for _, part := range strings.Split(raw, ">") {
		name := strings.TrimSpace(part)
		slugs = append(slugs, textutil.Slug(name))
		id := iri(Data + "category/" + strings.Join(slugs, "-"))
		b.cats[id] = true
		b.add(id, iri(typ), term("Category"))
		b.add(id, term("categoryName"), str(name))
		if prev != "" {
			b.add(id, term("subCategoryOf"), prev)
		}
		prev = id
	}
	leafSlug := strings.Join(slugs, "-")
	if code != "" {
		b.add(prev, term("categoryCode"), str(code))
	}
	if nc, ok := ncCodes[leafSlug]; ok {
		b.add(prev, term("categoryCode"), str(nc))
	}
	return prev, true
}

func (b *builder) add(s, p, o string) {
	b.lines[s+" "+p+" "+o+" ."] = struct{}{}
}

func iri(s string) string       { return "<" + s + ">" }
func term(local string) string  { return "<" + NS + local + ">" }
func typed(v, dt string) string { return `"` + v + `"^^<` + xsd + dt + `>` }
func dec(f float64) string      { return typed(strconv.FormatFloat(round4(f), 'f', -1, 64), "decimal") }
func round4(f float64) float64  { return math.Round(f*1e4) / 1e4 }

var esc = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)

func str(s string) string { return `"` + esc.Replace(s) + `"` }
