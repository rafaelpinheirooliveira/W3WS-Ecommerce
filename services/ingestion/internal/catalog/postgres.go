package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/lib/pq" // driver PostgreSQL para database/sql
)

// O esquema é criado no arranque. As restrições CHECK impedem dados inválidos mesmo que
// o código tenha um erro: a base de dados é a última linha de defesa.
const schema = `
CREATE TABLE IF NOT EXISTS offers (
    ref            TEXT PRIMARY KEY,
    supplier       TEXT          NOT NULL CHECK (supplier IN ('A', 'B')),
    ean            TEXT          NOT NULL DEFAULT '',
    name           TEXT          NOT NULL,
    brand          TEXT          NOT NULL DEFAULT '',
    category       TEXT          NOT NULL DEFAULT '',
    quantity_value NUMERIC(14,4) NOT NULL CHECK (quantity_value > 0),
    quantity_unit  TEXT          NOT NULL CHECK (quantity_unit IN ('G', 'ML')),
    price_excl_vat NUMERIC(12,4) NOT NULL CHECK (price_excl_vat >= 0),
    vat_rate       NUMERIC(5,2),
    stock          INTEGER       CHECK (stock >= 0),
    available      BOOLEAN       NOT NULL,
    loaded_at      TIMESTAMPTZ   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS offers_ean_idx ON offers (ean) WHERE ean <> '';
CREATE INDEX IF NOT EXISTS offers_supplier_idx ON offers (supplier);
`

const cols = `ref, supplier, ean, name, brand, category, quantity_value, quantity_unit,
	price_excl_vat, vat_rate, stock, available`

type PGStore struct{ db *sql.DB }

// OpenPostgres liga à base de dados (com tentativas, porque o contentor pode ainda estar a arrancar)
// e cria o esquema se ainda não existir.
func OpenPostgres(ctx context.Context, dsn string) (*PGStore, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)

	var pingErr error
	for i := 0; i < 10; i++ {
		if pingErr = db.PingContext(ctx); pingErr == nil {
			break
		}
		select {
		case <-ctx.Done():
			db.Close()
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if pingErr != nil {
		db.Close()
		return nil, fmt.Errorf("sem ligação à base de dados: %w", pingErr)
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("criar esquema: %w", err)
	}
	return &PGStore{db: db}, nil
}

func (s *PGStore) Close() error { return s.db.Close() }

func (s *PGStore) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *PGStore) Upsert(ctx context.Context, offers []Offer) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // sem efeito depois do Commit

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO offers (`+cols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (ref) DO UPDATE SET
			supplier = EXCLUDED.supplier, ean = EXCLUDED.ean, name = EXCLUDED.name,
			brand = EXCLUDED.brand, category = EXCLUDED.category,
			quantity_value = EXCLUDED.quantity_value, quantity_unit = EXCLUDED.quantity_unit,
			price_excl_vat = EXCLUDED.price_excl_vat, vat_rate = EXCLUDED.vat_rate,
			stock = EXCLUDED.stock, available = EXCLUDED.available, loaded_at = now()`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, o := range offers {
		// os ponteiros nil (IVA ou stock desconhecidos) são gravados como NULL
		if _, err := stmt.ExecContext(ctx, o.Ref, o.Supplier, o.EAN, o.Name, o.Brand, o.Category,
			o.QuantityValue, o.QuantityUnit, o.PriceExclVat, o.VatRate, o.Stock, o.Available); err != nil {
			return fmt.Errorf("oferta %s: %w", o.Ref, err)
		}
	}
	return tx.Commit()
}

type scanner interface{ Scan(dest ...any) error }

func scanOffer(r scanner) (Offer, error) {
	var o Offer
	var vat sql.NullFloat64
	var stock sql.NullInt64
	if err := r.Scan(&o.Ref, &o.Supplier, &o.EAN, &o.Name, &o.Brand, &o.Category,
		&o.QuantityValue, &o.QuantityUnit, &o.PriceExclVat, &vat, &stock, &o.Available); err != nil {
		return Offer{}, err
	}
	if vat.Valid {
		o.VatRate = &vat.Float64
	}
	if stock.Valid {
		n := int(stock.Int64)
		o.Stock = &n
	}
	return o, nil
}

func (s *PGStore) List(ctx context.Context, f Filter, limit, offset int) ([]Offer, int, error) {
	// Os valores vão sempre como parâmetros ($1, $2...), nunca concatenados no SQL:
	// é isto que impede SQL injection nos filtros vindos do utilizador.
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Supplier != "" {
		add("supplier = $%d", strings.ToUpper(f.Supplier))
	}
	if f.EAN != "" {
		add("ean = $%d", f.EAN)
	}
	if f.Brand != "" {
		add("lower(brand) = lower($%d)", f.Brand)
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM offers"+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	pageArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx,
		"SELECT "+cols+" FROM offers"+clause+
			fmt.Sprintf(" ORDER BY supplier, ref LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2), pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Offer
	for rows.Next() {
		o, err := scanOffer(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

func (s *PGStore) Get(ctx context.Context, ref string) (Offer, bool, error) {
	o, err := scanOffer(s.db.QueryRowContext(ctx, "SELECT "+cols+" FROM offers WHERE ref = $1", ref))
	if errors.Is(err, sql.ErrNoRows) {
		return Offer{}, false, nil
	}
	if err != nil {
		return Offer{}, false, err
	}
	return o, true, nil
}

func (s *PGStore) Stats(ctx context.Context) (map[string]SupplierStats, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT supplier, count(*), count(*) FILTER (WHERE ean = ''), count(*) FILTER (WHERE available)
		FROM offers GROUP BY supplier`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SupplierStats{}
	for rows.Next() {
		var sup string
		var st SupplierStats
		if err := rows.Scan(&sup, &st.Offers, &st.WithoutEAN, &st.Available); err != nil {
			return nil, err
		}
		out[sup] = st
	}
	return out, rows.Err()
}
