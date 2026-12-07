package shop

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVerify(t *testing.T) {
	var gotUser, gotPath string
	status, body := 200, `{"status":"delivered","lines":[{"supplier":"A"},{"supplier":"B"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPath = r.Header.Get("X-User-Id"), r.URL.Path
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	ctx := context.Background()

	if err := c.Verify(ctx, "u1", "enc 1", "b"); err != nil {
		t.Fatalf("encomenda válida: %v", err)
	}
	if gotUser != "u1" || gotPath != "/api/v1/orders/enc 1" {
		t.Errorf("pedido inesperado: user=%q path=%q", gotUser, gotPath)
	}
	if err := c.Verify(ctx, "u1", "x", "C"); !errors.Is(err, ErrSupplierNotInOrder) {
		t.Errorf("fornecedor ausente: %v", err)
	}
	body = `{"status":"placed","lines":[{"supplier":"A"}]}`
	if err := c.Verify(ctx, "u1", "x", "A"); !errors.Is(err, ErrNotDelivered) {
		t.Errorf("não entregue: %v", err)
	}
	status = 404
	if err := c.Verify(ctx, "u1", "x", "A"); !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("404: %v", err)
	}
	status = 500
	if err := c.Verify(ctx, "u1", "x", "A"); err == nil || errors.Is(err, ErrOrderNotFound) {
		t.Errorf("500 devia ser um erro genérico: %v", err)
	}
	srv.Close()
	if err := c.Verify(ctx, "u1", "x", "A"); err == nil {
		t.Error("sem shop devia falhar")
	}
}
