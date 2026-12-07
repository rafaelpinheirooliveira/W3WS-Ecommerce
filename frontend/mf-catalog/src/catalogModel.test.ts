import { applyFilters, cheapestAvailable, groupRows, supplierCode } from './catalogModel'
import type { CatalogRow } from './types'

const row = (over: Partial<CatalogRow>): CatalogRow => ({
  produtoId: 'p1', produto: 'Leite Magro', marca: 'Pingo Doce', fornecedor: 'Fornecedor A', ref: 'A-1', preco: 1, disponivel: true, ...over,
})

const rows: CatalogRow[] = [
  row({ ref: 'A-1', preco: 0.99 }),
  row({ ref: 'B-1', fornecedor: 'Fornecedor B', preco: 0.95 }), // mesmo produto, outro fornecedor
  row({ produtoId: 'p2', produto: 'Iogurte', marca: 'Mimosa', ref: 'A-2', preco: 0.3, gtin: '5601234000011' }),
  row({ produtoId: 'p3', produto: 'Leite Escolar', marca: 'Vigor', fornecedor: 'Fornecedor B', ref: 'B-3', preco: 0.7, disponivel: false }),
]

describe('groupRows', () => {
  it('junta as ofertas do mesmo produto e ordena-as por preço', () => {
    const products = groupRows(rows)
    expect(products).toHaveLength(3)
    const milk = products.find((p) => p.id === 'p1')!
    expect(milk.offers.map((o) => o.ref)).toEqual(['B-1', 'A-1'])
    expect(milk.offers[0].supplier).toBe('B')
  })

  it('não duplica a mesma oferta se a consulta a repetir', () => {
    expect(groupRows([...rows, rows[0]]).find((p) => p.id === 'p1')!.offers).toHaveLength(2)
  })

  it('devolve lista vazia sem linhas', () => expect(groupRows([])).toEqual([]))
})

describe('supplierCode / cheapestAvailable', () => {
  it('lê o fornecedor do prefixo da referência', () => {
    expect(supplierCode('A-00001')).toBe('A')
    expect(supplierCode('B-7001')).toBe('B')
  })

  it('ignora ofertas indisponíveis', () => {
    const offers = groupRows([row({ ref: 'A-1', preco: 0.5, disponivel: false }), row({ ref: 'B-1', fornecedor: 'Fornecedor B', preco: 0.8 })])[0].offers
    expect(cheapestAvailable(offers)?.ref).toBe('B-1')
    expect(cheapestAvailable([])).toBeUndefined()
  })
})

describe('applyFilters', () => {
  const products = groupRows(rows)
  const base = { text: '', onlyAvailable: false, onlyCompared: false, sort: 'name' as const }

  it('pesquisa por nome, marca e GTIN sem distinguir maiúsculas', () => {
    expect(applyFilters(products, { ...base, text: 'MIMOSA' }).map((p) => p.id)).toEqual(['p2'])
    expect(applyFilters(products, { ...base, text: '5601234000011' }).map((p) => p.id)).toEqual(['p2'])
    expect(applyFilters(products, { ...base, text: 'leite' })).toHaveLength(2)
  })

  it('filtra por disponibilidade e por vários fornecedores', () => {
    expect(applyFilters(products, { ...base, onlyAvailable: true }).map((p) => p.id)).not.toContain('p3')
    expect(applyFilters(products, { ...base, onlyCompared: true }).map((p) => p.id)).toEqual(['p1'])
  })

  it('ordena por preço, com os indisponíveis no fim', () => {
    expect(applyFilters(products, { ...base, sort: 'price' }).map((p) => p.id)).toEqual(['p2', 'p1', 'p3'])
  })
})
