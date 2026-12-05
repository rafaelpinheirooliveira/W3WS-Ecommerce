package users

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

// Os mesmos testes correm contra a memória e contra um PostgreSQL real
// (se TEST_DATABASE_URL estiver definida), para garantir o mesmo comportamento.
func repoContract(t *testing.T, r Repository) {
	t.Helper()
	ctx := context.Background()
	u := User{ID: NewID(), Email: "ana@exemplo.pt", Name: "Ana", PasswordHash: "x", Role: RoleBuyer}

	if err := r.Create(ctx, u); err != nil {
		t.Fatalf("criar: %v", err)
	}
	if err := r.Create(ctx, User{ID: NewID(), Email: u.Email, Name: "Outra", PasswordHash: "y", Role: RoleBuyer}); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("email repetido: esperado ErrEmailTaken, obtido %v", err)
	}
	got, err := r.ByEmail(ctx, u.Email)
	if err != nil || got.ID != u.ID || got.Role != RoleBuyer {
		t.Fatalf("ByEmail: %+v, %v", got, err)
	}
	if got, err = r.ByID(ctx, u.ID); err != nil || got.Email != u.Email {
		t.Fatalf("ByID: %+v, %v", got, err)
	}
	if _, err = r.ByEmail(ctx, "nao@existe.pt"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("esperado ErrNotFound, obtido %v", err)
	}
	if _, err = r.ByID(ctx, "inexistente"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("esperado ErrNotFound, obtido %v", err)
	}
	if err := r.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
}

func TestMemoryStore(t *testing.T) { repoContract(t, NewMemoryStore()) }

func TestPGStore(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definida")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DROP SCHEMA IF EXISTS shop CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(db)
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil { // idempotente
		t.Fatalf("segunda migração: %v", err)
	}
	repoContract(t, s)
}
