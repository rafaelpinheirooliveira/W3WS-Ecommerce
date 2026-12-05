// Package sparql contém as consultas predefinidas, a validação das consultas livres e a
// conversão dos resultados SPARQL JSON para JSON simples.
package sparql

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed queries/*.rq
var files embed.FS

type Query struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Text        string `json:"query,omitempty"`
}

// Predefined devolve as consultas predefinidas, ordenadas por id. Cada ficheiro .rq tem
// no cabeçalho "# title:" e "# question:".
func Predefined() []Query {
	entries, _ := files.ReadDir("queries")
	out := make([]Query, 0, len(entries))
	for _, e := range entries {
		raw, _ := files.ReadFile("queries/" + e.Name())
		q := Query{ID: strings.TrimSuffix(e.Name(), ".rq"), Text: string(raw)}
		for _, line := range strings.Split(string(raw), "\n") {
			switch {
			case strings.HasPrefix(line, "# title:"):
				q.Title = strings.TrimSpace(strings.TrimPrefix(line, "# title:"))
			case strings.HasPrefix(line, "# question:"):
				q.Description = strings.TrimSpace(strings.TrimPrefix(line, "# question:"))
			}
		}
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func Find(id string) (Query, bool) {
	for _, q := range Predefined() {
		if q.ID == id {
			return q, true
		}
	}
	return Query{}, false
}

// --- validação das consultas livres (só para administrador) ---

const MaxQueryLen = 8 << 10

var (
	startsOK = regexp.MustCompile(`(?is)^(\s*(#[^\n]*\n|PREFIX\s+[^\s]*\s*<[^>]*>|BASE\s*<[^>]*>))*\s*(SELECT|ASK)\b`)
	// SERVICE faria o Fuseki pedir URLs arbitrários (SSRF); os restantes alteram dados ou
	// mudam o conjunto de dados consultado.
	forbidden = regexp.MustCompile(`(?i)\b(SERVICE|LOAD|INSERT|DELETE|CLEAR|DROP|CREATE|COPY|MOVE|ADD|FROM|WITH|USING)\b`)
)

var ErrQuery = errors.New("consulta recusada")

func Validate(q string) error {
	q = strings.TrimSpace(q)
	switch {
	case q == "":
		return fmt.Errorf("%w: vazia", ErrQuery)
	case len(q) > MaxQueryLen:
		return fmt.Errorf("%w: demasiado longa", ErrQuery)
	case !startsOK.MatchString(q + "\n"):
		return fmt.Errorf("%w: só são aceites consultas SELECT ou ASK", ErrQuery)
	}
	if m := forbidden.FindString(q); m != "" {
		return fmt.Errorf("%w: a palavra-chave %s não é permitida", ErrQuery, strings.ToUpper(m))
	}
	return nil
}

// --- resultados ---

type Result struct {
	Vars    []string         `json:"vars"`
	Rows    []map[string]any `json:"rows"`
	Boolean *bool            `json:"boolean,omitempty"`
}

type rawResult struct {
	Head struct {
		Vars []string `json:"vars"`
	} `json:"head"`
	Results *struct {
		Bindings []map[string]struct {
			Type     string `json:"type"`
			Value    string `json:"value"`
			Datatype string `json:"datatype"`
		} `json:"bindings"`
	} `json:"results"`
	Boolean *bool `json:"boolean"`
}

const xsd = "http://www.w3.org/2001/XMLSchema#"

// Parse converte SPARQL JSON em linhas simples: inteiros e decimais viram números,
// booleanos viram true/false, o resto fica texto. Variáveis sem valor não aparecem.
func Parse(data []byte) (Result, error) {
	var raw rawResult
	if err := json.Unmarshal(data, &raw); err != nil {
		return Result{}, err
	}
	res := Result{Vars: raw.Head.Vars, Rows: []map[string]any{}, Boolean: raw.Boolean}
	if res.Vars == nil {
		res.Vars = []string{}
	}
	if raw.Results == nil {
		return res, nil
	}
	for _, b := range raw.Results.Bindings {
		row := map[string]any{}
		for k, v := range b {
			row[k] = convert(v.Type, v.Value, v.Datatype)
		}
		res.Rows = append(res.Rows, row)
	}
	return res, nil
}

func convert(typ, value, dt string) any {
	if typ != "literal" || !strings.HasPrefix(dt, xsd) {
		return value
	}
	switch strings.TrimPrefix(dt, xsd) {
	case "integer", "int", "long", "nonNegativeInteger", "positiveInteger":
		if n, err := strconv.ParseInt(value, 10, 64); err == nil {
			return n
		}
	case "decimal", "double", "float":
		if f, err := strconv.ParseFloat(value, 64); err == nil {
			return f
		}
	case "boolean":
		return value == "true"
	}
	return value
}
