package catalog

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var qtyRe = regexp.MustCompile(`(?i)^\s*(\d+(?:[.,]\d+)?)\s*(kg|g|l|cl|ml)\s*$`)

// fator para a unidade base e nome dessa unidade
var qtyUnits = map[string]struct {
	factor float64
	base   string
}{
	"kg": {1000, "G"}, "g": {1, "G"},
	"l": {1000, "ML"}, "cl": {10, "ML"}, "ml": {1, "ML"},
}

// ParseQuantity converte texto como "1,5 L" ou "25 cl" para (1500, "ML") e (250, "ML").
func ParseQuantity(s string) (float64, string, error) {
	m := qtyRe.FindStringSubmatch(s)
	if m == nil {
		return 0, "", fmt.Errorf("quantidade não reconhecida: %q", s)
	}
	v, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	if err != nil {
		return 0, "", err
	}
	if v <= 0 {
		return 0, "", fmt.Errorf("quantidade tem de ser positiva: %q", s)
	}
	u := qtyUnits[strings.ToLower(m[2])]
	return round(v*u.factor, 4), u.base, nil
}

func round(x float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(x*p) / p
}
