// Contrato com o shell (copiado de propósito: os micro frontends não partilham código em tempo de build).
export interface Api {
  get<T>(path: string): Promise<T>
  post<T>(path: string, body?: unknown): Promise<T>
}

export interface CartLine {
  ref: string
  supplier: string
  supplierName: string
  productName: string
  unitPriceExclVat: number
  quantity: number
}

/** Uma linha da consulta SPARQL q10 (catálogo unificado): uma oferta de um produto. */
export interface CatalogRow {
  produtoId: string
  produto: string
  gtin?: string
  marca?: string
  categoria?: string
  quantidade?: number
  unidade?: string
  fornecedor: string
  ref: string
  preco: number
  disponivel: boolean
}

export interface Offer {
  ref: string
  supplier: string // código: A, B
  supplierName: string
  price: number // sem IVA
  available: boolean
}

export interface Product {
  id: string
  name: string
  gtin?: string
  brand?: string
  category?: string
  quantity?: number
  unit?: string
  offers: Offer[]
}
