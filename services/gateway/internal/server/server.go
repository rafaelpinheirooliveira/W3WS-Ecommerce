// Package server contém o router do gateway: autenticação, logging e proxy.
package server

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"marketplace/gateway/internal/auth"
)

const (
	headerUserID    = "X-User-Id"
	headerUserRole  = "X-User-Role"
	headerRequestID = "X-Request-Id"
	ctxClaims       = "claims"
)

// Route é uma entrada da lista de rotas permitidas. O que não está listado
// nunca chega a um serviço interno (lista de permissões, não proxy aberto).
type Route struct {
	Method string
	Path   string // sintaxe do Gin, por exemplo /api/v1/offers/:ref
	Target *url.URL
	Public bool // true = não exige JWT (ex.: login)
}

type Config struct {
	Verifier *auth.Verifier
	Routes   []Route
	Logger   *slog.Logger
}

func New(cfg Config) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), requestLog(cfg.Logger))

	// Liveness do próprio gateway; não depende de nenhum serviço interno.
	r.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })

	proxies := map[string]*httputil.ReverseProxy{}
	for _, rt := range cfg.Routes {
		key := rt.Target.String()
		if _, ok := proxies[key]; !ok {
			proxies[key] = newProxy(rt.Target, cfg.Logger)
		}
		handlers := []gin.HandlerFunc{stripIdentity()}
		if !rt.Public {
			handlers = append(handlers, authenticate(cfg.Verifier, cfg.Logger))
		}
		handlers = append(handlers, forward(proxies[key]))
		r.Handle(rt.Method, rt.Path, handlers...)
	}

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "rota não encontrada"})
	})
	return r
}

// stripIdentity remove cabeçalhos que só o gateway pode definir. Sem isto, um
// cliente podia enviar X-User-Role: admin e o serviço interno acreditava.
func stripIdentity() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Header.Del(headerUserID)
		c.Request.Header.Del(headerUserRole)
		c.Next()
	}
}

func authenticate(v *auth.Verifier, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		scheme, raw, ok := strings.Cut(h, " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || raw == "" {
			deny(c, log, "cabeçalho Authorization ausente ou mal formado")
			return
		}
		claims, err := v.Parse(strings.TrimSpace(raw))
		if err != nil {
			deny(c, log, err.Error())
			return
		}
		c.Set(ctxClaims, claims)
		// Os serviços internos recebem a identidade já validada.
		c.Request.Header.Set(headerUserID, claims.Subject)
		c.Request.Header.Set(headerUserRole, claims.Role)
		// O token não precisa de viajar para dentro da rede.
		c.Request.Header.Del("Authorization")
		c.Next()
	}
}

// deny responde sempre igual (o cliente não aprende porque falhou) e regista
// o motivo real no log.
func deny(c *gin.Context, log *slog.Logger, reason string) {
	log.Warn("pedido não autenticado", "path", c.Request.URL.Path, "reason", reason,
		"request_id", c.Writer.Header().Get(headerRequestID))
	c.Header("WWW-Authenticate", "Bearer")
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "token inválido ou em falta"})
}

func forward(p *httputil.ReverseProxy) gin.HandlerFunc {
	return func(c *gin.Context) {
		p.ServeHTTP(c.Writer, c.Request)
	}
}

func newProxy(target *url.URL, log *slog.Logger) *httputil.ReverseProxy {
	p := httputil.NewSingleHostReverseProxy(target)
	p.Transport = &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       60 * time.Second,
	}
	// Se o serviço interno falhar, o cliente vê 502 sem detalhes internos.
	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Error("serviço interno indisponível", "target", target.Host, "path", r.URL.Path,
			"request_id", r.Header.Get(headerRequestID), "error", err.Error())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"serviço indisponível"}`))
	}
	return p
}

// requestLog gera um X-Request-Id (também enviado ao serviço interno) e
// regista cada pedido em JSON, no mesmo estilo do ingestion.
func requestLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		id := newRequestID()
		c.Request.Header.Set(headerRequestID, id)
		c.Header(headerRequestID, id)

		c.Next()

		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
			"request_id", id,
		}
		if v, ok := c.Get(ctxClaims); ok {
			attrs = append(attrs, "user", v.(*auth.Claims).Subject)
		}
		log.Info("request", attrs...)
	}
}

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
