# Marketplace semântico (WSW3 2026/27)

Marketplace que integra catálogos heterogéneos de fornecedores (dados do Open Food Facts, ODbL;
preços, stock e IVA simulados) e os expõe através de uma ontologia OWL.

## Estrutura
| Pasta | Conteúdo |
|---|---|
| `dados/` | Script que gera os catálogos dos fornecedores A (CSV) e B (XML) e o gabarito de validação |
| `ontology/` | Ontologia OWL (`marketplace.ttl`) e indivíduos de teste |
| `services/ingestion/` | Serviço Go/Gin que lê e normaliza os catálogos e os guarda em PostgreSQL |

## Arranque
1. Gerar os dados (uma vez): `cd dados && python gerar_fornecedores.py --categoria milks --n 200`
2. Gerar o `go.sum` (uma vez): `cd services/ingestion && go mod tidy`
3. Na raiz: `docker compose up --build`

Verificar (no PowerShell usar `curl.exe`): `curl.exe localhost:8081/health`

Parar: `docker compose down` (mantém os dados). Apagar também a base de dados: `docker compose down -v`.

## Serviço `ingestion` (porta 8081)
| Pedido | Descrição |
|---|---|
| `GET /health` | Estado do serviço |
| `GET /api/v1/offers` | Lista ofertas. Filtros: `supplier` (A ou B), `ean`, `brand`; paginação `limit` (1-500, por omissão 50) e `offset` |
| `GET /api/v1/offers/:ref` | Uma oferta pela referência (ex.: `A-00001`) |
| `GET /api/v1/stats` | Contagens por fornecedor (ofertas, sem EAN, disponíveis) |

Normalização: quantidades na unidade base (`G` ou `ML`) e preço sem IVA. Linhas inválidas são rejeitadas
e registadas no log (JSON), sem parar o carregamento.

Persistência: PostgreSQL (tabela `offers`, criada no arranque). A gravação é um upsert pela referência, por isso
reiniciar o serviço não duplica dados. Se a base de dados cair, `/health` devolve 503. Sem `DATABASE_URL` o serviço
usa memória (só para desenvolvimento).

Testes: `cd services/ingestion && go test ./...` (os testes de PostgreSQL só correm com uma base de testes:
`TEST_DATABASE_URL="postgres://utilizador:pass@localhost:5432/base?sslmode=disable"`; apagam a tabela `offers`).

Variáveis: `PORT` (por omissão 8081), `DATA_DIR` (por omissão `/data`), `DATABASE_URL` (ligação ao PostgreSQL).
