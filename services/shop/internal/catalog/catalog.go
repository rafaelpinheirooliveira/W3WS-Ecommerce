// Package catalog lê do serviço ingestion os dados autoritativos de uma oferta (preço, stock,
// disponibilidade). O shop nunca confia no preço enviado pelo cliente.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrNotFound = errors.New("oferta não encontrada")

type Offer struct {
	Supplier     string   `json:"supplier"`
	Ref          string   `json:"ref"`
	Name         string   `json:"name"`
	PriceExclVat float64  `json:"priceExclVat"`
	VatRate      *float64 `json:"vatRate,omitempty"`
	Stock        *int     `json:"stock,omitempty"`
	Available    bool     `json:"available"`
}

type Source interface {
	Offer(ctx context.Context, ref string) (Offer, error)
}

type Client struct {
	base string
	http *http.Client
}

func NewClient(base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 5 * time.Second}}
}

func (c *Client) Offer(ctx context.Context, ref string) (Offer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/v1/offers/"+url.PathEscape(ref), nil)
	if err != nil {
		return Offer{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Offer{}, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Offer{}, ErrNotFound
	default:
		return Offer{}, fmt.Errorf("ingestion respondeu %d", resp.StatusCode)
	}
	var o Offer
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&o); err != nil {
		return Offer{}, err
	}
	return o, nil
}
