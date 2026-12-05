// Package ingest lê as ofertas normalizadas do serviço ingestion.
package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Offer espelha o JSON do ingestion (catalog.Offer).
type Offer struct {
	Supplier      string   `json:"supplier"`
	Ref           string   `json:"ref"`
	EAN           string   `json:"ean,omitempty"`
	Name          string   `json:"name"`
	Brand         string   `json:"brand,omitempty"`
	Category      string   `json:"category"`
	QuantityValue float64  `json:"quantityValue"`
	QuantityUnit  string   `json:"quantityUnit"`
	PriceExclVat  float64  `json:"priceExclVat"`
	VatRate       *float64 `json:"vatRate,omitempty"`
	Stock         *int     `json:"stock,omitempty"`
	Available     bool     `json:"available"`
}

// Key identifica a oferta de forma única entre fornecedores.
func (o Offer) Key() string { return o.Supplier + "|" + o.Ref }

type page struct {
	Total int     `json:"total"`
	Items []Offer `json:"items"`
}

type Client struct {
	base string
	http *http.Client
}

const (
	pageSize = 500 // máximo aceite pelo ingestion
	maxPages = 200
	maxBody  = 20 << 20
)

func NewClient(base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 15 * time.Second}}
}

// All devolve todas as ofertas, percorrendo as páginas.
func (c *Client) All(ctx context.Context) ([]Offer, error) {
	var all []Offer
	for pg := 0; pg < maxPages; pg++ {
		var p page
		path := fmt.Sprintf("/api/v1/offers?limit=%d&offset=%d", pageSize, pg*pageSize)
		if err := c.get(ctx, path, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Items...)
		if len(p.Items) == 0 || len(all) >= p.Total {
			return all, nil
		}
	}
	return nil, errors.New("ingestion: demasiadas páginas")
}

func (c *Client) Ping(ctx context.Context) error { return c.get(ctx, "/health", nil) }

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ingestion: %s respondeu %d", path, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out)
}
