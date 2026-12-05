// Package api expõe o serviço semantic por REST/JSON.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"marketplace/semantic/internal/reconcile"
	"marketplace/semantic/internal/service"
	"marketplace/semantic/internal/sparql"
)

// Backend é o que a API precisa do serviço (permite testar com um falso).
type Backend interface {
	Load(ctx context.Context) (service.Status, error)
	Status() service.Status
	Report() reconcile.Result
	Run(ctx context.Context, query string) (sparql.Result, error)
	Ping(ctx context.Context) error
}

const headerRole = "X-User-Role" // definido pelo gateway depois de validar o JWT

type handler struct {
	be  Backend
	log *slog.Logger
}

func New(be Backend, log *slog.Logger) *gin.Engine {
	h := &handler{be: be, log: log}
	r := gin.New()
	r.Use(gin.Recovery(), requestLog(log))
	r.GET("/health", h.health)

	v1 := r.Group("/api/v1/semantic")
	v1.GET("/status", h.status)
	v1.GET("/queries", h.listQueries)
	v1.GET("/queries/:id", h.runQuery)
	v1.GET("/reconciliation", h.reconciliation)
	v1.POST("/reload", adminOnly(), h.reload)
	v1.POST("/sparql", adminOnly(), h.freeQuery)
	return r
}

func (h *handler) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	if err := h.be.Ping(ctx); err != nil {
		h.log.Error("health: Fuseki indisponível", "error", err.Error())
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "loaded": h.be.Status().Loaded})
}

func (h *handler) status(c *gin.Context) { c.JSON(http.StatusOK, h.be.Status()) }

func (h *handler) reconciliation(c *gin.Context) { c.JSON(http.StatusOK, h.be.Report()) }

func (h *handler) listQueries(c *gin.Context) {
	qs := sparql.Predefined()
	out := make([]sparql.Query, len(qs))
	for i, q := range qs {
		q.Text = "" // a lista não inclui o texto; vem em /queries/:id
		out[i] = q
	}
	c.JSON(http.StatusOK, gin.H{"queries": out})
}

func (h *handler) runQuery(c *gin.Context) {
	q, ok := sparql.Find(c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "consulta não encontrada"})
		return
	}
	res, err := h.be.Run(c.Request.Context(), q.Text)
	if err != nil {
		h.internal(c, "executar consulta "+q.ID, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": q.ID, "title": q.Title, "question": q.Description,
		"query": q.Text, "vars": res.Vars, "rows": res.Rows, "count": len(res.Rows)})
}

func (h *handler) freeQuery(c *gin.Context) {
	var in struct {
		Query string `json:"query"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := decodeStrict(c, &in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "pedido inválido"})
		return
	}
	if err := sparql.Validate(in.Query); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	res, err := h.be.Run(c.Request.Context(), in.Query)
	if err != nil {
		// uma consulta livre pode estar mal escrita: o erro do Fuseki é útil, mas só o
		// administrador a chega aqui e a mensagem vai truncada.
		h.log.Warn("consulta livre falhou", "error", err.Error(), "request_id", c.GetHeader("X-Request-Id"))
		c.JSON(http.StatusBadRequest, gin.H{"error": "o Fuseki não aceitou a consulta (ver sintaxe)"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"vars": res.Vars, "rows": res.Rows, "boolean": res.Boolean, "count": len(res.Rows)})
}

func (h *handler) reload(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()
	st, err := h.be.Load(ctx)
	switch {
	case errors.Is(err, service.ErrBusy):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case err != nil:
		h.internal(c, "recarregar", err)
	default:
		c.JSON(http.StatusOK, st)
	}
}

// adminOnly: o gateway já validou o token e pôs o papel em X-User-Role (e apaga qualquer
// valor vindo do cliente). Este serviço não tem porta publicada, por isso confia nesse cabeçalho.
func adminOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader(headerRole) != "admin" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "reservado a administradores"})
			return
		}
		c.Next()
	}
}

func (h *handler) internal(c *gin.Context, what string, err error) {
	h.log.Error("erro interno", "op", what, "error", err.Error(), "request_id", c.GetHeader("X-Request-Id"))
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
}

func requestLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		rid := c.GetHeader("X-Request-Id")
		if rid == "" {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			rid = hex.EncodeToString(b)
			c.Request.Header.Set("X-Request-Id", rid)
		}
		c.Next()
		if c.Request.URL.Path == "/health" && c.Writer.Status() == http.StatusOK {
			return // evita encher o log com os healthchecks do Docker
		}
		log.Info("request", "method", c.Request.Method, "path", c.Request.URL.Path,
			"status", c.Writer.Status(), "latency_ms", time.Since(start).Milliseconds(),
			"user", c.GetHeader("X-User-Id"), "request_id", rid)
	}
}
