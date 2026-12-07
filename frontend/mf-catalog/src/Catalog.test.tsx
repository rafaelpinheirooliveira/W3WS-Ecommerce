import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import Catalog from './Catalog'
import type { Api } from './types'

const rows = [
  { produtoId: 'p1', produto: 'Leite Magro', marca: 'Pingo Doce', quantidade: 1000, unidade: 'ml', fornecedor: 'Fornecedor A', ref: 'A-1', preco: 0.99, disponivel: true },
  { produtoId: 'p1', produto: 'Leite Magro', marca: 'Pingo Doce', quantidade: 1000, unidade: 'ml', fornecedor: 'Fornecedor B', ref: 'B-1', preco: 0.95, disponivel: true },
  { produtoId: 'p2', produto: 'Iogurte Natural', marca: 'Mimosa', fornecedor: 'Fornecedor A', ref: 'A-2', preco: 0.3, disponivel: false },
]

function fakeApi(over: Partial<Record<string, unknown>> = {}): Api {
  return {
    get: vi.fn(async (path: string) => {
      if (path in over) {
        const v = over[path]
        if (v instanceof Error) throw v
        return v
      }
      if (path.endsWith('q10-catalogo-unificado')) return { rows }
      if (path.endsWith('/suppliers/A')) return { ratingCount: 3, average: 4.5 }
      throw new Error('sem reputação')
    }),
    post: vi.fn(),
  } as unknown as Api
}

describe('Catalog', () => {
  it('mostra o mesmo produto uma só vez com as ofertas dos dois fornecedores', async () => {
    render(<Catalog api={fakeApi()} onAddToCart={() => undefined} />)
    const card = await screen.findByRole('article', { name: 'Leite Magro' })
    expect(within(card).getByText('Fornecedor A')).toBeInTheDocument()
    expect(within(card).getByText('Fornecedor B')).toBeInTheDocument()
    expect(within(card).getByText('mais barata')).toBeInTheDocument()
    // o iogurte só tem uma oferta, indisponível: escondido por omissão (só disponíveis)
    expect(screen.queryByRole('article', { name: 'Iogurte Natural' })).not.toBeInTheDocument()
  })

  it('mostra a reputação do fornecedor quando existe e funciona sem ela', async () => {
    render(<Catalog api={fakeApi()} onAddToCart={() => undefined} />)
    expect(await screen.findByText(/★ 4\.5/)).toBeInTheDocument() // A tem avaliações; B falhou e não aparece
    expect(screen.getAllByText(/★/)).toHaveLength(1)
  })

  it('adiciona ao carrinho a oferta escolhida com o preço do catálogo', async () => {
    const onAdd = vi.fn()
    render(<Catalog api={fakeApi()} onAddToCart={onAdd} />)
    fireEvent.click(await screen.findByRole('button', { name: /Adicionar Leite Magro de Fornecedor B/ }))
    expect(onAdd).toHaveBeenCalledWith({
      ref: 'B-1', supplier: 'B', supplierName: 'Fornecedor B', productName: 'Leite Magro', unitPriceExclVat: 0.95,
    })
    expect(screen.getByRole('status')).toHaveTextContent('adicionado ao carrinho')
  })

  it('desativa o botão de ofertas indisponíveis', async () => {
    render(<Catalog api={fakeApi()} onAddToCart={() => undefined} />)
    fireEvent.click(await screen.findByLabelText('Só disponíveis'))
    const card = await screen.findByRole('article', { name: 'Iogurte Natural' })
    expect(within(card).getByRole('button', { name: /Adicionar/ })).toBeDisabled()
    expect(within(card).getByText('indisponível')).toBeInTheDocument()
  })

  it('pesquisa por texto', async () => {
    render(<Catalog api={fakeApi()} onAddToCart={() => undefined} />)
    await screen.findByRole('article', { name: 'Leite Magro' })
    fireEvent.change(screen.getByLabelText('Pesquisar'), { target: { value: 'xyz' } })
    expect(screen.queryByRole('article', { name: 'Leite Magro' })).not.toBeInTheDocument()
    expect(screen.getByText('0 de 2 produtos')).toBeInTheDocument()
  })

  it('mostra o erro se o catálogo falhar', async () => {
    const api = fakeApi({ '/api/v1/semantic/queries/q10-catalogo-unificado': new Error('Fuseki indisponível') })
    render(<Catalog api={api} onAddToCart={() => undefined} />)
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Fuseki indisponível'))
  })
})
