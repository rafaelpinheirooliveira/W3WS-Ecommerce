package catalog

import (
	"context"
	"strings"
)

// Repository é o que o resto do serviço conhece do armazenamento. Há duas implementações:
// MemoryStore (testes e desenvolvimento) e PGStore (PostgreSQL, usada no compose).
type Repository interface {
	// Upsert insere ou atualiza (pela referência) as ofertas, de forma atómica.
	// É idempotente: reiniciar o serviço não duplica dados.
	Upsert(ctx context.Context, offers []Offer) error
	List(ctx context.Context, f Filter, limit, offset int) ([]Offer, int, error)
	Get(ctx context.Context, ref string) (Offer, bool, error)
	Stats(ctx context.Context) (map[string]SupplierStats, error)
	Ping(ctx context.Context) error
}

// Filter são os critérios de pesquisa; campos vazios não filtram.
type Filter struct {
	Supplier string
	EAN      string
	Brand    string
}

// Match aplica o filtro a uma oferta (usado pela implementação em memória).
func (f Filter) Match(o Offer) bool {
	if f.Supplier != "" && !strings.EqualFold(o.Supplier, f.Supplier) {
		return false
	}
	if f.EAN != "" && o.EAN != f.EAN {
		return false
	}
	if f.Brand != "" && !strings.EqualFold(o.Brand, f.Brand) {
		return false
	}
	return true
}

type SupplierStats struct {
	Offers     int `json:"offers"`
	WithoutEAN int `json:"withoutEan"`
	Available  int `json:"available"`
}
