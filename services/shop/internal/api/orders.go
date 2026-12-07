package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"marketplace/shop/internal/catalog"
	"marketplace/shop/internal/orders"
	"marketplace/shop/internal/users"
)

const (
	maxLines   = 20
	maxQty     = 99
	maxListed  = 50
	defaultVat = 6.0 // o fornecedor B não publica o IVA; o leite tem a taxa reduzida de 6 %
)

type orderLineReq struct {
	Ref      string `json:"ref"`
	Quantity int    `json:"quantity"`
}

type orderReq struct {
	Lines []orderLineReq `json:"lines"`
}

// createOrder cria uma encomenda. O cliente só diz QUE ofertas e QUANTAS: preço, IVA, stock e
// disponibilidade vêm sempre do catálogo (ingestion), nunca do pedido.
func (h *handler) createOrder(c *gin.Context) {
	user, ok := h.currentUser(c)
	if !ok {
		return
	}
	var in orderReq
	if !decode(c, &in) {
		return
	}
	if len(in.Lines) < 1 || len(in.Lines) > maxLines {
		badRequest(c, "a encomenda deve ter entre 1 e 20 linhas")
		return
	}
	seen := map[string]bool{}
	for _, l := range in.Lines {
		ref := strings.TrimSpace(l.Ref)
		switch {
		case ref == "" || len(ref) > 40:
			badRequest(c, "ref inválida")
			return
		case l.Quantity < 1 || l.Quantity > maxQty:
			badRequest(c, "a quantidade deve estar entre 1 e 99")
			return
		case seen[ref]:
			badRequest(c, "oferta repetida na encomenda: "+ref)
			return
		}
		seen[ref] = true
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	order := orders.Order{ID: orders.NewID(), UserID: user.ID, Status: orders.StatusPlaced}
	for _, l := range in.Lines {
		ref := strings.TrimSpace(l.Ref)
		offer, err := h.Catalog.Offer(ctx, ref)
		switch {
		case errors.Is(err, catalog.ErrNotFound):
			c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": "a oferta " + ref + " não existe"})
			return
		case err != nil:
			h.Logger.Error("catálogo indisponível", "ref", ref, "error", err.Error(), "request_id", c.GetHeader("X-Request-Id"))
			c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "catálogo indisponível"})
			return
		case !offer.Available:
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "a oferta " + ref + " não está disponível"})
			return
		case offer.Stock != nil && l.Quantity > *offer.Stock:
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "stock insuficiente para a oferta " + ref})
			return
		}
		vat := defaultVat
		if offer.VatRate != nil {
			vat = *offer.VatRate
		}
		line := orders.Line{
			Supplier: offer.Supplier, OfferRef: offer.Ref, Name: offer.Name,
			UnitPriceExclVat: offer.PriceExclVat, VatRate: vat, Quantity: l.Quantity,
			LineTotalCents: orders.LineTotalCents(offer.PriceExclVat, vat, l.Quantity),
		}
		order.Lines = append(order.Lines, line)
		order.TotalCents += line.LineTotalCents
	}

	if err := h.Orders.Create(ctx, order); err != nil {
		h.internal(c, "criar encomenda", err)
		return
	}
	created, err := h.Orders.ByID(ctx, order.ID)
	if err != nil {
		h.internal(c, "ler encomenda criada", err)
		return
	}
	h.Logger.Info("encomenda criada", "order", order.ID, "user", user.ID, "lines", len(order.Lines),
		"total_cents", order.TotalCents, "request_id", c.GetHeader("X-Request-Id"))
	c.JSON(http.StatusCreated, orderView(created))
}

func (h *handler) listOrders(c *gin.Context) {
	user, ok := h.currentUser(c)
	if !ok {
		return
	}
	list, err := h.Orders.ListByUser(c.Request.Context(), user.ID, maxListed)
	if err != nil {
		h.internal(c, "listar encomendas", err)
		return
	}
	views := make([]gin.H, len(list))
	for i, o := range list {
		views[i] = orderView(o)
	}
	c.JSON(http.StatusOK, gin.H{"items": views})
}

// getOrder: o dono vê as suas encomendas; o administrador vê todas. Para qualquer outro
// utilizador a encomenda "não existe" (não se revela a existência de encomendas alheias).
func (h *handler) getOrder(c *gin.Context) {
	user, ok := h.currentUser(c)
	if !ok {
		return
	}
	o, err := h.Orders.ByID(c.Request.Context(), c.Param("id"))
	if errors.Is(err, orders.ErrNotFound) || (err == nil && o.UserID != user.ID && user.Role != users.RoleAdmin) {
		c.JSON(http.StatusNotFound, gin.H{"error": "encomenda não encontrada"})
		return
	}
	if err != nil {
		h.internal(c, "ler encomenda", err)
		return
	}
	c.JSON(http.StatusOK, orderView(o))
}

// deliverOrder simula a confirmação de entrega pelo comprador. Só depois disto se pode avaliar.
func (h *handler) deliverOrder(c *gin.Context) {
	user, ok := h.currentUser(c)
	if !ok {
		return
	}
	o, err := h.Orders.MarkDelivered(c.Request.Context(), c.Param("id"), user.ID)
	switch {
	case errors.Is(err, orders.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "encomenda não encontrada"})
	case errors.Is(err, orders.ErrBadState):
		c.JSON(http.StatusConflict, gin.H{"error": "a encomenda já foi entregue"})
	case err != nil:
		h.internal(c, "marcar entrega", err)
	default:
		h.Logger.Info("encomenda entregue", "order", o.ID, "user", user.ID, "request_id", c.GetHeader("X-Request-Id"))
		c.JSON(http.StatusOK, orderView(o))
	}
}

// currentUser devolve o utilizador do X-User-Id (posto pelo gateway). Um token válido de um
// utilizador entretanto apagado dá 401.
func (h *handler) currentUser(c *gin.Context) (users.User, bool) {
	id := c.GetHeader("X-User-Id")
	if id == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
		return users.User{}, false
	}
	u, err := h.Users.ByID(c.Request.Context(), id)
	switch {
	case errors.Is(err, users.ErrNotFound):
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
		return users.User{}, false
	case err != nil:
		h.internal(c, "procurar utilizador", err)
		return users.User{}, false
	}
	return u, true
}

func orderView(o orders.Order) gin.H {
	lines := o.Lines
	if lines == nil {
		lines = []orders.Line{}
	}
	v := gin.H{
		"id": o.ID, "status": o.Status, "createdAt": o.CreatedAt,
		"totalCents": o.TotalCents, "total": float64(o.TotalCents) / 100, "lines": lines,
	}
	if o.DeliveredAt != nil {
		v["deliveredAt"] = *o.DeliveredAt
	}
	return v
}
