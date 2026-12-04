package catalog

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

var requiredA = []string{"ref_interna", "ean", "designacao", "marca", "categoria", "quantidade", "preco_unit", "iva_pct", "stock"}

// latin1ToUTF8: o ficheiro do fornecedor A vem em ISO-8859-1, em que cada byte é um code point.
func latin1ToUTF8(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func decimalPT(s string) (float64, error) {
	return strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
}

// ParseSupplierA lê o CSV do fornecedor A (separador ';', vírgula decimal, preço COM IVA).
// Linhas inválidas são devolvidas em []RowError; o erro final só ocorre se o ficheiro for ilegível.
func ParseSupplierA(r io.Reader) ([]Offer, []RowError, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	cr := csv.NewReader(strings.NewReader(latin1ToUTF8(raw)))
	cr.Comma = ';'
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("cabeçalho do CSV: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(h)] = i
	}
	for _, name := range requiredA {
		if _, ok := col[name]; !ok {
			return nil, nil, fmt.Errorf("falta a coluna %q no CSV", name)
		}
	}

	var offers []Offer
	var bad []RowError
	line := 1
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line++
		if err != nil {
			bad = append(bad, RowError{line, err.Error()})
			continue
		}
		o, err := rowA(rec, col)
		if err != nil {
			bad = append(bad, RowError{line, err.Error()})
			continue
		}
		offers = append(offers, o)
	}
	return offers, bad, nil
}

func rowA(rec []string, col map[string]int) (Offer, error) {
	get := func(name string) string {
		if i := col[name]; i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	qv, qu, err := ParseQuantity(get("quantidade"))
	if err != nil {
		return Offer{}, err
	}
	priceIncl, err := decimalPT(get("preco_unit"))
	if err != nil || priceIncl < 0 {
		return Offer{}, fmt.Errorf("preço inválido: %q", get("preco_unit"))
	}
	vat, err := decimalPT(get("iva_pct"))
	if err != nil || vat < 0 {
		return Offer{}, fmt.Errorf("IVA inválido: %q", get("iva_pct"))
	}
	stock, err := strconv.Atoi(get("stock"))
	if err != nil || stock < 0 {
		return Offer{}, fmt.Errorf("stock inválido: %q", get("stock"))
	}
	if get("ref_interna") == "" {
		return Offer{}, errors.New("ref_interna vazia")
	}
	return Offer{
		Supplier:      "A",
		Ref:           get("ref_interna"),
		EAN:           get("ean"),
		Name:          get("designacao"),
		Brand:         get("marca"),
		Category:      get("categoria"),
		QuantityValue: qv,
		QuantityUnit:  qu,
		PriceExclVat:  round(priceIncl/(1+vat/100), 4), // normaliza para preço sem IVA
		VatRate:       &vat,
		Stock:         &stock,
		Available:     stock > 0,
	}, nil
}
