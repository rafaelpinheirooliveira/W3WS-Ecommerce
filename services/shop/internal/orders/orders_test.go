package orders

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/lib/pq"

	"marketplace/shop/internal/users"
)

func TestLineTotalCents(t *testing.T) {
	cases := []struct {
		unit, vat float64
		qty       int
		want      int64
	}{
		{0.6604, 6, 1, 70}, // 0,70 € com IVA
		{1.00, 23, 3, 369},
		{2.0472, 6, 2, 434},
		{0, 6, 5, 0},
	}
	for _, c := range cases {
		if got := LineTotalCents(c.unit, c.vat, c.qty); got != c.want {
			t.Errorf("LineTotalCents(%v, %v, %d) = %d, esperado %d", c.unit, c.vat, c.qty, got, c.want)
		}
	}
}

func repoContract(t *testing.T, r Repository, owner, other string) {
	t.Helper()
	ctx := context.Background()
	o := Order{ID: NewID(), UserID: owner, Status: StatusPlaced, TotalCents: 504, Lines: []Line{
		{Supplier: "A", OfferRef: "A-00001", Name: "Leite", UnitPriceExclVat: 0.6604, VatRate: 6, Quantity: 1, LineTotalCents: 70},
		{Supplier: "B", OfferRef: "B-7001", Name: "Leite B", UnitPriceExclVat: 2.0472, VatRate: 6, Quantity: 2, LineTotalCents: 434},
	}}
	if err := r.Create(ctx, o); err != nil {
		t.Fatal(err)
	}
	got, err := r.ByID(ctx, o.ID)
	if err != nil || got.UserID != owner || len(got.Lines) != 2 || got.Lines[1].OfferRef != "B-7001" ||
		got.Lines[0].UnitPriceExclVat != 0.6604 || got.TotalCents != 504 || got.CreatedAt.IsZero() {
		t.Fatalf("ByID: %+v %v", got, err)
	}
	if _, err := r.ByID(ctx, "nao-existe"); !errors.Is(err, ErrNotFound) {
		t.Errorf("esperado ErrNotFound, obtido %v", err)
	}
	if list, err := r.ListByUser(ctx, owner, 10); err != nil || len(list) != 1 || len(list[0].Lines) != 2 {
		t.Errorf("ListByUser(dono): %+v %v", list, err)
	}
	if list, err := r.ListByUser(ctx, other, 10); err != nil || len(list) != 0 {
		t.Errorf("ListByUser(outro) devia estar vazia: %+v %v", list, err)
	}

	// entrega: só o dono, só uma vez
	if _, err := r.MarkDelivered(ctx, o.ID, other); !errors.Is(err, ErrNotFound) {
		t.Errorf("outro utilizador: esperado ErrNotFound, obtido %v", err)
	}
	d, err := r.MarkDelivered(ctx, o.ID, owner)
	if err != nil || d.Status != StatusDelivered || d.DeliveredAt == nil {
		t.Fatalf("MarkDelivered: %+v %v", d, err)
	}
	if _, err := r.MarkDelivered(ctx, o.ID, owner); !errors.Is(err, ErrBadState) {
		t.Errorf("segunda entrega: esperado ErrBadState, obtido %v", err)
	}
}

func TestMemoryStore(t *testing.T) { repoContract(t, NewMemoryStore(), "u1", "u2") }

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
	ctx := context.Background()
	if _, err := db.Exec(`DROP SCHEMA IF EXISTS shop CASCADE`); err != nil {
		t.Fatal(err)
	}
	us := users.NewPGStore(db)
	if err := us.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(db)
	for i := 0; i < 2; i++ { // idempotente
		if err := s.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"u1", "u2"} { // as encomendas referenciam shop.users
		if err := us.Create(ctx, users.User{ID: id, Email: id + "@x.pt", Name: id, PasswordHash: "x", Role: users.RoleBuyer}); err != nil {
			t.Fatal(err)
		}
	}
	repoContract(t, s, "u1", "u2")

	// uma encomenda de um utilizador inexistente é recusada pela chave estrangeira
	if err := s.Create(ctx, Order{ID: NewID(), UserID: "fantasma", Status: StatusPlaced}); err == nil {
		t.Error("devia recusar encomendas de utilizadores inexistentes")
	}
	// transação: se uma linha falha, a encomenda não fica gravada
	bad := Order{ID: NewID(), UserID: "u1", Status: StatusPlaced, Lines: []Line{
		{Supplier: "A", OfferRef: "x", Name: "n", Quantity: 1}, {Supplier: "A", OfferRef: "y", Name: "n", Quantity: 0}}}
	if err := s.Create(ctx, bad); err == nil {
		t.Fatal("quantidade 0 devia violar o CHECK")
	}
	if _, err := s.ByID(ctx, bad.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a encomenda falhada não devia existir: %v", err)
	}
}
