# Consultas SPARQL (R8)

As consultas estão em `services/semantic/internal/sparql/queries/` e correm por `GET /api/v1/semantic/queries/{id}` (qualquer utilizador autenticado). O administrador pode ainda enviar consultas livres (SELECT/ASK) para `POST /api/v1/semantic/sparql`, a demonstração em tempo real da defesa.

Dois tipos de resultados esperados:

- **Dados de teste** (`services/semantic/testdata/offers.json`, 16 ofertas): resultados calculados com outro motor SPARQL (rdflib), usados pelo teste de integração `TestPredefinedQueriesAgainstFuseki`.
- **Dados reais** (128 ofertas): valores que se podem verificar sem correr nenhuma query, a partir do `gabarito.csv`. Assumem reconciliação perfeita (confirmada: 50/50 pares, 0 falsas junções; `dados/avaliar_reconciliacao.py`).

## Valores esperados com os dados reais

| Consulta | Esperado |
|---|---|
| q3 | Fornecedor A: 64 ofertas, 64 disponíveis. Fornecedor B: 64 ofertas, 61 disponíveis. |
| q1 | 50 produtos (os pares do gabarito) |
| q9 | 14 produtos exclusivos de cada fornecedor (64 − 50) |
| q6 | 78 produtos (128 − 50) em Leite, em Laticínios e em Mercearia |
| q4 | 4 linhas: as ofertas do B sem GTIN reconciliadas por semelhança |
| q10 | 128 linhas (uma por oferta); alimenta o catálogo da interface |

## q1-produtos-multi-fornecedor: Produtos vendidos por mais de um fornecedor

**Pergunta:** Que produtos têm oferta em vários fornecedores e qual a diferença de preço (sem IVA) entre a mais barata e a mais cara?

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?produto ?gtin (COUNT(DISTINCT ?f) AS ?fornecedores)
       (MIN(?preco) AS ?precoMinimo) (MAX(?preco) AS ?precoMaximo)
       (MAX(?preco) - MIN(?preco) AS ?diferenca)
WHERE {
  ?p a :Product ; :productName ?produto .
  OPTIONAL { ?p :gtin ?gtin }
  ?o :forProduct ?p ; :offeredBy ?f ; :priceExclVat ?preco .
}
GROUP BY ?p ?produto ?gtin
HAVING (COUNT(DISTINCT ?f) > 1)
ORDER BY DESC(?diferenca) ?produto
```

**Resultado esperado nos dados de teste** (5 linhas):

| produto | gtin | fornecedores | precoMinimo | precoMaximo | diferenca |
|---|---|---|---|---|---|
| Leite Fresco Meio Gordo sem Lactose Pingo Doce 1 l | 5607047002254 | 2 | 2.0472 | 2.1 | 0.0528 |
| Leite Magro sem Lactose Pingo Doce 1 l | 5607047005835 | 2 | 0.95 | 0.9906 | 0.0406 |
| Leite UHT Meio Gordo Mimosa 1 l | 5601883000047 | 2 | 0.62 | 0.65 | 0.03 |
| Leite UHT Meio Gordo PorSi 1 l | 5604260285310 | 2 | 0.55 | 0.58 | 0.03 |
| Leite de Pastagem Biológico Meio-Gordo Terra Nostra 1 L | 5601244500162 | 2 | 0.65 | 0.6604 | 0.0104 |

## q2-mais-barata-disponivel: Oferta disponível mais barata de cada produto

**Pergunta:** Para cada produto, que fornecedor tem a oferta disponível mais barata e a que preço (sem IVA)?

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?produto ?fornecedor ?preco
WHERE {
  {
    SELECT ?p (MIN(?pr) AS ?preco)
    WHERE { ?o :forProduct ?p ; :priceExclVat ?pr ; :declaredAvailable true . }
    GROUP BY ?p
  }
  ?o2 :forProduct ?p ; :priceExclVat ?preco ; :declaredAvailable true ; :offeredBy ?f .
  ?p :productName ?produto .
  ?f :supplierName ?fornecedor .
}
ORDER BY ?produto ?fornecedor
```

**Resultado esperado nos dados de teste** (11 linhas):

| produto | fornecedor | preco |
|---|---|---|
| Iogurte Natural Mimosa 125 g | Fornecedor A | 0.3 |
| Leite Escolar Cheio | Fornecedor B | 0.7 |
| Leite Fresco Meio Gordo sem Lactose Pingo Doce 1 l | Fornecedor A | 2.0472 |
| Leite Magro sem Lactose Pingo Doce 1 l | Fornecedor B | 0.95 |
| Leite UHT Meio Gordo | Fornecedor B | 0.6 |
| Leite UHT Meio Gordo Mimosa 1 l | Fornecedor A | 0.62 |
| Leite UHT Meio Gordo Mimosa 1 l | Fornecedor A | 0.63 |
| Leite UHT Meio Gordo Mimosa 1 l | Fornecedor A | 0.64 |
| Leite UHT Meio Gordo PorSi 1 l | Fornecedor B | 0.55 |
| Leite de Pastagem Biológico Meio-Gordo Terra Nostra 1 L | Fornecedor B | 0.65 |
| Leite sem Lactose "Especial" | Fornecedor B | 1.2 |

## q3-resumo-fornecedores: Resumo do catálogo de cada fornecedor

**Pergunta:** Quantas ofertas, quantas disponíveis, quantos produtos distintos e qual o preço médio (sem IVA) de cada fornecedor?

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?fornecedor (COUNT(?o) AS ?ofertas)
       (SUM(IF(?disponivel, 1, 0)) AS ?disponiveis)
       (COUNT(DISTINCT ?p) AS ?produtos)
       (AVG(?preco) AS ?precoMedio)
WHERE {
  ?o a :Offer ; :offeredBy ?f ; :forProduct ?p ; :priceExclVat ?preco ; :declaredAvailable ?disponivel .
  ?f :supplierName ?fornecedor .
}
GROUP BY ?fornecedor
ORDER BY ?fornecedor
```

**Resultado esperado nos dados de teste** (2 linhas):

| fornecedor | ofertas | disponiveis | produtos | precoMedio |
|---|---|---|---|---|
| Fornecedor A | 8 | 7 | 8 | 0.8085 |
| Fornecedor B | 8 | 8 | 8 | 0.925 |

## q4-reconciliacao-sem-gtin: Ofertas sem GTIN reconciliadas por semelhança

**Pergunta:** Que ofertas não têm GTIN mas foram ligadas a um produto de outro fornecedor, e com que confiança?

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?fornecedor ?ref ?titulo ?produto ?gtinDoProduto ?confianca
WHERE {
  ?o :matchMethod "fuzzy" ; :supplierRef ?ref ; rdfs:label ?titulo ;
     :matchConfidence ?confianca ; :offeredBy/:supplierName ?fornecedor ; :forProduct ?p .
  ?p :productName ?produto .
  OPTIONAL { ?p :gtin ?gtinDoProduto }
}
ORDER BY DESC(?confianca) ?ref
```

**Resultado esperado nos dados de teste** (1 linhas):

| fornecedor | ref | titulo | produto | gtinDoProduto | confianca |
|---|---|---|---|---|---|
| Fornecedor B | B-7003 | Leite Magro sem Lactose | Leite Magro sem Lactose Pingo Doce 1 l | 5607047005835 | 1.0 |

## q5-preco-por-unidade-base: Preço por quilo ou por litro

**Pergunta:** Quais são as 10 ofertas com o preço (sem IVA) mais baixo por quilo ou por litro, comparando embalagens de tamanhos diferentes?

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?produto ?fornecedor ?unidade (ROUND(?preco * 1000 / (?valor * ?fator) * 10000) / 10000 AS ?precoPorUnidade)
WHERE {
  ?o :forProduct ?p ; :offeredBy ?f ; :priceExclVat ?preco .
  ?p :productName ?produto ; :hasQuantity ?q .
  ?q :numericValue ?valor ; :hasUnit ?u .
  ?u :conversionFactorToBase ?fator .
  ?f :supplierName ?fornecedor .
  BIND(IF(EXISTS { ?u a :MassUnit }, "kg", "l") AS ?unidade)
}
ORDER BY ?precoPorUnidade ?produto ?fornecedor
LIMIT 10
```

**Resultado esperado nos dados de teste** (10 linhas):

| produto | fornecedor | unidade | precoPorUnidade |
|---|---|---|---|
| Leite UHT Meio Gordo PorSi 1 l | Fornecedor B | l | 0.55 |
| Leite UHT Meio Gordo PorSi 1 l | Fornecedor A | l | 0.58 |
| Leite UHT Meio Gordo | Fornecedor B | l | 0.6 |
| Leite UHT Meio Gordo Mimosa 1 l | Fornecedor A | l | 0.62 |
| Leite UHT Meio Gordo Mimosa 1 l | Fornecedor A | l | 0.63 |
| Leite UHT Meio Gordo Mimosa 1 l | Fornecedor A | l | 0.64 |
| Leite UHT Meio Gordo Mimosa 1 l | Fornecedor B | l | 0.65 |
| Leite de Pastagem Biológico Meio-Gordo Terra Nostra 1 L | Fornecedor B | l | 0.65 |
| Leite de Pastagem Biológico Meio-Gordo Terra Nostra 1 L | Fornecedor A | l | 0.6604 |
| Leite Escolar Cheio | Fornecedor B | l | 0.7 |

## q6-produtos-por-categoria: Produtos por categoria (com hierarquia)

**Pergunta:** Quantos produtos há em cada categoria, contando também os das subcategorias (Leite conta para Laticínios e para Mercearia)?

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?categoria (COUNT(DISTINCT ?p) AS ?produtos)
WHERE {
  ?p a :Product ; :inCategory/:subCategoryOf* ?c .
  ?c :categoryName ?categoria .
}
GROUP BY ?categoria
ORDER BY DESC(?produtos) ?categoria
```

**Resultado esperado nos dados de teste** (5 linhas):

| categoria | produtos |
|---|---|
| Laticínios | 10 |
| Mercearia | 10 |
| Leite | 9 |
| DAI-99 | 1 |
| Iogurte | 1 |

## q7-marcas: Marcas com mais produtos

**Pergunta:** Que marcas têm mais produtos, em quantos fornecedores se vendem e quantas ofertas existem?

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?marca (COUNT(DISTINCT ?p) AS ?produtos) (COUNT(DISTINCT ?f) AS ?fornecedores) (COUNT(?o) AS ?ofertas)
WHERE {
  ?p :brand ?marca .
  ?o :forProduct ?p ; :offeredBy ?f .
}
GROUP BY ?marca
ORDER BY DESC(?produtos) ?marca
LIMIT 20
```

**Resultado esperado nos dados de teste** (6 linhas):

| marca | produtos | fornecedores | ofertas |
|---|---|---|---|
| Mimosa | 5 | 2 | 6 |
| Pingo Doce | 2 | 2 | 4 |
| Marca X | 1 | 1 | 1 |
| PorSi | 1 | 2 | 2 |
| Terra Nostra | 1 | 2 | 2 |
| Vigor | 1 | 1 | 1 |

## q8-fornecedor-mais-barato: Que fornecedor é mais barato mais vezes

**Pergunta:** Nos produtos com pelo menos duas ofertas disponíveis, quantas vezes cada fornecedor tem o preço mais baixo? (empates contam para todos)

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?fornecedor (COUNT(?p) AS ?produtosMaisBaratos)
WHERE {
  {
    SELECT ?p (MIN(?pr) AS ?minimo)
    WHERE { ?o :forProduct ?p ; :priceExclVat ?pr ; :declaredAvailable true . }
    GROUP BY ?p
    HAVING (COUNT(?o) > 1)
  }
  ?o2 :forProduct ?p ; :priceExclVat ?minimo ; :declaredAvailable true ; :offeredBy ?f .
  ?f :supplierName ?fornecedor .
}
GROUP BY ?fornecedor
ORDER BY DESC(?produtosMaisBaratos) ?fornecedor
```

**Resultado esperado nos dados de teste** (2 linhas):

| fornecedor | produtosMaisBaratos |
|---|---|
| Fornecedor A | 2 |
| Fornecedor B | 2 |

## q9-produtos-exclusivos: Produtos exclusivos de um fornecedor

**Pergunta:** Quantos produtos só um fornecedor vende (lacunas de cobertura do catálogo)?

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?fornecedor (COUNT(DISTINCT ?p) AS ?produtosExclusivos)
WHERE {
  {
    SELECT ?p
    WHERE { ?o :forProduct ?p ; :offeredBy ?f . }
    GROUP BY ?p
    HAVING (COUNT(DISTINCT ?f) = 1)
  }
  ?o2 :forProduct ?p ; :offeredBy ?f2 .
  ?f2 :supplierName ?fornecedor .
}
GROUP BY ?fornecedor
ORDER BY ?fornecedor
```

**Resultado esperado nos dados de teste** (2 linhas):

| fornecedor | produtosExclusivos |
|---|---|
| Fornecedor A | 3 |
| Fornecedor B | 3 |

## q10-catalogo-unificado: Catálogo unificado

**Pergunta:** Que ofertas existem para cada produto, com preço, disponibilidade e quantidade? (alimenta o catálogo da interface)

```sparql
PREFIX : <https://example.org/marketplace#>
PREFIX rdfs: <http://www.w3.org/2000/01/rdf-schema#>
SELECT ?produtoId ?produto ?gtin ?marca ?categoria ?quantidade ?unidade ?fornecedor ?ref ?preco ?disponivel
WHERE {
  ?o :forProduct ?p ; :offeredBy/:supplierName ?fornecedor ; :supplierRef ?ref ;
     :priceExclVat ?preco ; :declaredAvailable ?disponivel .
  ?p :productName ?produto .
  OPTIONAL { ?p :gtin ?gtin }
  OPTIONAL { ?p :brand ?marca }
  OPTIONAL { ?p :inCategory ?c . ?c :categoryName ?categoria }
  OPTIONAL { ?p :hasQuantity ?q . ?q :numericValue ?quantidade ; :hasUnit/:unitSymbol ?unidade }
  BIND(STR(?p) AS ?produtoId)
}
ORDER BY ?produto ?produtoId ?fornecedor ?ref
```

**Resultado esperado nos dados de teste** (16 linhas, primeiras 12 mostradas):

| produtoId | produto | gtin | marca | categoria | quantidade | unidade | fornecedor | ref | preco | disponivel |
|---|---|---|---|---|---|---|---|---|---|---|
| https://example.org/marketplace/data/product/gtin-5601234000011 | Iogurte Natural Mimosa 125 g | 5601234000011 | Mimosa | Iogurte | 125.0 | g | Fornecedor A | A-00006 | 0.3 | True |
| https://example.org/marketplace/data/product/ref-b-b-7011 | Leite Escolar Cheio |  | Vigor | Leite | 1000.0 | ml | Fornecedor B | B-7011 | 0.7 | True |
| https://example.org/marketplace/data/product/gtin-5607047002254 | Leite Fresco Meio Gordo sem Lactose Pingo Doce 1 l | 5607047002254 | Pingo Doce | Leite | 1000.0 | ml | Fornecedor A | A-00002 | 2.0472 | True |
| https://example.org/marketplace/data/product/gtin-5607047002254 | Leite Fresco Meio Gordo sem Lactose Pingo Doce 1 l | 5607047002254 | Pingo Doce | Leite | 1000.0 | ml | Fornecedor B | B-7002 | 2.1 | True |
| https://example.org/marketplace/data/product/gtin-5607047005835 | Leite Magro sem Lactose Pingo Doce 1 l | 5607047005835 | Pingo Doce | Leite | 1000.0 | ml | Fornecedor A | A-00003 | 0.9906 | True |
| https://example.org/marketplace/data/product/gtin-5607047005835 | Leite Magro sem Lactose Pingo Doce 1 l | 5607047005835 | Pingo Doce | Leite | 1000.0 | ml | Fornecedor B | B-7003 | 0.95 | True |
| https://example.org/marketplace/data/product/ref-b-b-7010 | Leite UHT Meio Gordo |  | Mimosa | Leite | 1000.0 | ml | Fornecedor B | B-7010 | 0.6 | True |
| https://example.org/marketplace/data/product/gtin-5601883000047 | Leite UHT Meio Gordo Mimosa 1 l | 5601883000047 | Mimosa | Leite | 1000.0 | ml | Fornecedor A | A-00005 | 0.62 | True |
| https://example.org/marketplace/data/product/gtin-5601883000047 | Leite UHT Meio Gordo Mimosa 1 l | 5601883000047 | Mimosa | Leite | 1000.0 | ml | Fornecedor B | B-7005 | 0.65 | True |
| https://example.org/marketplace/data/product/gtin-5601883000054 | Leite UHT Meio Gordo Mimosa 1 l | 5601883000054 | Mimosa | Leite | 1000.0 | ml | Fornecedor A | A-00007 | 0.63 | True |
| https://example.org/marketplace/data/product/gtin-5601883000061 | Leite UHT Meio Gordo Mimosa 1 l | 5601883000061 | Mimosa | Leite | 1000.0 | ml | Fornecedor A | A-00008 | 0.64 | True |
| https://example.org/marketplace/data/product/gtin-5604260285310 | Leite UHT Meio Gordo PorSi 1 l | 5604260285310 | PorSi | Leite | 1000.0 | ml | Fornecedor A | A-00004 | 0.58 | False |
