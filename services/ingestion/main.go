package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"marketplace/ingestion/internal/api"
	"marketplace/ingestion/internal/catalog"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	port := env("PORT", "8081")
	dataDir := env("DATA_DIR", "/data")

	startCtx, cancelStart := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelStart()

	// Com DATABASE_URL usa PostgreSQL; sem ela, guarda em memória (útil para desenvolvimento)
	var repo catalog.Repository
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		pg, err := catalog.OpenPostgres(startCtx, dsn)
		if err != nil {
			log.Error("arranque falhou", "error", err) // não registar o DSN: contém a palavra-passe
			os.Exit(1)
		}
		defer pg.Close()
		repo = pg
		log.Info("armazenamento: PostgreSQL")
	} else {
		repo = catalog.NewMemoryStore()
		log.Warn("DATABASE_URL não definida: armazenamento em memória (os dados perdem-se ao parar)")
	}

	if err := catalog.LoadDir(startCtx, dataDir, repo, log); err != nil {
		log.Error("arranque falhou", "error", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           api.NewRouter(repo, log),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Encerramento limpo quando o Docker envia SIGTERM (docker compose down)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Info("serviço a escutar", "port", port, "data_dir", dataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("servidor terminou", "error", err)
			os.Exit(1)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("serviço terminado")
}
