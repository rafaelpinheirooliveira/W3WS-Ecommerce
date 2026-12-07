// Package chain define o que o serviço precisa da blockchain, sem depender de nenhuma biblioteca
// Ethereum. A implementação real está em ethchain; os testes usam uma falsa.
package chain

import (
	"context"
	"errors"
	"sync/atomic"
)

var (
	ErrReadOnly    = errors.New("modo só de leitura: falta OPERATOR_PRIVATE_KEY")
	ErrNotFound    = errors.New("não encontrado")
	ErrUnavailable = errors.New("blockchain indisponível")
)

type Info struct {
	ChainID  int64  `json:"chainId"`
	Contract string `json:"contract"`
	Operator string `json:"operator"`         // conta autorizada a registar (lida do contrato)
	Signer   string `json:"signer,omitempty"` // conta configurada neste serviço, se houver
	Balance  string `json:"balanceWei,omitempty"`
	CanWrite bool   `json:"canWrite"`
}

type Rating struct {
	Index     uint64 `json:"index"`
	Score     uint8  `json:"score"`
	Timestamp int64  `json:"timestamp"`
	OrderRef  string `json:"orderRef"`
}

type TxInfo struct {
	Hash        string `json:"hash"`
	Status      string `json:"status"` // pending | success | failed
	BlockNumber uint64 `json:"blockNumber,omitempty"`
}

type Client interface {
	Info(ctx context.Context) (Info, error)
	SupplierID(supplier string) string
	Count(ctx context.Context, supplier string) (uint64, error)
	AverageX100(ctx context.Context, supplier string) (uint64, error)
	Rating(ctx context.Context, supplier string, index uint64) (Rating, error)
	HasRated(ctx context.Context, supplier, user, order string) (bool, error)
	Submit(ctx context.Context, supplier, user, order string, score uint8) (txHash string, err error)
	Tx(ctx context.Context, hash string) (TxInfo, error)
	CanWrite() bool
}

// Holder permite arrancar o serviço antes de a ligação à blockchain estar pronta (RPC lento,
// sem internet...): enquanto não há cliente, tudo responde ErrUnavailable.
type Holder struct{ v atomic.Pointer[wrapper] }

type wrapper struct{ c Client }

func (h *Holder) Set(c Client) { h.v.Store(&wrapper{c: c}) }

func (h *Holder) get() (Client, error) {
	w := h.v.Load()
	if w == nil {
		return nil, ErrUnavailable
	}
	return w.c, nil
}

func (h *Holder) Info(ctx context.Context) (Info, error) {
	c, err := h.get()
	if err != nil {
		return Info{}, err
	}
	return c.Info(ctx)
}

func (h *Holder) SupplierID(s string) string {
	if c, err := h.get(); err == nil {
		return c.SupplierID(s)
	}
	return ""
}

func (h *Holder) Count(ctx context.Context, s string) (uint64, error) {
	c, err := h.get()
	if err != nil {
		return 0, err
	}
	return c.Count(ctx, s)
}

func (h *Holder) AverageX100(ctx context.Context, s string) (uint64, error) {
	c, err := h.get()
	if err != nil {
		return 0, err
	}
	return c.AverageX100(ctx, s)
}

func (h *Holder) Rating(ctx context.Context, s string, i uint64) (Rating, error) {
	c, err := h.get()
	if err != nil {
		return Rating{}, err
	}
	return c.Rating(ctx, s, i)
}

func (h *Holder) HasRated(ctx context.Context, s, u, o string) (bool, error) {
	c, err := h.get()
	if err != nil {
		return false, err
	}
	return c.HasRated(ctx, s, u, o)
}

func (h *Holder) Submit(ctx context.Context, s, u, o string, score uint8) (string, error) {
	c, err := h.get()
	if err != nil {
		return "", err
	}
	return c.Submit(ctx, s, u, o, score)
}

func (h *Holder) Tx(ctx context.Context, hash string) (TxInfo, error) {
	c, err := h.get()
	if err != nil {
		return TxInfo{}, err
	}
	return c.Tx(ctx, hash)
}

func (h *Holder) CanWrite() bool {
	c, err := h.get()
	return err == nil && c.CanWrite()
}
