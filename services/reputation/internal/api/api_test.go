package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"marketplace/reputation/internal/chain"
	"marketplace/reputation/internal/shop"
)

// fake guarda as avaliações em memória, como o contrato: só se acrescenta.
type fake struct {
	canWrite bool
	err      error
	rated    map[string]bool
	ratings  map[string][]chain.Rating
	sent     int
}

func newFake() *fake {
	return &fake{canWrite: true, rated: map[string]bool{}, ratings: map[string][]chain.Rating{}}
}

func (f *fake) Info(context.Context) (chain.Info, error) {
	return chain.Info{ChainID: 11155111, Contract: "0xC0ffee", Operator: "0xOp", CanWrite: f.canWrite}, f.err
}
func (f *fake) SupplierID(s string) string { return "0xid-" + s }
func (f *fake) Count(_ context.Context, s string) (uint64, error) {
	return uint64(len(f.ratings[s])), f.err
}
func (f *fake) AverageX100(_ context.Context, s string) (uint64, error) {
	if len(f.ratings[s]) == 0 {
		return 0, f.err
	}
	sum := 0
	for _, r := range f.ratings[s] {
		sum += int(r.Score)
	}
	return uint64(sum * 100 / len(f.ratings[s])), f.err
}
func (f *fake) Rating(_ context.Context, s string, i uint64) (chain.Rating, error) {
	return f.ratings[s][i], f.err
}
func (f *fake) HasRated(_ context.Context, s, u, o string) (bool, error) {
	return f.rated[s+u+o], f.err
}
func (f *fake) Submit(_ context.Context, s, u, o string, score uint8) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.sent++
	f.rated[s+u+o] = true
	f.ratings[s] = append(f.ratings[s], chain.Rating{Score: score, Timestamp: 1700000000, OrderRef: "0xref"})
	return "0x" + strings.Repeat("ab", 32), nil
}
func (f *fake) Tx(_ context.Context, h string) (chain.TxInfo, error) {
	if strings.HasSuffix(h, "00") {
		return chain.TxInfo{}, chain.ErrNotFound
	}
	return chain.TxInfo{Hash: h, Status: "success", BlockNumber: 7}, f.err
}
func (f *fake) CanWrite() bool { return f.canWrite }

func newAPI(f *fake) http.Handler {
	return New(Deps{Chain: f, Suppliers: []string{"A", "B"}, Explorer: "https://sepolia.etherscan.io",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
}

func call(h http.Handler, method, path, user, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		req.Header.Set("X-User-Id", user)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestSubmitThenReadBack(t *testing.T) {
	f := newFake()
	h := newAPI(f)

	w := call(h, "POST", "/api/v1/reputation/ratings", "u1", `{"supplier":"a","orderId":"enc-1","score":4}`)
	if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"status":"pending"`) ||
		!strings.Contains(w.Body.String(), "https://sepolia.etherscan.io/tx/0x") {
		t.Fatalf("submeter: %d %s", w.Code, w.Body)
	}
	if w := call(h, "POST", "/api/v1/reputation/ratings", "u2", `{"supplier":"A","orderId":"enc-2","score":5}`); w.Code != 202 {
		t.Fatal(w.Body)
	}

	w = call(h, "GET", "/api/v1/reputation/suppliers/A", "u1", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ratingCount":2`) || !strings.Contains(w.Body.String(), `"average":4.5`) {
		t.Errorf("resumo: %d %s", w.Code, w.Body)
	}
	w = call(h, "GET", "/api/v1/reputation/suppliers/A/ratings?limit=1&offset=1", "u1", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"total":2`) || !strings.Contains(w.Body.String(), `"index":1`) ||
		!strings.Contains(w.Body.String(), `"score":5`) {
		t.Errorf("lista: %d %s", w.Code, w.Body)
	}
}

func TestSubmitValidation(t *testing.T) {
	f := newFake()
	h := newAPI(f)
	bad := map[string]string{
		"nota 0":          `{"supplier":"A","orderId":"x","score":0}`,
		"nota 6":          `{"supplier":"A","orderId":"x","score":6}`,
		"fornecedor":      `{"supplier":"Z","orderId":"x","score":3}`,
		"sem encomenda":   `{"supplier":"A","orderId":" ","score":3}`,
		"encomenda longa": `{"supplier":"A","orderId":"` + strings.Repeat("x", 65) + `","score":3}`,
		"campo a mais":    `{"supplier":"A","orderId":"x","score":3,"operator":"0x1"}`,
		"não é JSON":      `olá`,
		"nota como texto": `{"supplier":"A","orderId":"x","score":"5"}`,
	}
	for name, body := range bad {
		if w := call(h, "POST", "/api/v1/reputation/ratings", "u1", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: esperado 400, obtido %d", name, w.Code)
		}
	}
	if f.sent != 0 {
		t.Error("um pedido inválido nunca pode gerar uma transação")
	}
	if w := call(h, "POST", "/api/v1/reputation/ratings", "", `{"supplier":"A","orderId":"x","score":3}`); w.Code != http.StatusUnauthorized {
		t.Errorf("sem X-User-Id: esperado 401, obtido %d", w.Code)
	}
}

func TestDuplicateIsRejectedBeforeSending(t *testing.T) {
	f := newFake()
	h := newAPI(f)
	body := `{"supplier":"B","orderId":"enc-1","score":3}`
	call(h, "POST", "/api/v1/reputation/ratings", "u1", body)
	w := call(h, "POST", "/api/v1/reputation/ratings", "u1", body)
	if w.Code != http.StatusConflict || f.sent != 1 {
		t.Errorf("duplicado: esperado 409 sem novo envio, obtido %d (envios: %d)", w.Code, f.sent)
	}
	// outro utilizador com o mesmo id de encomenda é outra avaliação (a referência inclui o utilizador)
	if w := call(h, "POST", "/api/v1/reputation/ratings", "u2", body); w.Code != 202 {
		t.Errorf("outro utilizador: %d", w.Code)
	}
}

func TestReadOnlyModeRefusesWrites(t *testing.T) {
	f := newFake()
	f.canWrite = false
	h := newAPI(f)
	if w := call(h, "POST", "/api/v1/reputation/ratings", "u1", `{"supplier":"A","orderId":"x","score":3}`); w.Code != http.StatusServiceUnavailable {
		t.Errorf("só leitura: esperado 503, obtido %d", w.Code)
	}
	if w := call(h, "GET", "/api/v1/reputation/suppliers/A", "u1", ""); w.Code != 200 {
		t.Errorf("a leitura deve continuar a funcionar: %d", w.Code)
	}
}

func TestUnavailableChainAndLeakFree(t *testing.T) {
	f := newFake()
	f.err = errors.New("dial https://rpc.example/KEY123 refused")
	h := newAPI(f)
	w := call(h, "GET", "/api/v1/reputation/suppliers/A", "u1", "")
	if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "KEY123") {
		t.Errorf("erro do RPC: %d %s", w.Code, w.Body)
	}

	var holder chain.Holder // ainda sem ligação
	h = New(Deps{Chain: &holder, Suppliers: []string{"A"}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if w := call(h, "GET", "/api/v1/reputation/status", "u1", ""); w.Code != http.StatusServiceUnavailable {
		t.Errorf("sem ligação: esperado 503, obtido %d", w.Code)
	}
	if w := call(h, "GET", "/health", "", ""); w.Code != 200 {
		t.Errorf("o health não depende da blockchain: %d", w.Code)
	}
	holder.Set(newFake())
	if w := call(h, "GET", "/api/v1/reputation/status", "u1", ""); w.Code != 200 {
		t.Errorf("depois de ligar: %d %s", w.Code, w.Body)
	}
}

func TestSuppliersTransactionsAndLimits(t *testing.T) {
	h := newAPI(newFake())
	if w := call(h, "GET", "/api/v1/reputation/suppliers/Z", "u1", ""); w.Code != 404 {
		t.Errorf("fornecedor desconhecido: %d", w.Code)
	}
	if w := call(h, "GET", "/api/v1/reputation/suppliers/A/ratings?limit=51", "u1", ""); w.Code != 400 {
		t.Errorf("limit alto: %d", w.Code)
	}
	if w := call(h, "GET", "/api/v1/reputation/transactions/xyz", "u1", ""); w.Code != 400 {
		t.Errorf("hash inválido: %d", w.Code)
	}
	ok := "/api/v1/reputation/transactions/0x" + strings.Repeat("ab", 32)
	if w := call(h, "GET", ok, "u1", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"success"`) {
		t.Errorf("transação: %d %s", w.Code, w.Body)
	}
	unknown := "/api/v1/reputation/transactions/0x" + strings.Repeat("a", 62) + "00"
	if w := call(h, "GET", unknown, "u1", ""); w.Code != 404 {
		t.Errorf("transação desconhecida: %d", w.Code)
	}
}

type fakeVerifier struct{ err error }

func (f fakeVerifier) Verify(context.Context, string, string, string) error { return f.err }

func TestOrderIsVerifiedBeforeRating(t *testing.T) {
	body := `{"supplier":"A","orderId":"enc-1","score":4}`
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"encomenda válida", nil, 202},
		{"não existe ou é de outro", shop.ErrOrderNotFound, 404},
		{"ainda não entregue", shop.ErrNotDelivered, 409},
		{"fornecedor não incluído", shop.ErrSupplierNotInOrder, 422},
		{"shop em baixo", errors.New("dial tcp 10.0.0.3: SEGREDO"), 502},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			h := New(Deps{Orders: fakeVerifier{err: c.err}, Chain: f, Suppliers: []string{"A", "B"},
				Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
			w := call(h, "POST", "/api/v1/reputation/ratings", "u1", body)
			if w.Code != c.want {
				t.Fatalf("esperado %d, obtido %d: %s", c.want, w.Code, w.Body)
			}
			if strings.Contains(w.Body.String(), "SEGREDO") {
				t.Error("vazou detalhes internos")
			}
			if c.want != 202 && f.sent != 0 {
				t.Error("sem encomenda válida nunca se envia nenhuma transação")
			}
		})
	}
}
