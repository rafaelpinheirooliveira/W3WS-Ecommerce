// Package orders define as encomendas e o repositório onde são guardadas.
package orders

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math"
	"sort"
	"sync"
	"time"
)

const (
	StatusPlaced    = "placed"    // registada
	StatusDelivered = "delivered" // entregue (confirmada pelo comprador; é uma simulação)
)

var (
	ErrNotFound = errors.New("encomenda não encontrada")
	ErrBadState = errors.New("o estado da encomenda não permite esta operação")
)

type Line struct {
	Supplier         string  `json:"supplier"`
	OfferRef         string  `json:"offerRef"`
	Name             string  `json:"name"`
	UnitPriceExclVat float64 `json:"unitPriceExclVat"`
	VatRate          float64 `json:"vatRate"`
	Quantity         int     `json:"quantity"`
	LineTotalCents   int64   `json:"lineTotalCents"` // com IVA
}

type Order struct {
	ID          string
	UserID      string
	Status      string
	TotalCents  int64
	CreatedAt   time.Time
	DeliveredAt *time.Time
	Lines       []Line
}

type Repository interface {
	Create(ctx context.Context, o Order) error
	ByID(ctx context.Context, id string) (Order, error)
	ListByUser(ctx context.Context, userID string, limit int) ([]Order, error)
	// MarkDelivered só funciona para o dono da encomenda e se ainda estiver "placed".
	MarkDelivered(ctx context.Context, id, userID string) (Order, error)
}

func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// LineTotalCents calcula o total da linha com IVA, em cêntimos (arredondado uma só vez, no fim).
func LineTotalCents(unitExclVat, vatRate float64, qty int) int64 {
	return int64(math.Round(unitExclVat * (1 + vatRate/100) * float64(qty) * 100))
}

// MemoryStore: implementação em memória, para testes.
type MemoryStore struct {
	mu     sync.Mutex
	orders map[string]Order
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{orders: map[string]Order{}} }

func (m *MemoryStore) Create(_ context.Context, o Order) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o.CreatedAt.IsZero() {
		o.CreatedAt = time.Now().UTC()
	}
	o.Lines = append([]Line(nil), o.Lines...)
	m.orders[o.ID] = o
	return nil
}

func (m *MemoryStore) ByID(_ context.Context, id string) (Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return o, nil
}

func (m *MemoryStore) ListByUser(_ context.Context, userID string, limit int) ([]Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Order{}
	for _, o := range m.orders {
		if o.UserID == userID {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryStore) MarkDelivered(_ context.Context, id, userID string) (Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[id]
	if !ok || o.UserID != userID {
		return Order{}, ErrNotFound
	}
	if o.Status != StatusPlaced {
		return Order{}, ErrBadState
	}
	now := time.Now().UTC()
	o.Status, o.DeliveredAt = StatusDelivered, &now
	m.orders[id] = o
	return o, nil
}
