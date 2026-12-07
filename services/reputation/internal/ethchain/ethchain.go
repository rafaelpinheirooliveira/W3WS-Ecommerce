// Package ethchain implementa chain.Client com a biblioteca go-ethereum: fala com um nó
// Ethereum por JSON-RPC, lê o contrato SupplierReputation e envia transações assinadas.
package ethchain

import (
	"context"
	"crypto/ecdsa"
	_ "embed"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"

	"marketplace/reputation/internal/chain"
)

// O ABI é gerado pelo Hardhat (npm run export-abi) e embutido no binário.
//
//go:embed SupplierReputation.abi.json
var abiJSON string

type Client struct {
	eth      *ethclient.Client
	contract *bind.BoundContract
	addr     common.Address
	chainID  *big.Int
	key      *ecdsa.PrivateKey // nil = só leitura
	from     common.Address
	warning  string
	mu       sync.Mutex // um envio de cada vez: cada transação precisa do nonce seguinte
}

var _ chain.Client = (*Client)(nil)

// Dial liga ao RPC e confirma que (1) é a rede certa e (2) há mesmo um contrato nesse endereço.
// Sem privateKey fica em modo só de leitura.
func Dial(ctx context.Context, rpcURL, contract, privateKey string, wantChainID int64) (*Client, error) {
	if !common.IsHexAddress(contract) {
		return nil, errors.New("endereço do contrato inválido")
	}
	eth, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return nil, fmt.Errorf("ligar ao RPC: %w", err)
	}
	fail := func(format string, a ...any) (*Client, error) {
		eth.Close()
		return nil, fmt.Errorf(format, a...)
	}

	chainID, err := eth.ChainID(ctx)
	if err != nil {
		return fail("ler a rede: %w", err)
	}
	if wantChainID != 0 && chainID.Int64() != wantChainID {
		return fail("o RPC é da rede %d, esperava a %d", chainID.Int64(), wantChainID)
	}
	addr := common.HexToAddress(contract)
	code, err := eth.CodeAt(ctx, addr, nil)
	if err != nil {
		return fail("ler o contrato: %w", err)
	}
	if len(code) == 0 {
		return fail("não há nenhum contrato em %s nesta rede", addr.Hex())
	}
	parsed, err := abi.JSON(strings.NewReader(abiJSON))
	if err != nil {
		return fail("ABI inválido: %w", err)
	}

	c := &Client{eth: eth, contract: bind.NewBoundContract(addr, parsed, eth, eth, eth), addr: addr, chainID: chainID}

	if strings.TrimSpace(privateKey) != "" {
		key, kerr := crypto.HexToECDSA(strings.TrimPrefix(strings.TrimSpace(privateKey), "0x"))
		if kerr != nil {
			// não incluímos o erro original: nunca se imprime nada que se pareça com a chave
			return fail("OPERATOR_PRIVATE_KEY inválida (esperava 64 caracteres hexadecimais)")
		}
		from := crypto.PubkeyToAddress(key.PublicKey)
		op, oerr := c.operator(ctx)
		switch {
		case oerr != nil:
			return fail("ler o operador do contrato: %w", oerr)
		case op != from:
			// A chave não é a do operador: as transações seriam todas recusadas. Fica só de leitura.
			c.warning = fmt.Sprintf("a chave configurada (%s) não é o operador do contrato (%s): modo só de leitura", from.Hex(), op.Hex())
		default:
			c.key, c.from = key, from
		}
	}
	return c, nil
}

// Warning devolve um aviso de configuração (vazio se estiver tudo bem).
func (c *Client) Warning() string { return c.warning }

func (c *Client) CanWrite() bool { return c.key != nil }

// SupplierID e a referência da encomenda são hashes keccak256: o contrato nunca vê texto nem ids de utilizadores.
func id(s string) [32]byte { return [32]byte(crypto.Keccak256Hash([]byte(s))) }

func orderRef(user, order string) [32]byte { return id("order\x1f" + user + "\x1f" + order) }

func (c *Client) SupplierID(supplier string) string {
	return crypto.Keccak256Hash([]byte(supplier)).Hex()
}

func (c *Client) call(ctx context.Context, method string, args ...any) ([]any, error) {
	var out []any
	if err := c.contract.Call(&bind.CallOpts{Context: ctx}, &out, method, args...); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) operator(ctx context.Context) (common.Address, error) {
	out, err := c.call(ctx, "operator")
	if err != nil || len(out) != 1 {
		return common.Address{}, fmt.Errorf("operator(): %w", err)
	}
	op, ok := out[0].(common.Address)
	if !ok {
		return common.Address{}, errors.New("operator(): tipo inesperado")
	}
	return op, nil
}

func (c *Client) Info(ctx context.Context) (chain.Info, error) {
	info := chain.Info{ChainID: c.chainID.Int64(), Contract: c.addr.Hex(), CanWrite: c.key != nil}
	op, err := c.operator(ctx)
	if err != nil {
		return chain.Info{}, err
	}
	info.Operator = op.Hex()
	if c.key != nil {
		info.Signer = c.from.Hex()
		if bal, err := c.eth.BalanceAt(ctx, c.from, nil); err == nil {
			info.Balance = bal.String()
		}
	}
	return info, nil
}

func (c *Client) uint(ctx context.Context, method, supplier string) (uint64, error) {
	out, err := c.call(ctx, method, id(supplier))
	if err != nil || len(out) != 1 {
		return 0, fmt.Errorf("%s: %w", method, err)
	}
	n, ok := out[0].(*big.Int)
	if !ok {
		return 0, fmt.Errorf("%s: tipo inesperado", method)
	}
	return n.Uint64(), nil
}

func (c *Client) Count(ctx context.Context, supplier string) (uint64, error) {
	return c.uint(ctx, "ratingCount", supplier)
}

func (c *Client) AverageX100(ctx context.Context, supplier string) (uint64, error) {
	return c.uint(ctx, "averageX100", supplier)
}

// ratingTuple espelha a struct Rating do contrato (os nomes têm de coincidir com o ABI).
type ratingTuple struct {
	Score     uint8
	Timestamp uint64
	OrderRef  [32]byte
}

func (c *Client) Rating(ctx context.Context, supplier string, index uint64) (chain.Rating, error) {
	out, err := c.call(ctx, "getRating", id(supplier), new(big.Int).SetUint64(index))
	if err != nil || len(out) != 1 {
		return chain.Rating{}, fmt.Errorf("getRating: %w", err)
	}
	t := *abi.ConvertType(out[0], new(ratingTuple)).(*ratingTuple)
	return chain.Rating{Index: index, Score: t.Score, Timestamp: int64(t.Timestamp),
		OrderRef: common.BytesToHash(t.OrderRef[:]).Hex()}, nil
}

func (c *Client) HasRated(ctx context.Context, supplier, user, order string) (bool, error) {
	out, err := c.call(ctx, "hasRated", id(supplier), orderRef(user, order))
	if err != nil || len(out) != 1 {
		return false, fmt.Errorf("hasRated: %w", err)
	}
	done, ok := out[0].(bool)
	if !ok {
		return false, errors.New("hasRated: tipo inesperado")
	}
	return done, nil
}

func (c *Client) Submit(ctx context.Context, supplier, user, order string, score uint8) (string, error) {
	if c.key == nil {
		return "", chain.ErrReadOnly
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	opts, err := bind.NewKeyedTransactorWithChainID(c.key, c.chainID)
	if err != nil {
		return "", err
	}
	opts.Context = ctx
	tx, err := c.contract.Transact(opts, "submitRating", id(supplier), orderRef(user, order), score)
	if err != nil {
		return "", err
	}
	return tx.Hash().Hex(), nil
}

func (c *Client) Tx(ctx context.Context, hash string) (chain.TxInfo, error) {
	h := common.HexToHash(hash)
	rcpt, err := c.eth.TransactionReceipt(ctx, h)
	if err == nil {
		status := "failed"
		if rcpt.Status == 1 {
			status = "success"
		}
		return chain.TxInfo{Hash: hash, Status: status, BlockNumber: rcpt.BlockNumber.Uint64()}, nil
	}
	if !errors.Is(err, ethereum.NotFound) {
		return chain.TxInfo{}, err
	}
	// Sem recibo: ou ainda está pendente, ou o nó nunca ouviu falar dela.
	_, _, terr := c.eth.TransactionByHash(ctx, h)
	switch {
	case terr == nil:
		return chain.TxInfo{Hash: hash, Status: "pending"}, nil
	case errors.Is(terr, ethereum.NotFound):
		return chain.TxInfo{}, chain.ErrNotFound
	default:
		return chain.TxInfo{}, terr
	}
}
