import { useEffect, useMemo, useState } from 'react'
import { applyFilters, cheapestAvailable, formatEur, formatQuantity, groupRows, supplierCode } from './catalogModel'
import type { Api, CartLine, CatalogRow, Product } from './types'

export interface CatalogProps {
  api: Api
  onAddToCart: (line: Omit<CartLine, 'quantity'>) => void
}

interface Reputation {
  ratingCount: number
  average: number
}

export default function Catalog({ api, onAddToCart }: CatalogProps) {
  const [products, setProducts] = useState<Product[]>([])
  const [reputation, setReputation] = useState<Record<string, Reputation>>({})
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [added, setAdded] = useState<string | null>(null)
  const [text, setText] = useState('')
  const [onlyAvailable, setOnlyAvailable] = useState(true)
  const [onlyCompared, setOnlyCompared] = useState(false)
  const [sort, setSort] = useState<'name' | 'price'>('name')

  useEffect(() => {
    let cancelled = false
    api
      .get<{ rows: CatalogRow[] }>('/api/v1/semantic/queries/q10-catalogo-unificado')
      .then((r) => {
        if (cancelled) return
        const grouped = groupRows(r.rows)
        setProducts(grouped)
        // A reputação vem da blockchain; se não estiver disponível, o catálogo funciona na mesma.
        const suppliers = [...new Set(grouped.flatMap((p) => p.offers.map((o) => o.supplier)))]
        suppliers.forEach((s) =>
          api
            .get<Reputation>(`/api/v1/reputation/suppliers/${s}`)
            .then((rep) => !cancelled && setReputation((cur) => ({ ...cur, [s]: rep })))
            .catch(() => undefined),
        )
      })
      .catch((e: Error) => !cancelled && setError(e.message))
      .finally(() => !cancelled && setLoading(false))
    return () => {
      cancelled = true
    }
  }, [api])

  const visible = useMemo(
    () => applyFilters(products, { text, onlyAvailable, onlyCompared, sort }),
    [products, text, onlyAvailable, onlyCompared, sort],
  )

  function add(p: Product, ref: string) {
    const o = p.offers.find((x) => x.ref === ref)
    if (!o) return
    onAddToCart({
      ref: o.ref,
      supplier: o.supplier,
      supplierName: o.supplierName,
      productName: p.name,
      unitPriceExclVat: o.price,
    })
    setAdded(`${p.name} (${o.supplierName})`)
  }

  return (
    <section>
      <h2>Catálogo</h2>
      <p className="muted">
        Os catálogos dos fornecedores reunidos num só: o mesmo produto, vendido por fornecedores diferentes, aparece uma única vez
        com todas as ofertas lado a lado. Preços sem IVA.
      </p>

      <div className="toolbar">
        <label>
          Pesquisar
          <input type="search" value={text} onChange={(e) => setText(e.target.value)} placeholder="nome, marca ou GTIN" />
        </label>
        <label>
          Ordenar por
          <select value={sort} onChange={(e) => setSort(e.target.value as 'name' | 'price')}>
            <option value="name">Nome</option>
            <option value="price">Preço mais baixo</option>
          </select>
        </label>
        <label className="inline">
          <input type="checkbox" checked={onlyAvailable} onChange={(e) => setOnlyAvailable(e.target.checked)} />
          Só disponíveis
        </label>
        <label className="inline">
          <input type="checkbox" checked={onlyCompared} onChange={(e) => setOnlyCompared(e.target.checked)} />
          Só com vários fornecedores
        </label>
      </div>

      {added && (
        <p className="ok" role="status">
          «{added}» adicionado ao carrinho.
        </p>
      )}
      {loading && <p className="muted">A carregar o catálogo…</p>}
      {error && (
        <p className="error" role="alert">
          Não foi possível carregar o catálogo: {error}
        </p>
      )}
      {!loading && !error && (
        <p className="muted" aria-live="polite">
          {visible.length} de {products.length} produtos
        </p>
      )}

      <div className="grid">
        {visible.map((p) => {
          const best = cheapestAvailable(p.offers)
          return (
            <article className="card product" key={p.id} aria-label={p.name}>
              <h3>{p.name}</h3>
              <p className="muted">
                {[p.brand, formatQuantity(p.quantity, p.unit), p.category].filter(Boolean).join(' · ')}
                {p.gtin && (
                  <>
                    {' · '}GTIN <code>{p.gtin}</code>
                  </>
                )}
              </p>
              <table>
                <tbody>
                  {p.offers.map((o) => {
                    const rep = reputation[supplierCode(o.ref)]
                    return (
                      <tr className="offer-row" key={o.ref}>
                        <td>
                          {o.supplierName}
                          {rep && rep.ratingCount > 0 && (
                            <span className="stars" title={`${rep.ratingCount} avaliações registadas na blockchain`}>
                              {' '}
                              ★ {rep.average.toFixed(1)}
                            </span>
                          )}
                        </td>
                        <td>
                          <strong>{formatEur(o.price)}</strong>{' '}
                          {best?.ref === o.ref && p.offers.filter((x) => x.available).length > 1 && <span className="pill best">mais barata</span>}
                          {!o.available && <span className="pill off">indisponível</span>}
                        </td>
                        <td>
                          <button disabled={!o.available} onClick={() => add(p, o.ref)} aria-label={`Adicionar ${p.name} de ${o.supplierName} ao carrinho`}>
                            Adicionar
                          </button>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </article>
          )
        })}
      </div>
    </section>
  )
}
