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

	"github.com/gin-gonic/gin"

	"marketplace/semantic/internal/api"
	"marketplace/semantic/internal/fuseki"
	"marketplace/semantic/internal/ingest"
	"marketplace/semantic/internal/service"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	svc := service.New(
		ingest.NewClient(env("INGESTION_URL", "http://ingestion:8081")),
		fuseki.NewClient(env("FUSEKI_URL", "http://fuseki:3030/ds")),
		env("ONTOLOGY_FILE", "/data/marketplace.ttl"),
		log,
	)

	gin.SetMode(gin.ReleaseMode)
	srv := &http.Server{
		Addr:              ":" + env("SEMANTIC_PORT", "8083"),
		Handler:           api.New(svc, log),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      70 * time.Second, // o reload pode demorar
		IdleTimeout:       60 * time.Second,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// O ETL corre no arranque, em segundo plano: o ingestion e o Fuseki podem ainda estar a subir.
	go func() {
		if err := svc.LoadWithRetry(ctx, 5*time.Second, 60); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("carregamento inicial desistiu", "error", err.Error())
		}
	}()

	go func() {
		log.Info("semantic a escutar", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("erro no servidor", "error", err.Error())
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	cancel()
	shutdown, c2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer c2()
	_ = srv.Shutdown(shutdown)
	log.Info("semantic terminado")
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
