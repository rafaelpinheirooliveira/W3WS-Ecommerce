import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import Orders from './Orders'
import RateSupplier from './RateSupplier'
import type { Api, CartLine, Order } from './types'

const cart: CartLine[] = [
  { ref: 'A-1', supplier: 'A', supplierName: 'Fornecedor A', productName: 'Leite Magro', unitPriceExclVat: 0.99, quantity: 2 },
]

const placed: Order = {
  id: 'aaaaaaaa11112222', status: 'placed', createdAt: '2026-12-06T10:00:00Z', totalCents: 210, total: 2.1,
  lines: [{ supplier: 'A', offerRef: 'A-1', name: 'Leite Magro', quantity: 2, lineTotalCents: 210 }],
}
const delivered: Order = { ...placed, id: 'bbbbbbbb33334444', status: 'delivered', lines: [...placed.lines, { supplier: 'B', offerRef: 'B-1', name: 'Leite B', quantity: 1, lineTotalCents: 70 }] }

function fakeApi(orders: Order[] = [], post: Api['post'] = vi.fn()): Api {
  return { get: vi.fn(async () => ({ items: orders })), post } as unknown as Api
}

const noop = () => undefined

describe('Orders', () => {
  it('mostra o carrinho com subtotal e deixa mudar a quantidade e remover', async () => {
    const onSet = vi.fn()
    const onRemove = vi.fn()
    render(<Orders api={fakeApi()} cart={cart} onSetQuantity={onSet} onRemove={onRemove} onClearCart={noop} />)
    expect(await screen.findByText(/Subtotal sem IVA/)).toHaveTextContent('1,98')
    fireEvent.change(screen.getByLabelText(/Quantidade de Leite Magro/), { target: { value: '5' } })
    expect(onSet).toHaveBeenCalledWith('A-1', 5)
    fireEvent.click(screen.getByRole('button', { name: /Remover Leite Magro/ }))
    expect(onRemove).toHaveBeenCalledWith('A-1')
  })

  it('finaliza a encomenda enviando só ref e quantidade (nunca o preço)', async () => {
    const post = vi.fn(async () => ({ ...placed }))
    const onClear = vi.fn()
    render(<Orders api={fakeApi([], post as unknown as Api["post"])} cart={cart} onSetQuantity={noop} onRemove={noop} onClearCart={onClear} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Finalizar encomenda' }))
    await waitFor(() => expect(onClear).toHaveBeenCalled())
    expect(post).toHaveBeenCalledWith('/api/v1/orders', { lines: [{ ref: 'A-1', quantity: 2 }] })
    expect(await screen.findByRole('status')).toHaveTextContent('aaaaaaaa registada')
  })

  it('mostra o erro do servidor e mantém o carrinho', async () => {
    const post = vi.fn(async () => {
      throw new Error('a oferta A-1 não está disponível')
    })
    const onClear = vi.fn()
    render(<Orders api={fakeApi([], post as unknown as Api["post"])} cart={cart} onSetQuantity={noop} onRemove={noop} onClearCart={onClear} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Finalizar encomenda' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('não está disponível')
    expect(onClear).not.toHaveBeenCalled()
  })

  it('só permite avaliar encomendas entregues, uma nota por fornecedor', async () => {
    render(<Orders api={fakeApi([placed, delivered])} cart={[]} onSetQuantity={noop} onRemove={noop} onClearCart={noop} />)
    const p = await screen.findByRole('article', { name: 'Encomenda aaaaaaaa' })
    expect(within(p).getByRole('button', { name: /Confirmar entrega/ })).toBeInTheDocument()
    expect(within(p).queryByRole('button', { name: 'Avaliar' })).not.toBeInTheDocument()

    const d = screen.getByRole('article', { name: 'Encomenda bbbbbbbb' })
    expect(within(d).getAllByRole('button', { name: 'Avaliar' })).toHaveLength(2) // A e B
  })

  it('confirma a entrega e volta a carregar a lista', async () => {
    const post = vi.fn(async () => ({ ...placed, status: 'delivered' }))
    const api = fakeApi([placed], post as unknown as Api["post"])
    render(<Orders api={api} cart={[]} onSetQuantity={noop} onRemove={noop} onClearCart={noop} />)
    fireEvent.click(await screen.findByRole('button', { name: /Confirmar entrega/ }))
    await waitFor(() => expect(post).toHaveBeenCalledWith('/api/v1/orders/aaaaaaaa11112222/deliver'))
    await waitFor(() => expect(api.get).toHaveBeenCalledTimes(2))
  })
})

describe('RateSupplier', () => {
  afterEach(() => vi.useRealTimers())

  it('envia a avaliação e acompanha a transação até ficar confirmada', async () => {
    vi.useFakeTimers()
    const statuses = ['pending', 'success']
    const api = {
      post: vi.fn(async () => ({ txHash: '0xabc', explorer: 'https://sepolia.etherscan.io/tx/0xabc' })),
      get: vi.fn(async () => ({ hash: '0xabc', status: statuses.shift() })),
    } as unknown as Api
    render(<RateSupplier api={api} orderId="o1" supplier="A" pollMs={1000} />)

    fireEvent.change(screen.getByLabelText('Nota para o fornecedor A'), { target: { value: '4' } })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Avaliar' }))
    })
    expect(api.post).toHaveBeenCalledWith('/api/v1/reputation/ratings', { supplier: 'A', orderId: 'o1', score: 4 })
    expect(screen.getByRole('status')).toHaveTextContent('A registar na blockchain')

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000) // 1.ª consulta: pending
    })
    expect(screen.getByRole('status')).toHaveTextContent('A registar na blockchain')
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000) // 2.ª consulta: success
    })
    expect(screen.getByRole('status')).toHaveTextContent('Avaliação registada na blockchain')
    expect(screen.getByRole('link', { name: 'ver transação' })).toHaveAttribute('href', 'https://sepolia.etherscan.io/tx/0xabc')
  })

  it('mostra o motivo quando a avaliação é recusada (por exemplo, já avaliada)', async () => {
    const api = { post: vi.fn(async () => { throw new Error('esta encomenda já avaliou este fornecedor') }), get: vi.fn() } as unknown as Api
    render(<RateSupplier api={api} orderId="o1" supplier="A" />)
    fireEvent.click(screen.getByRole('button', { name: 'Avaliar' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('já avaliou')
    expect(screen.getByRole('button', { name: 'Avaliar' })).toBeEnabled() // pode tentar outra vez
  })
})
