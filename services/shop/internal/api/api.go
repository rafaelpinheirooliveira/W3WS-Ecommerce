// Package api contém os endpoints do shop: registo, login e perfil.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"marketplace/shop/internal/auth"
	"marketplace/shop/internal/catalog"
	"marketplace/shop/internal/orders"
	"marketplace/shop/internal/users"
)

const (
	maxBody     = 64 << 10 // 64 KiB chega para um registo
	minPassword = 8
	maxPassword = 72 // limite do bcrypt: o que passa dos 72 bytes é ignorado
	maxName     = 100
)

type Deps struct {
	Orders     orders.Repository
	Catalog    catalog.Source
	Users      users.Repository
	Issuer     *auth.Issuer
	Logger     *slog.Logger
	BcryptCost int // 0 = valor por omissão do bcrypt
}

type handler struct {
	Deps
	dummyHash []byte
}

func New(d Deps) (*gin.Engine, error) {
	if d.BcryptCost == 0 {
		d.BcryptCost = bcrypt.DefaultCost
	}
	// Hash falso para o login gastar o mesmo tempo quando o email não existe.
	dummy, err := bcrypt.GenerateFromPassword([]byte("palavra-passe-falsa"), d.BcryptCost)
	if err != nil {
		return nil, err
	}
	h := &handler{Deps: d, dummyHash: dummy}

	r := gin.New()
	r.Use(gin.Recovery(), requestLog(d.Logger))
	r.GET("/health", h.health)
	r.POST("/api/v1/auth/register", h.register)
	r.POST("/api/v1/auth/login", h.login)
	r.GET("/api/v1/me", h.me)
	r.POST("/api/v1/orders", h.createOrder)
	r.GET("/api/v1/orders", h.listOrders)
	r.GET("/api/v1/orders/:id", h.getOrder)
	r.POST("/api/v1/orders/:id/deliver", h.deliverOrder)
	return r, nil
}

func (h *handler) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := h.Users.Ping(ctx); err != nil {
		h.Logger.Error("health: base de dados indisponível", "error", err.Error())
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

type registerReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

func (h *handler) register(c *gin.Context) {
	var in registerReq
	// DisallowUnknownFields: um campo "role" no pedido é um erro, por isso
	// ninguém consegue registar-se como admin.
	if !decode(c, &in) {
		return
	}
	email, ok := normalizeEmail(in.Email)
	name := strings.TrimSpace(in.Name)
	switch {
	case !ok:
		badRequest(c, "email inválido")
		return
	case len(in.Password) < minPassword || len(in.Password) > maxPassword:
		badRequest(c, "a palavra-passe deve ter entre 8 e 72 caracteres")
		return
	case name == "" || len(name) > maxName:
		badRequest(c, "nome obrigatório (até 100 caracteres)")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), h.BcryptCost)
	if err != nil {
		h.internal(c, "hash da palavra-passe", err)
		return
	}
	u := users.User{
		ID: users.NewID(), Email: email, Name: name,
		PasswordHash: string(hash),
		Role:         users.RoleBuyer, // o registo público só cria compradores
	}
	if err := h.Users.Create(c.Request.Context(), u); err != nil {
		if errors.Is(err, users.ErrEmailTaken) {
			c.JSON(http.StatusConflict, gin.H{"error": "email já registado"})
			return
		}
		h.internal(c, "criar utilizador", err)
		return
	}
	h.Logger.Info("utilizador registado", "user", u.ID, "request_id", c.GetHeader("X-Request-Id"))
	c.JSON(http.StatusCreated, publicUser(u))
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *handler) login(c *gin.Context) {
	var in loginReq
	if !decode(c, &in) {
		return
	}
	rid := c.GetHeader("X-Request-Id")
	email := strings.ToLower(strings.TrimSpace(in.Email))

	u, err := h.Users.ByEmail(c.Request.Context(), email)
	switch {
	case errors.Is(err, users.ErrNotFound):
		_ = bcrypt.CompareHashAndPassword(h.dummyHash, []byte(in.Password)) // igualar o tempo
		h.Logger.Warn("login falhado", "reason", "utilizador desconhecido", "request_id", rid)
		invalidCredentials(c)
		return
	case err != nil:
		h.internal(c, "procurar utilizador", err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		h.Logger.Warn("login falhado", "reason", "palavra-passe errada", "user", u.ID, "request_id", rid)
		invalidCredentials(c)
		return
	}
	token, err := h.Issuer.Issue(u.ID, u.Role)
	if err != nil {
		h.internal(c, "emitir token", err)
		return
	}
	h.Logger.Info("login", "user", u.ID, "request_id", rid)
	c.JSON(http.StatusOK, gin.H{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_in":   int(h.Issuer.TTL().Seconds()),
	})
}

// me devolve o utilizador do token. A identidade vem no cabeçalho X-User-Id,
// que só o gateway pode definir (o shop não tem porta publicada).
func (h *handler) me(c *gin.Context) {
	id := c.GetHeader("X-User-Id")
	if id == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
		return
	}
	u, err := h.Users.ByID(c.Request.Context(), id)
	switch {
	case errors.Is(err, users.ErrNotFound):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
	case err != nil:
		h.internal(c, "procurar utilizador", err)
	default:
		c.JSON(http.StatusOK, publicUser(u))
	}
}

// --- auxiliares ---

func publicUser(u users.User) gin.H { // nunca inclui o hash
	return gin.H{"id": u.ID, "email": u.Email, "name": u.Name, "role": u.Role}
}

func decode(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		badRequest(c, "pedido inválido")
		return false
	}
	return true
}

func normalizeEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || len(s) > 254 {
		return "", false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s { // recusa "Nome <a@b.pt>"
		return "", false
	}
	return s, true
}

func badRequest(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": msg})
}

// Mesma resposta para "email não existe" e "palavra-passe errada".
func invalidCredentials(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "credenciais inválidas"})
}

// internal regista o erro real e devolve ao cliente uma mensagem genérica.
func (h *handler) internal(c *gin.Context, what string, err error) {
	h.Logger.Error("erro interno", "op", what, "error", err.Error(), "request_id", c.GetHeader("X-Request-Id"))
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
}

func requestLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		rid := c.GetHeader("X-Request-Id") // vem do gateway
		if rid == "" {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			rid = hex.EncodeToString(b)
			c.Request.Header.Set("X-Request-Id", rid)
		}
		c.Next()
		log.Info("request", "method", c.Request.Method, "path", c.Request.URL.Path,
			"status", c.Writer.Status(), "latency_ms", time.Since(start).Milliseconds(), "request_id", rid)
	}
}
