package catalog

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type xmlCatalogue struct {
	Items []xmlItem `xml:"item"`
}

type xmlItem struct {
	ID        string `xml:"id,attr"`
	Available string `xml:"available,attr"`
	GTIN      string `xml:"gtin"`
	Title     string `xml:"title"`
	Brand     string `xml:"brand"`
	Category  struct {
		Code string `xml:"code,attr"`
	} `xml:"category"`
	Size struct {
		Value string `xml:"value,attr"`
		Unit  string `xml:"unit,attr"`
	} `xml:"size"`
	Price struct {
		VatIncluded string `xml:"vat_included,attr"`
		Value       string `xml:",chardata"`
	} `xml:"price"`
}

// ParseSupplierB lê o feed XML do fornecedor B (preço SEM IVA, unidades já separadas, GTIN opcional).
func ParseSupplierB(r io.Reader) ([]Offer, []RowError, error) {
	var cat xmlCatalogue
	if err := xml.NewDecoder(r).Decode(&cat); err != nil {
		return nil, nil, fmt.Errorf("XML inválido: %w", err)
	}
	var offers []Offer
	var bad []RowError
	for i, it := range cat.Items {
		o, err := itemB(it)
		if err != nil {
			bad = append(bad, RowError{i + 1, err.Error()})
			continue
		}
		offers = append(offers, o)
	}
	return offers, bad, nil
}

func itemB(it xmlItem) (Offer, error) {
	if it.ID == "" {
		return Offer{}, errors.New("item sem id")
	}
	unit := strings.ToUpper(strings.TrimSpace(it.Size.Unit))
	if unit != "G" && unit != "ML" {
		return Offer{}, fmt.Errorf("unidade desconhecida: %q", it.Size.Unit)
	}
	qv, err := strconv.ParseFloat(strings.TrimSpace(it.Size.Value), 64)
	if err != nil || qv <= 0 {
		return Offer{}, fmt.Errorf("quantidade inválida: %q", it.Size.Value)
	}
	if strings.EqualFold(it.Price.VatIncluded, "true") {
		// sem taxa de IVA não há como normalizar: rejeitar é mais seguro do que adivinhar
		return Offer{}, errors.New("preço com IVA incluído e sem taxa conhecida")
	}
	price, err := strconv.ParseFloat(strings.TrimSpace(it.Price.Value), 64)
	if err != nil || price < 0 {
		return Offer{}, fmt.Errorf("preço inválido: %q", it.Price.Value)
	}
	return Offer{
		Supplier:      "B",
		Ref:           it.ID,
		EAN:           strings.TrimSpace(it.GTIN), // pode estar vazio
		Name:          strings.TrimSpace(it.Title),
		Brand:         strings.TrimSpace(it.Brand),
		Category:      it.Category.Code,
		QuantityValue: qv,
		QuantityUnit:  unit,
		PriceExclVat:  price,
		Available:     !strings.EqualFold(it.Available, "false"),
	}, nil
}
