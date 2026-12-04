package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"marketplace/gateway/internal/auth"
	"marketplace/gateway/internal/server"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	verifier, err := auth.NewVerifier(os.Getenv("JWT_SECRET"))
	if err != nil {
		log.Error("configuração inválida", "error", err.Error())
		os.Exit(1)
	}

	ingestion, err := url.Parse(env("INGESTION_URL", "http://ingestion:8081"))
	if err != nil {
		log.Error("INGESTION_URL inválido", "error", err.Error())
		os.Exit(1)
	}

	// Tabela de rotas: acrescentar aqui os serviços novos (shop, semantic, ...).
	routes := []server.Route{
		{Method: http.MethodGet, Path: "/api/v1/offers", Target: ingestion},
		{Method: http.MethodGet, Path: "/api/v1/offers/:ref", Target: ingestion},
		{Method: http.MethodGet, Path: "/api/v1/stats", Target: ingestion},
	}

	gin.SetMode(gin.ReleaseMode)
	srv := &http.Server{
		Addr:              ":" + env("GATEWAY_PORT", "8080"),
		Handler:           server.New(server.Config{Verifier: verifier, Routes: routes, Logger: log}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("gateway a escutar", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("erro no servidor", "error", err.Error())
			os.Exit(1)
		}
	}()

	// Encerramento limpo: termina os pedidos em curso antes de sair.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Error("encerramento forçado", "error", err.Error())
	}
	log.Info("gateway terminado")
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
