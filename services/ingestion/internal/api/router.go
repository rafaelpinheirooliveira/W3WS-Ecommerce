// Package api expõe o catálogo normalizado por REST/JSON.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"marketplace/ingestion/internal/catalog"
)

const (
	defaultLimit = 50
	maxLimit     = 500
)

func NewRouter(repo catalog.Repository, log *slog.Logger) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), requestLogger(log))

	// /health verifica também a base de dados: se ela cair, o healthcheck do Docker avisa
	r.GET("/health", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := repo.Ping(ctx); err != nil {
			log.Error("health: base de dados indisponível", "error", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "service": "ingestion"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "ingestion"})
	})

	v1 := r.Group("/api/v1")
	v1.GET("/offers", listOffers(repo, log))
	v1.GET("/offers/:ref", getOffer(repo, log))
	v1.GET("/stats", stats(repo, log))
	return r
}

// requestLogger regista cada pedido em JSON estruturado (requisito R4: event logging).
func requestLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info("request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
		)
	}
}

func badRequest(c *gin.Context, msg string) {
	c.JSON(http.StatusBadRequest, gin.H{"error": msg})
}

// internalError regista o erro real no log e devolve ao cliente uma mensagem genérica:
// detalhes de SQL ou de rede não devem sair para fora do serviço.
func internalError(c *gin.Context, log *slog.Logger, err error) {
	log.Error("erro interno", "path", c.Request.URL.Path, "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
}

func stats(repo catalog.Repository, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		st, err := repo.Stats(c.Request.Context())
		if err != nil {
			internalError(c, log, err)
			return
		}
		c.JSON(http.StatusOK, st)
	}
}

func listOffers(repo catalog.Repository, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		f := catalog.Filter{
			Supplier: strings.ToUpper(c.Query("supplier")),
			EAN:      c.Query("ean"),
			Brand:    c.Query("brand"),
		}
		if f.Supplier != "" && f.Supplier != "A" && f.Supplier != "B" {
			badRequest(c, "supplier tem de ser A ou B")
			return
		}
		limit, offset := defaultLimit, 0
		if v := c.Query("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > maxLimit {
				badRequest(c, "limit tem de estar entre 1 e "+strconv.Itoa(maxLimit))
				return
			}
			limit = n
		}
		if v := c.Query("offset"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				badRequest(c, "offset tem de ser um inteiro >= 0")
				return
			}
			offset = n
		}
		items, total, err := repo.List(c.Request.Context(), f, limit, offset)
		if err != nil {
			internalError(c, log, err)
			return
		}
		if items == nil {
			items = []catalog.Offer{} // devolver [] e não null
		}
		c.JSON(http.StatusOK, gin.H{"total": total, "limit": limit, "offset": offset, "items": items})
	}
}

func getOffer(repo catalog.Repository, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		o, ok, err := repo.Get(c.Request.Context(), c.Param("ref"))
		if err != nil {
			internalError(c, log, err)
			return
		}
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "oferta não encontrada"})
			return
		}
		c.JSON(http.StatusOK, o)
	}
}
