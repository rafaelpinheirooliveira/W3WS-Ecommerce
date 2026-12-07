import type { CatalogRow, Offer, Product } from './types'

/** O código do fornecedor é o prefixo da referência da oferta (A-00001 -> A). */
export function supplierCode(ref: string): string {
  return ref.split('-')[0]
}

/**
 * Agrupa as linhas da consulta (uma por oferta) em produtos com a lista das suas ofertas.
 * É aqui que se vê o valor da reconciliação: ofertas de fornecedores diferentes sobre o
 * mesmo produto chegam já juntas.
 */
export function groupRows(rows: CatalogRow[]): Product[] {
  const byId = new Map<string, Product>()
  for (const r of rows) {
    let p = byId.get(r.produtoId)
    if (!p) {
      p = {
        id: r.produtoId,
        name: r.produto,
        gtin: r.gtin,
        brand: r.marca,
        category: r.categoria,
        quantity: r.quantidade,
        unit: r.unidade,
        offers: [],
      }
      byId.set(r.produtoId, p)
    }
    if (!p.offers.some((o) => o.ref === r.ref)) {
      p.offers.push({
        ref: r.ref,
        supplier: supplierCode(r.ref),
        supplierName: r.fornecedor,
        price: r.preco,
        available: r.disponivel,
      })
    }
  }
  const products = [...byId.values()]
  for (const p of products) p.offers.sort((a, b) => a.price - b.price || a.ref.localeCompare(b.ref))
  return products
}

/** Oferta disponível mais barata (a primeira disponível, já que estão ordenadas por preço). */
export function cheapestAvailable(offers: Offer[]): Offer | undefined {
  return offers.find((o) => o.available)
}

export interface Filters {
  text: string
  onlyAvailable: boolean
  onlyCompared: boolean // só produtos com ofertas de mais de um fornecedor
  sort: 'name' | 'price'
}

export function applyFilters(products: Product[], f: Filters): Product[] {
  const q = f.text.trim().toLowerCase()
  const out = products.filter((p) => {
    if (q && !`${p.name} ${p.brand ?? ''} ${p.gtin ?? ''}`.toLowerCase().includes(q)) return false
    if (f.onlyAvailable && !p.offers.some((o) => o.available)) return false
    if (f.onlyCompared && new Set(p.offers.map((o) => o.supplier)).size < 2) return false
    return true
  })
  const price = (p: Product) => cheapestAvailable(p.offers)?.price ?? Number.POSITIVE_INFINITY
  return out.sort((a, b) => (f.sort === 'price' ? price(a) - price(b) || a.name.localeCompare(b.name) : a.name.localeCompare(b.name)))
}

const eur = new Intl.NumberFormat('pt-PT', { style: 'currency', currency: 'EUR' })
export const formatEur = (n: number) => eur.format(n)

export function formatQuantity(q?: number, unit?: string): string {
  if (q === undefined || !unit) return ''
  return `${new Intl.NumberFormat('pt-PT').format(q)} ${unit}`
}
