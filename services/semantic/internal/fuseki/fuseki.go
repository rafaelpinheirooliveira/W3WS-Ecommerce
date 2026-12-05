// Package fuseki é o cliente HTTP do Apache Jena Fuseki (Graph Store Protocol e SPARQL).
package fuseki

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	base string // por exemplo http://fuseki:3030/ds
	http *http.Client
}

const maxResponse = 8 << 20

func NewClient(base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 30 * time.Second}}
}

// PutDefault SUBSTITUI o grafo por omissão (PUT, numa só transação). Por isso carregar duas
// vezes dá o mesmo resultado: é o que torna o ETL idempotente.
func (c *Client) PutDefault(ctx context.Context, ntriples []byte) error {
	return c.put(ctx, c.base+"/data?default", "application/n-triples", ntriples)
}

// PutGraph substitui um grafo com nome (usado para a ontologia).
func (c *Client) PutGraph(ctx context.Context, graph string, body []byte, contentType string) error {
	return c.put(ctx, c.base+"/data?graph="+url.QueryEscape(graph), contentType, body)
}

func (c *Client) put(ctx context.Context, u, contentType string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return statusError("PUT", resp)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponse))
	return nil
}

// Query executa uma consulta SELECT/ASK e devolve o JSON de resultados (SPARQL 1.1).
func (c *Client) Query(ctx context.Context, q string) ([]byte, error) {
	form := url.Values{"query": {q}, "timeout": {"10000"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/sparql", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/sparql-results+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError("query", resp)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxResponse))
}

func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Query(ctx, "ASK {}")
	return err
}

func statusError(what string, resp *http.Response) error {
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	return fmt.Errorf("fuseki %s: estado %d: %s", what, resp.StatusCode, strings.TrimSpace(string(msg)))
}
