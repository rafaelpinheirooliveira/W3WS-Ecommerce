// Package api expõe a reputação dos fornecedores (guardada na blockchain) por REST/JSON.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"marketplace/reputation/internal/chain"
	"marketplace/reputation/internal/shop"
)

type Deps struct {
	Orders    shop.Verifier // nil = não verifica encomendas (só para testes; em produção vem do shop)
	Chain     chain.Client
	Suppliers []string // códigos aceites, por exemplo A e B
	Explorer  string   // base do explorador de blocos, por exemplo https://sepolia.etherscan.io
	Logger    *slog.Logger
}

type handler struct {
	Deps
	allowed map[string]bool
}

var txHash = regexp.MustCompile(`^0x[0-9a-fA-F]{64}$`)

func New(d Deps) *gin.Engine {
	h := &handler{Deps: d, allowed: map[string]bool{}}
	for _, s := range d.Suppliers {
		h.allowed[s] = true
	}
	r := gin.New()
	r.Use(gin.Recovery(), requestLog(d.Logger))
	// /health não depende da blockchain: um RPC externo em baixo não deve fazer o contentor parecer avariado.
	r.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })

	v1 := r.Group("/api/v1/reputation")
	v1.GET("/status", h.status)
	v1.GET("/suppliers/:supplier", h.supplier)
	v1.GET("/suppliers/:supplier/ratings", h.ratings)
	v1.GET("/transactions/:hash", h.transaction)
	v1.POST("/ratings", h.submit)
	return r
}

func (h *handler) status(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	info, err := h.Chain.Info(ctx)
	if err != nil {
		h.chainError(c, "status", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"chain": info, "suppliers": h.Suppliers, "explorer": h.Explorer + "/address/" + info.Contract})
}

func (h *handler) supplier(c *gin.Context) {
	sup, ok := h.supplierParam(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	n, err := h.Chain.Count(ctx, sup)
	if err != nil {
		h.chainError(c, "contar avaliações", err)
		return
	}
	avg, err := h.Chain.AverageX100(ctx, sup)
	if err != nil {
		h.chainError(c, "média", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"supplier": sup, "supplierId": h.Chain.SupplierID(sup),
		"ratingCount": n, "averageX100": avg, "average": float64(avg) / 100})
}

const maxPage = 50

func (h *handler) ratings(c *gin.Context) {
	sup, ok := h.supplierParam(c)
	if !ok {
		return
	}
	limit, offset := uint64(20), uint64(0)
	if v := c.Query("limit"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil || n < 1 || n > maxPage {
			badRequest(c, "limit tem de estar entre 1 e "+strconv.Itoa(maxPage))
			return
		}
		limit = n
	}
	if v := c.Query("offset"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			badRequest(c, "offset tem de ser um inteiro >= 0")
			return
		}
		offset = n
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	total, err := h.Chain.Count(ctx, sup)
	if err != nil {
		h.chainError(c, "contar avaliações", err)
		return
	}
	items := []chain.Rating{}
	for i := offset; i < total && i < offset+limit; i++ {
		r, err := h.Chain.Rating(ctx, sup, i)
		if err != nil {
			h.chainError(c, "ler avaliação", err)
			return
		}
		r.Index = i
		items = append(items, r)
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "limit": limit, "offset": offset, "items": items})
}

type submitReq struct {
	Supplier string `json:"supplier"`
	OrderID  string `json:"orderId"`
	Score    int    `json:"score"`
}

func (h *handler) submit(c *gin.Context) {
	user := c.GetHeader("X-User-Id") // definido pelo gateway depois de validar o JWT
	if user == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
		return
	}
	var in submitReq
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		badRequest(c, "pedido inválido")
		return
	}
	sup := strings.ToUpper(strings.TrimSpace(in.Supplier))
	order := strings.TrimSpace(in.OrderID)
	switch {
	case !h.allowed[sup]:
		badRequest(c, "fornecedor desconhecido")
		return
	case order == "" || len(order) > 64:
		badRequest(c, "orderId obrigatório (até 64 caracteres)")
		return
	case in.Score < 1 || in.Score > 5:
		badRequest(c, "score tem de estar entre 1 e 5")
		return
	}
	if !h.Chain.CanWrite() {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "o registo de avaliações não está ativo (serviço em modo só de leitura)"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	if h.Orders != nil && !h.verifyOrder(c, ctx, user, order, sup) {
		return
	}
	// Verificar antes de enviar evita gastar gas numa transação que o contrato ia recusar.
	done, err := h.Chain.HasRated(ctx, sup, user, order)
	if err != nil {
		h.chainError(c, "verificar duplicado", err)
		return
	}
	if done {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "esta encomenda já avaliou este fornecedor"})
		return
	}
	hash, err := h.Chain.Submit(ctx, sup, user, order, uint8(in.Score))
	if err != nil {
		h.chainError(c, "registar avaliação", err)
		return
	}
	h.Logger.Info("avaliação enviada para a blockchain", "supplier", sup, "score", in.Score,
		"user", user, "tx", hash, "request_id", c.GetHeader("X-Request-Id"))
	// 202: a transação foi enviada mas só conta quando for incluída num bloco (~12 s na Sepolia).
	c.JSON(http.StatusAccepted, gin.H{"status": "pending", "txHash": hash, "explorer": h.Explorer + "/tx/" + hash})
}

// verifyOrder confirma com o shop que a encomenda é do utilizador, foi entregue e inclui o fornecedor.
func (h *handler) verifyOrder(c *gin.Context, ctx context.Context, user, order, supplier string) bool {
	err := h.Orders.Verify(ctx, user, order, supplier)
	switch {
	case err == nil:
		return true
	case errors.Is(err, shop.ErrOrderNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "encomenda não encontrada"})
	case errors.Is(err, shop.ErrNotDelivered):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "só se pode avaliar uma encomenda já entregue"})
	case errors.Is(err, shop.ErrSupplierNotInOrder):
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": "a encomenda não inclui este fornecedor"})
	default:
		h.Logger.Error("verificação da encomenda falhou", "error", err.Error(), "request_id", c.GetHeader("X-Request-Id"))
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "não foi possível verificar a encomenda"})
	}
	return false
}

func (h *handler) transaction(c *gin.Context) {
	hash := c.Param("hash")
	if !txHash.MatchString(hash) {
		badRequest(c, "hash inválido")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	tx, err := h.Chain.Tx(ctx, hash)
	if errors.Is(err, chain.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "transação desconhecida"})
		return
	}
	if err != nil {
		h.chainError(c, "estado da transação", err)
		return
	}
	c.JSON(http.StatusOK, tx)
}

// --- auxiliares ---

func (h *handler) supplierParam(c *gin.Context) (string, bool) {
	sup := strings.ToUpper(c.Param("supplier"))
	if !h.allowed[sup] {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "fornecedor desconhecido"})
		return "", false
	}
	return sup, true
}

func badRequest(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": msg})
}

// chainError regista o erro real (pode conter URLs do RPC) e devolve uma mensagem genérica.
func (h *handler) chainError(c *gin.Context, what string, err error) {
	h.Logger.Error("erro na blockchain", "op", what, "error", err.Error(), "request_id", c.GetHeader("X-Request-Id"))
	switch {
	case errors.Is(err, chain.ErrUnavailable):
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "blockchain indisponível (a ligar ou sem configuração)"})
	case errors.Is(err, chain.ErrReadOnly):
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "serviço em modo só de leitura"})
	default:
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "falha na comunicação com a blockchain"})
	}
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
			return
		}
		log.Info("request", "method", c.Request.Method, "path", c.Request.URL.Path,
			"status", c.Writer.Status(), "latency_ms", time.Since(start).Milliseconds(),
			"user", c.GetHeader("X-User-Id"), "request_id", rid)
	}
}
