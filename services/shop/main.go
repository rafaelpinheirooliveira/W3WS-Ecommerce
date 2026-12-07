package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"

	"marketplace/shop/internal/api"
	"marketplace/shop/internal/auth"
	"marketplace/shop/internal/catalog"
	"marketplace/shop/internal/orders"
	"marketplace/shop/internal/users"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	fatal := func(msg string, err error) {
		log.Error(msg, "error", err.Error())
		os.Exit(1)
	}

	ttl, err := time.ParseDuration(env("JWT_TTL", "1h"))
	if err != nil {
		fatal("JWT_TTL inválido", err)
	}
	issuer, err := auth.NewIssuer(os.Getenv("JWT_SECRET"), ttl)
	if err != nil {
		fatal("configuração inválida", err)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fatal("configuração inválida", errors.New("DATABASE_URL em falta"))
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		fatal("abrir base de dados", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	store := users.NewPGStore(db)
	if err := store.Migrate(ctx); err != nil {
		cancel()
		fatal("migração", err)
	}
	orderStore := orders.NewPGStore(db)
	if err := orderStore.Migrate(ctx); err != nil { // depois dos utilizadores: referencia shop.users
		cancel()
		fatal("migração das encomendas", err)
	}
	if err := seedAdmin(ctx, store, log); err != nil {
		cancel()
		fatal("criar administrador", err)
	}
	cancel()

	gin.SetMode(gin.ReleaseMode)
	router, err := api.New(api.Deps{
		Users: store, Issuer: issuer, Logger: log,
		Orders:  orderStore,
		Catalog: catalog.NewClient(env("INGESTION_URL", "http://ingestion:8081")),
	})
	if err != nil {
		fatal("router", err)
	}
	srv := &http.Server{
		Addr:              ":" + env("SHOP_PORT", "8082"),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		log.Info("shop a escutar", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fatal("erro no servidor", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, c2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer c2()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("shop terminado")
}

// seedAdmin cria o administrador de demonstração se ainda não existir.
// É idempotente e não há nenhum endpoint que atribua este papel.
func seedAdmin(ctx context.Context, store users.Repository, log *slog.Logger) error {
	email, pass := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))), os.Getenv("ADMIN_PASSWORD")
	if email == "" || pass == "" {
		log.Info("sem ADMIN_EMAIL/ADMIN_PASSWORD: administrador não criado")
		return nil
	}
	if len(pass) < 8 || len(pass) > 72 {
		return errors.New("ADMIN_PASSWORD deve ter entre 8 e 72 caracteres")
	}
	if _, err := store.ByEmail(ctx, email); err == nil {
		return nil
	} else if !errors.Is(err, users.ErrNotFound) {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	err = store.Create(ctx, users.User{
		ID: users.NewID(), Email: email, Name: "Administrador",
		PasswordHash: string(hash), Role: users.RoleAdmin,
	})
	if err == nil {
		log.Info("administrador de demonstração criado")
	}
	if errors.Is(err, users.ErrEmailTaken) {
		return nil
	}
	return err
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
