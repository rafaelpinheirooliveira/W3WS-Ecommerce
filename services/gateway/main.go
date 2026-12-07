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

	shop, err := url.Parse(env("SHOP_URL", "http://shop:8082"))
	if err != nil {
		log.Error("SHOP_URL inválido", "error", err.Error())
		os.Exit(1)
	}

	semantic, err := url.Parse(env("SEMANTIC_URL", "http://semantic:8083"))
	if err != nil {
		log.Error("SEMANTIC_URL inválido", "error", err.Error())
		os.Exit(1)
	}

	reputation, err := url.Parse(env("REPUTATION_URL", "http://reputation:8084"))
	if err != nil {
		log.Error("REPUTATION_URL inválido", "error", err.Error())
		os.Exit(1)
	}

	// Tabela de rotas: acrescentar aqui os serviços novos (shop, semantic, ...).
	routes := []server.Route{
		{Method: http.MethodGet, Path: "/api/v1/offers", Target: ingestion},
		{Method: http.MethodGet, Path: "/api/v1/offers/:ref", Target: ingestion},
		{Method: http.MethodGet, Path: "/api/v1/stats", Target: ingestion},
		// shop: registo e login são públicos (ainda não há token); /me exige JWT.
		{Method: http.MethodPost, Path: "/api/v1/auth/register", Target: shop, Public: true},
		{Method: http.MethodPost, Path: "/api/v1/auth/login", Target: shop, Public: true},
		{Method: http.MethodGet, Path: "/api/v1/me", Target: shop},
		// encomendas (shop): sempre com JWT; o shop só mostra a cada utilizador as suas.
		{Method: http.MethodPost, Path: "/api/v1/orders", Target: shop},
		{Method: http.MethodGet, Path: "/api/v1/orders", Target: shop},
		{Method: http.MethodGet, Path: "/api/v1/orders/:id", Target: shop},
		{Method: http.MethodPost, Path: "/api/v1/orders/:id/deliver", Target: shop},
		// semantic: consultas predefinidas para qualquer utilizador autenticado; o reload e o
		// SPARQL livre são reservados a administradores (o semantic verifica X-User-Role).
		{Method: http.MethodGet, Path: "/api/v1/semantic/status", Target: semantic},
		{Method: http.MethodGet, Path: "/api/v1/semantic/queries", Target: semantic},
		{Method: http.MethodGet, Path: "/api/v1/semantic/queries/:id", Target: semantic},
		{Method: http.MethodGet, Path: "/api/v1/semantic/reconciliation", Target: semantic},
		{Method: http.MethodPost, Path: "/api/v1/semantic/reload", Target: semantic},
		{Method: http.MethodPost, Path: "/api/v1/semantic/sparql", Target: semantic},
		// reputation (Web 3.0): ler é para qualquer utilizador autenticado; avaliar exige login e
		// o serviço usa o X-User-Id que o gateway acabou de validar.
		{Method: http.MethodGet, Path: "/api/v1/reputation/status", Target: reputation},
		{Method: http.MethodGet, Path: "/api/v1/reputation/suppliers/:supplier", Target: reputation},
		{Method: http.MethodGet, Path: "/api/v1/reputation/suppliers/:supplier/ratings", Target: reputation},
		{Method: http.MethodGet, Path: "/api/v1/reputation/transactions/:hash", Target: reputation},
		{Method: http.MethodPost, Path: "/api/v1/reputation/ratings", Target: reputation},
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
