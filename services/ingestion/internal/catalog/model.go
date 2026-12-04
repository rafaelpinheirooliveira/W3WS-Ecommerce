// Package catalog lê os catálogos dos fornecedores e normaliza-os para um modelo comum.
package catalog

// Offer é a oferta de um fornecedor já normalizada: quantidade na unidade base (G ou ML)
// e preço SEM IVA, independentemente de como cada fornecedor a publica.
type Offer struct {
	Supplier      string   `json:"supplier"`
	Ref           string   `json:"ref"` // identificador interno do fornecedor
	EAN           string   `json:"ean,omitempty"`
	Name          string   `json:"name"`
	Brand         string   `json:"brand,omitempty"`
	Category      string   `json:"category"` // texto (A) ou código interno (B); alinhado mais tarde no serviço semantic
	QuantityValue float64  `json:"quantityValue"`
	QuantityUnit  string   `json:"quantityUnit"` // "G" ou "ML"
	PriceExclVat  float64  `json:"priceExclVat"`
	VatRate       *float64 `json:"vatRate,omitempty"` // desconhecida no fornecedor B
	Stock         *int     `json:"stock,omitempty"`   // desconhecido no fornecedor B
	Available     bool     `json:"available"`
}

// RowError descreve uma linha/item rejeitado. O resto do ficheiro continua a ser processado.
type RowError struct {
	Line int    `json:"line"` // linha (CSV) ou posição do item (XML), a contar de 1
	Msg  string `json:"msg"`
}
