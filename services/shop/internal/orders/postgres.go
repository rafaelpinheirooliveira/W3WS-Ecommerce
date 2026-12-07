package orders

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
)

type PGStore struct{ db *sql.DB }

func NewPGStore(db *sql.DB) *PGStore { return &PGStore{db: db} }

// Migrate corre depois da migração dos utilizadores (as encomendas referenciam shop.users).
const schema = `
CREATE TABLE IF NOT EXISTS shop.orders (
	id           TEXT PRIMARY KEY,
	user_id      TEXT NOT NULL REFERENCES shop.users(id),
	status       TEXT NOT NULL CHECK (status IN ('placed', 'delivered')),
	total_cents  BIGINT NOT NULL CHECK (total_cents >= 0),
	created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
	delivered_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS orders_user_idx ON shop.orders (user_id, created_at DESC);
CREATE TABLE IF NOT EXISTS shop.order_lines (
	order_id            TEXT NOT NULL REFERENCES shop.orders(id) ON DELETE CASCADE,
	position            INT NOT NULL,
	supplier            TEXT NOT NULL,
	offer_ref           TEXT NOT NULL,
	name                TEXT NOT NULL,
	unit_price_excl_vat NUMERIC(12,4) NOT NULL CHECK (unit_price_excl_vat >= 0),
	vat_rate            NUMERIC(5,2) NOT NULL CHECK (vat_rate >= 0),
	quantity            INT NOT NULL CHECK (quantity BETWEEN 1 AND 99),
	line_total_cents    BIGINT NOT NULL CHECK (line_total_cents >= 0),
	PRIMARY KEY (order_id, position)
);`

func (s *PGStore) Migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, schema)
	return err
}

// Create grava a encomenda e as linhas numa só transação: ou fica tudo ou não fica nada.
func (s *PGStore) Create(ctx context.Context, o Order) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO shop.orders (id, user_id, status, total_cents) VALUES ($1, $2, $3, $4)`,
		o.ID, o.UserID, o.Status, o.TotalCents); err != nil {
		return err
	}
	for i, l := range o.Lines {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO shop.order_lines (order_id, position, supplier, offer_ref, name,
			   unit_price_excl_vat, vat_rate, quantity, line_total_cents)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			o.ID, i, l.Supplier, l.OfferRef, l.Name, l.UnitPriceExclVat, l.VatRate, l.Quantity, l.LineTotalCents); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const orderCols = `id, user_id, status, total_cents, created_at, delivered_at`

func scanOrder(row interface{ Scan(...any) error }) (Order, error) {
	var o Order
	var delivered sql.NullTime
	if err := row.Scan(&o.ID, &o.UserID, &o.Status, &o.TotalCents, &o.CreatedAt, &delivered); err != nil {
		return Order{}, err
	}
	if delivered.Valid {
		t := delivered.Time
		o.DeliveredAt = &t
	}
	return o, nil
}

func (s *PGStore) ByID(ctx context.Context, id string) (Order, error) {
	o, err := scanOrder(s.db.QueryRowContext(ctx, `SELECT `+orderCols+` FROM shop.orders WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, err
	}
	lines, err := s.lines(ctx, []string{id})
	if err != nil {
		return Order{}, err
	}
	o.Lines = lines[id]
	return o, nil
}

func (s *PGStore) ListByUser(ctx context.Context, userID string, limit int) ([]Order, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+orderCols+` FROM shop.orders WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	ids := []string{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
		ids = append(ids, o.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lines, err := s.lines(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Lines = lines[out[i].ID]
	}
	return out, nil
}

func (s *PGStore) lines(ctx context.Context, ids []string) (map[string][]Line, error) {
	out := map[string][]Line{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT order_id, supplier, offer_ref, name, unit_price_excl_vat, vat_rate, quantity, line_total_cents
		   FROM shop.order_lines WHERE order_id = ANY($1) ORDER BY order_id, position`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var l Line
		if err := rows.Scan(&id, &l.Supplier, &l.OfferRef, &l.Name, &l.UnitPriceExclVat, &l.VatRate, &l.Quantity, &l.LineTotalCents); err != nil {
			return nil, err
		}
		out[id] = append(out[id], l)
	}
	return out, rows.Err()
}

func (s *PGStore) MarkDelivered(ctx context.Context, id, userID string) (Order, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE shop.orders SET status = 'delivered', delivered_at = $3
		  WHERE id = $1 AND user_id = $2 AND status = 'placed'`, id, userID, time.Now().UTC())
	if err != nil {
		return Order{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Order{}, err
	}
	o, err := s.ByID(ctx, id)
	if err != nil {
		return Order{}, err
	}
	if n == 0 {
		if o.UserID != userID {
			return Order{}, ErrNotFound // não revelar que existe
		}
		return Order{}, ErrBadState
	}
	return o, nil
}
