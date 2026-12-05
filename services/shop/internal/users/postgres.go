package users

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
)

// PGStore guarda os utilizadores no esquema "shop" do PostgreSQL. O ingestion
// usa as suas tabelas; cada serviço é dono dos seus dados.
type PGStore struct{ db *sql.DB }

func NewPGStore(db *sql.DB) *PGStore { return &PGStore{db: db} }

const schema = `
CREATE SCHEMA IF NOT EXISTS shop;
CREATE TABLE IF NOT EXISTS shop.users (
	id            TEXT PRIMARY KEY,
	email         TEXT NOT NULL UNIQUE CHECK (email = lower(email)),
	name          TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
	password_hash TEXT NOT NULL,
	role          TEXT NOT NULL CHECK (role IN ('buyer', 'admin')),
	created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);`

// Migrate é idempotente: pode correr em todos os arranques.
func (s *PGStore) Migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, schema)
	return err
}

func (s *PGStore) Create(ctx context.Context, u User) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO shop.users (id, email, name, password_hash, role) VALUES ($1, $2, $3, $4, $5)`,
		u.ID, u.Email, u.Name, u.PasswordHash, u.Role)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" { // unique_violation
		return ErrEmailTaken
	}
	return err
}

func (s *PGStore) ByEmail(ctx context.Context, email string) (User, error) {
	return s.one(ctx, `SELECT id, email, name, password_hash, role, created_at FROM shop.users WHERE email = $1`, email)
}

func (s *PGStore) ByID(ctx context.Context, id string) (User, error) {
	return s.one(ctx, `SELECT id, email, name, password_hash, role, created_at FROM shop.users WHERE id = $1`, id)
}

func (s *PGStore) one(ctx context.Context, q string, arg string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, q, arg).Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (s *PGStore) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
