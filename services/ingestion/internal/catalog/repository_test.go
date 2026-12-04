package catalog

import (
	"context"
	"os"
	"testing"
)

func fp(x float64) *float64 { return &x }
func ip(x int) *int         { return &x }

// Os mesmos testes correm contra as duas implementações: se o PostgreSQL se comportar de forma
// diferente da memória (filtros, ordem, NULLs), um deles falha.
func repoContract(t *testing.T, repo Repository) {
	ctx := context.Background()
	offers := []Offer{
		{Supplier: "A", Ref: "A-1", EAN: "111", Name: "Leite", Brand: "Mimosa", Category: "Mercearia",
			QuantityValue: 1000, QuantityUnit: "ML", PriceExclVat: 1.0, VatRate: fp(6), Stock: ip(240), Available: true},
		{Supplier: "A", Ref: "A-2", EAN: "222", Name: "Iogurte", Brand: "Agros", QuantityValue: 500, QuantityUnit: "G",
			PriceExclVat: 0.5, VatRate: fp(6), Stock: ip(0)},
		{Supplier: "B", Ref: "B-1", EAN: "111", Name: "Milk", Brand: "Mimosa", Category: "DAI-02",
			QuantityValue: 1000, QuantityUnit: "ML", PriceExclVat: 0.84, Available: true}, // IVA e stock desconhecidos
		{Supplier: "B", Ref: "B-2", Name: "Sem EAN", Brand: "X", QuantityValue: 250, QuantityUnit: "ML", PriceExclVat: 0.3},
	}
	if err := repo.Upsert(ctx, offers); err != nil {
		t.Fatal(err)
	}

	t.Run("ida e volta mantém campos desconhecidos como nil", func(t *testing.T) {
		o, ok, err := repo.Get(ctx, "B-1")
		if err != nil || !ok {
			t.Fatalf("Get B-1: %v %v", ok, err)
		}
		if o.VatRate != nil || o.Stock != nil || o.PriceExclVat != 0.84 {
			t.Errorf("B-1 mal gravada: %+v", o)
		}
		a, _, _ := repo.Get(ctx, "A-1")
		if a.VatRate == nil || *a.VatRate != 6 || a.Stock == nil || *a.Stock != 240 {
			t.Errorf("A-1 mal gravada: %+v", a)
		}
	})

	t.Run("upsert é idempotente e atualiza", func(t *testing.T) {
		upd := offers[0]
		upd.PriceExclVat = 1.25
		if err := repo.Upsert(ctx, []Offer{upd, offers[0]}); err != nil {
			t.Fatal(err)
		}
		if err := repo.Upsert(ctx, []Offer{upd}); err != nil {
			t.Fatal(err)
		}
		_, total, _ := repo.List(ctx, Filter{}, 100, 0)
		if total != 4 {
			t.Errorf("repetir o upsert não devia criar linhas: total %d", total)
		}
		o, _, _ := repo.Get(ctx, "A-1")
		if o.PriceExclVat != 1.25 {
			t.Errorf("preço não foi atualizado: %v", o.PriceExclVat)
		}
	})

	t.Run("filtros", func(t *testing.T) {
		if items, total, _ := repo.List(ctx, Filter{EAN: "111"}, 10, 0); total != 2 || len(items) != 2 {
			t.Errorf("ean=111 devia dar as 2 ofertas do mesmo produto, deu %d", total)
		}
		if _, total, _ := repo.List(ctx, Filter{Supplier: "b"}, 10, 0); total != 2 {
			t.Errorf("supplier=b (minúscula) devia dar 2, deu %d", total)
		}
		if _, total, _ := repo.List(ctx, Filter{Brand: "mimosa"}, 10, 0); total != 2 {
			t.Errorf("brand ignora maiúsculas: esperado 2, deu %d", total)
		}
		// tentativa de SQL injection tratada como texto: não encontra nada e não rebenta
		if _, total, err := repo.List(ctx, Filter{Brand: "x' OR '1'='1"}, 10, 0); err != nil || total != 0 {
			t.Errorf("valor malicioso devia ser só texto: total %d, erro %v", total, err)
		}
	})

	t.Run("paginação com ordem estável", func(t *testing.T) {
		p1, total, _ := repo.List(ctx, Filter{}, 2, 0)
		p2, _, _ := repo.List(ctx, Filter{}, 2, 2)
		if total != 4 || len(p1) != 2 || len(p2) != 2 {
			t.Fatalf("paginação errada: total %d, %d + %d", total, len(p1), len(p2))
		}
		got := []string{p1[0].Ref, p1[1].Ref, p2[0].Ref, p2[1].Ref}
		want := []string{"A-1", "A-2", "B-1", "B-2"}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("ordem %v, esperada %v", got, want)
				break
			}
		}
		if items, total, _ := repo.List(ctx, Filter{}, 10, 99); total != 4 || len(items) != 0 {
			t.Errorf("offset além do fim devia dar página vazia")
		}
	})

	t.Run("get inexistente", func(t *testing.T) {
		if _, ok, err := repo.Get(ctx, "nao-existe"); ok || err != nil {
			t.Errorf("devia dar (não encontrado, sem erro): %v %v", ok, err)
		}
	})

	t.Run("stats", func(t *testing.T) {
		st, err := repo.Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if st["A"] != (SupplierStats{Offers: 2, WithoutEAN: 0, Available: 1}) ||
			st["B"] != (SupplierStats{Offers: 2, WithoutEAN: 1, Available: 1}) {
			t.Errorf("stats erradas: %+v", st)
		}
	})
}

func TestMemoryStoreContract(t *testing.T) { repoContract(t, NewMemoryStore()) }

// Só corre com uma base de dados de teste, p.ex.:
//
//	TEST_DATABASE_URL="postgres://ingestion:pass@localhost:5432/ingestion?sslmode=disable" go test ./...
//
// ATENÇÃO: apaga a tabela offers dessa base de dados. Usar uma base só para testes.
func openTestPG(t *testing.T) *PGStore {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definida: teste de PostgreSQL ignorado")
	}
	pg, err := OpenPostgres(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pg.Close() })
	if _, err := pg.db.Exec("TRUNCATE offers"); err != nil {
		t.Fatal(err)
	}
	return pg
}

func TestPGStoreContract(t *testing.T) { repoContract(t, openTestPG(t)) }

func TestPGStoreRejectsInvalidData(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()
	bad := []Offer{
		{Supplier: "A", Ref: "ok", Name: "ok", QuantityValue: 1, QuantityUnit: "G", PriceExclVat: 1},
		{Supplier: "A", Ref: "neg", Name: "preço negativo", QuantityValue: 1, QuantityUnit: "G", PriceExclVat: -1},
	}
	if err := pg.Upsert(ctx, bad); err == nil {
		t.Fatal("o CHECK da base de dados devia rejeitar o preço negativo")
	}
	// a transação é atómica: a oferta válida também não pode ter ficado gravada
	if _, ok, _ := pg.Get(ctx, "ok"); ok {
		t.Error("falha a meio do lote devia fazer rollback de tudo")
	}
	if err := pg.Upsert(ctx, []Offer{{Supplier: "Z", Ref: "z", Name: "x", QuantityValue: 1, QuantityUnit: "G"}}); err == nil {
		t.Error("fornecedor desconhecido devia ser rejeitado")
	}
}
