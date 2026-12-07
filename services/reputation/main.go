package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"marketplace/reputation/internal/api"
	"marketplace/reputation/internal/chain"
	"marketplace/reputation/internal/ethchain"
	"marketplace/reputation/internal/shop"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	holder := &chain.Holder{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	contract := os.Getenv("CONTRACT_ADDRESS")
	if contract == "" {
		log.Warn("CONTRACT_ADDRESS em falta: o componente Web 3.0 fica inativo (ver web3/README.md)")
	} else {
		chainID, _ := strconv.ParseInt(env("CHAIN_ID", "11155111"), 10, 64) // 11155111 = Sepolia
		go connect(ctx, log, holder, env("RPC_URL", "https://ethereum-sepolia-rpc.publicnode.com"),
			contract, os.Getenv("OPERATOR_PRIVATE_KEY"), chainID)
	}

	var suppliers []string
	for _, s := range strings.Split(env("SUPPLIERS", "A,B"), ",") {
		if s = strings.ToUpper(strings.TrimSpace(s)); s != "" {
			suppliers = append(suppliers, s)
		}
	}

	var orders shop.Verifier
	if url := os.Getenv("SHOP_URL"); url != "" {
		orders = shop.NewClient(url)
	} else {
		log.Warn("SHOP_URL em falta: as encomendas NÃO são verificadas antes de avaliar (só aceitável em desenvolvimento)")
	}

	gin.SetMode(gin.ReleaseMode)
	srv := &http.Server{
		Addr: ":" + env("REPUTATION_PORT", "8084"),
		Handler: api.New(api.Deps{Orders: orders, Chain: holder, Suppliers: suppliers, Logger: log,
			Explorer: strings.TrimRight(env("EXPLORER_URL", "https://sepolia.etherscan.io"), "/")}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      40 * time.Second, // o envio de uma transação pode demorar
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		log.Info("reputation a escutar", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("erro no servidor", "error", err.Error())
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	cancel()
	shutdown, c2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer c2()
	_ = srv.Shutdown(shutdown)
	log.Info("reputation terminado")
}

// connect tenta ligar à blockchain até conseguir: o RPC pode estar lento ou o arranque
// pode acontecer sem internet; o serviço fica no ar e responde 503 até haver ligação.
func connect(ctx context.Context, log *slog.Logger, h *chain.Holder, rpc, contract, key string, chainID int64) {
	for {
		dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		c, err := ethchain.Dial(dctx, rpc, contract, key, chainID)
		cancel()
		if err == nil {
			h.Set(c)
			log.Info("ligado à blockchain", "contract", contract, "chain_id", chainID, "can_write", c.CanWrite())
			if w := c.Warning(); w != "" {
				log.Warn(w)
			}
			return
		}
		log.Warn("sem ligação à blockchain, a tentar de novo", "error", err.Error())
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
