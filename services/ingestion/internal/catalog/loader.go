package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

// LoadDir lê fornecedor_a.csv e fornecedor_b.xml de dir e grava as ofertas no repositório.
// Falha se nenhum dos ficheiros puder ser lido (arrancar vazio esconderia um erro de configuração).
// Como a gravação é um upsert, correr de novo com os mesmos ficheiros não duplica nada.
// Limitação: ofertas que deixem de existir nos ficheiros não são apagadas.
func LoadDir(ctx context.Context, dir string, repo Repository, log *slog.Logger) error {
	sources := []struct {
		file  string
		parse func(f *os.File) ([]Offer, []RowError, error)
	}{
		{"fornecedor_a.csv", func(f *os.File) ([]Offer, []RowError, error) { return ParseSupplierA(f) }},
		{"fornecedor_b.xml", func(f *os.File) ([]Offer, []RowError, error) { return ParseSupplierB(f) }},
	}
	seen := map[string]bool{}
	var all []Offer
	loaded := 0
	for _, src := range sources {
		path := filepath.Join(dir, src.file)
		f, err := os.Open(path)
		if err != nil {
			log.Warn("ficheiro não carregado", "file", path, "error", err)
			continue
		}
		offers, bad, err := src.parse(f)
		f.Close()
		if err != nil {
			log.Error("ficheiro ilegível", "file", path, "error", err)
			continue
		}
		for _, b := range bad {
			log.Warn("linha rejeitada", "file", src.file, "line", b.Line, "reason", b.Msg)
		}
		dups := 0
		for _, o := range offers {
			if seen[o.Ref] {
				dups++
				log.Warn("referência duplicada ignorada", "file", src.file, "ref", o.Ref)
				continue
			}
			seen[o.Ref] = true
			all = append(all, o)
		}
		log.Info("catálogo lido", "file", src.file, "offers", len(offers)-dups, "rejected", len(bad), "duplicates", dups)
		loaded++
	}
	if loaded == 0 {
		return fmt.Errorf("nenhum catálogo carregado a partir de %s", dir)
	}
	if err := repo.Upsert(ctx, all); err != nil {
		return fmt.Errorf("guardar ofertas: %w", err)
	}
	log.Info("ofertas guardadas", "total", len(all))
	return nil
}
