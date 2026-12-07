// Package shop pergunta ao serviço shop se uma encomenda existe, é de quem avalia, já foi
// entregue e inclui o fornecedor. Sem esta verificação qualquer pessoa podia avaliar encomendas inventadas.
package shop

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

var (
	ErrOrderNotFound      = errors.New("encomenda não encontrada")
	ErrNotDelivered       = errors.New("a encomenda ainda não foi entregue")
	ErrSupplierNotInOrder = errors.New("a encomenda não inclui este fornecedor")
)

type Verifier interface {
	Verify(ctx context.Context, user, orderID, supplier string) error
}

type Client struct {
	base string
	http *http.Client
}

func NewClient(base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 5 * time.Second}}
}

type orderView struct {
	Status string `json:"status"`
	Lines  []struct {
		Supplier string `json:"supplier"`
	} `json:"lines"`
}

// Verify usa o mesmo endpoint que o comprador: o shop só devolve a encomenda se for do utilizador
// do X-User-Id. (Chamada interna: o shop não tem porta publicada, só o gateway define esse cabeçalho.)
func (c *Client) Verify(ctx context.Context, user, orderID, supplier string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/v1/orders/"+url.PathEscape(orderID), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-User-Id", user)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusUnauthorized:
		return ErrOrderNotFound
	default:
		return fmt.Errorf("shop respondeu %d", resp.StatusCode)
	}
	var o orderView
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&o); err != nil {
		return err
	}
	if o.Status != "delivered" {
		return ErrNotDelivered
	}
	for _, l := range o.Lines {
		if strings.EqualFold(l.Supplier, supplier) {
			return nil
		}
	}
	return ErrSupplierNotInOrder
}
