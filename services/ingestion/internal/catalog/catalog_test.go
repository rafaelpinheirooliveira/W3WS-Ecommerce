package catalog

import (
	"strings"
	"testing"
)

func TestParseQuantity(t *testing.T) {
	cases := []struct {
		in   string
		val  float64
		unit string
		ok   bool
	}{
		{"1 L", 1000, "ML", true},
		{"1,5 L", 1500, "ML", true},
		{"25 cl", 250, "ML", true},
		{"500g", 500, "G", true},
		{"2 kg", 2000, "G", true},
		{"1 unidade", 0, "", false},
		{"0 g", 0, "", false},
		{"", 0, "", false},
	}
	for _, c := range cases {
		v, u, err := ParseQuantity(c.in)
		if (err == nil) != c.ok {
			t.Errorf("%q: erro inesperado: %v", c.in, err)
			continue
		}
		if c.ok && (v != c.val || u != c.unit) {
			t.Errorf("%q: obtido (%v, %s), esperado (%v, %s)", c.in, v, u, c.val, c.unit)
		}
	}
}

// O byte \xed é "í" em ISO-8859-1, como no ficheiro real do fornecedor A.
const csvA = "ref_interna;ean;designacao;marca;categoria;quantidade;preco_unit;iva_pct;stock\n" +
	"A-00001;5601234567890;Leite UHT Mimosa 1 L;Mimosa;Mercearia > Latic\xednios > Leite;1 L;1,06;6;240\n" +
	"A-00002;5601234567891;Iogurte;Marca;Frescos;1 unidade;0,50;6;10\n" + // quantidade inválida
	"A-00003;5601234567892;Leite;Marca;Mercearia;500 ml;0,89;6;0\n"

func TestParseSupplierA(t *testing.T) {
	offers, bad, err := ParseSupplierA(strings.NewReader(csvA))
	if err != nil {
		t.Fatal(err)
	}
	if len(offers) != 2 || len(bad) != 1 {
		t.Fatalf("esperadas 2 ofertas e 1 rejeitada, obtidas %d e %d", len(offers), len(bad))
	}
	if bad[0].Line != 3 {
		t.Errorf("a linha rejeitada devia ser a 3, foi %d", bad[0].Line)
	}
	o := offers[0]
	if o.Category != "Mercearia > Laticínios > Leite" {
		t.Errorf("descodificação ISO-8859-1 falhou: %q", o.Category)
	}
	if o.QuantityValue != 1000 || o.QuantityUnit != "ML" {
		t.Errorf("quantidade não normalizada: %v %s", o.QuantityValue, o.QuantityUnit)
	}
	// 1,06 com IVA de 6% -> 1,00 sem IVA
	if o.PriceExclVat != 1.0 {
		t.Errorf("preço sem IVA esperado 1.0, obtido %v", o.PriceExclVat)
	}
	if !o.Available || offers[1].Available {
		t.Errorf("disponibilidade deve seguir o stock (240 -> sim, 0 -> não)")
	}
}

func TestParseSupplierAMissingColumn(t *testing.T) {
	_, _, err := ParseSupplierA(strings.NewReader("ref_interna;ean\nA-1;123\n"))
	if err == nil {
		t.Fatal("devia falhar quando faltam colunas obrigatórias")
	}
}

const xmlB = `<?xml version="1.0" encoding="UTF-8"?>
<catalogue supplier="B" currency="EUR">
  <item id="B-7001" available="true">
    <gtin>5601234567890</gtin><title lang="und">UHT Milk</title><brand>Mimosa</brand>
    <category code="DAI-02"/><size value="1000" unit="ML"/>
    <price vat_included="false">0.84</price>
  </item>
  <item id="B-7002" available="false">
    <title lang="und">Sem GTIN</title><brand>X</brand>
    <category code="DAI-02"/><size value="500" unit="G"/>
    <price vat_included="false">1.20</price>
  </item>
  <item id="B-7003" available="true">
    <gtin>5601234567899</gtin><title lang="und">Com IVA</title><brand>Y</brand>
    <category code="DAI-02"/><size value="1000" unit="ML"/>
    <price vat_included="true">1.00</price>
  </item>
</catalogue>`

func TestParseSupplierB(t *testing.T) {
	offers, bad, err := ParseSupplierB(strings.NewReader(xmlB))
	if err != nil {
		t.Fatal(err)
	}
	if len(offers) != 2 || len(bad) != 1 {
		t.Fatalf("esperadas 2 ofertas e 1 rejeitada, obtidas %d e %d", len(offers), len(bad))
	}
	if offers[0].EAN != "5601234567890" || offers[0].PriceExclVat != 0.84 {
		t.Errorf("primeiro item mal lido: %+v", offers[0])
	}
	if offers[1].EAN != "" || offers[1].Available {
		t.Errorf("item sem GTIN e indisponível mal lido: %+v", offers[1])
	}
	if bad[0].Line != 3 {
		t.Errorf("o item com IVA incluído devia ser rejeitado (posição 3), foi %d", bad[0].Line)
	}
}

func TestParseSupplierBInvalidXML(t *testing.T) {
	if _, _, err := ParseSupplierB(strings.NewReader("<catalogue><item>")); err == nil {
		t.Fatal("XML truncado devia dar erro")
	}
}
