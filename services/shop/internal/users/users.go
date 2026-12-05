// Package users define o utilizador e o repositório onde é guardado.
package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

const (
	RoleBuyer = "buyer"
	RoleAdmin = "admin"
)

var (
	ErrEmailTaken = errors.New("email já registado")
	ErrNotFound   = errors.New("utilizador não encontrado")
)

type User struct {
	ID           string
	Email        string // sempre em minúsculas
	Name         string
	PasswordHash string // hash bcrypt; nunca a palavra-passe
	Role         string
	CreatedAt    time.Time
}

// Repository é a fronteira entre a lógica e o armazenamento. Os testes usam
// MemoryStore; em produção usa-se PGStore.
type Repository interface {
	Create(ctx context.Context, u User) error
	ByEmail(ctx context.Context, email string) (User, error)
	ByID(ctx context.Context, id string) (User, error)
	Ping(ctx context.Context) error
}

// NewID gera um identificador aleatório de 128 bits (não adivinhável).
func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// MemoryStore: implementação em memória, para testes e desenvolvimento.
type MemoryStore struct {
	mu      sync.RWMutex
	byID    map[string]User
	byEmail map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{byID: map[string]User{}, byEmail: map[string]string{}}
}

func (m *MemoryStore) Create(_ context.Context, u User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byEmail[u.Email]; ok {
		return ErrEmailTaken
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	m.byID[u.ID] = u
	m.byEmail[u.Email] = u.ID
	return nil
}

func (m *MemoryStore) ByEmail(_ context.Context, email string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.byEmail[email]
	if !ok {
		return User{}, ErrNotFound
	}
	return m.byID[id], nil
}

func (m *MemoryStore) ByID(_ context.Context, id string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.byID[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (m *MemoryStore) Ping(context.Context) error { return nil }
