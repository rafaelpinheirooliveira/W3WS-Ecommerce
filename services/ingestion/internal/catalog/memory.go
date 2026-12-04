package catalog

import (
	"context"
	"sort"
	"sync"
)

// MemoryStore guarda as ofertas em memória. Serve para testes e para correr o serviço sem base de dados.
type MemoryStore struct {
	mu     sync.RWMutex
	offers map[string]Offer
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{offers: map[string]Offer{}} }

func (s *MemoryStore) Upsert(_ context.Context, offers []Offer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range offers {
		s.offers[o.Ref] = o
	}
	return nil
}

func (s *MemoryStore) List(_ context.Context, f Filter, limit, offset int) ([]Offer, int, error) {
	s.mu.RLock()
	var out []Offer
	for _, o := range s.offers {
		if f.Match(o) {
			out = append(out, o)
		}
	}
	s.mu.RUnlock()
	// ordem estável (igual à do PostgreSQL) para a paginação ser previsível
	sort.Slice(out, func(i, j int) bool {
		if out[i].Supplier != out[j].Supplier {
			return out[i].Supplier < out[j].Supplier
		}
		return out[i].Ref < out[j].Ref
	})
	total := len(out)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return out[offset:end], total, nil
}

func (s *MemoryStore) Get(_ context.Context, ref string) (Offer, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.offers[ref]
	return o, ok, nil
}

func (s *MemoryStore) Stats(_ context.Context) (map[string]SupplierStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]SupplierStats{}
	for _, o := range s.offers {
		st := out[o.Supplier]
		st.Offers++
		if o.EAN == "" {
			st.WithoutEAN++
		}
		if o.Available {
			st.Available++
		}
		out[o.Supplier] = st
	}
	return out, nil
}

func (s *MemoryStore) Ping(context.Context) error { return nil }
