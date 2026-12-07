import { useStore } from './store'

const line = { ref: 'A-1', supplier: 'A', supplierName: 'Fornecedor A', productName: 'Leite', unitPriceExclVat: 0.9 }
const session = { token: 't', user: { id: 'u1', email: 'a@b.pt', name: 'Ana', role: 'buyer' as const } }

beforeEach(() => useStore.setState({ session: null, cart: [], notice: null }))

describe('carrinho', () => {
  it('soma a quantidade quando a mesma oferta é adicionada outra vez', () => {
    useStore.getState().addToCart(line)
    useStore.getState().addToCart(line, 2)
    expect(useStore.getState().cart).toEqual([{ ...line, quantity: 3 }])
  })

  it('mantém a quantidade entre 1 e 99', () => {
    const s = useStore.getState()
    s.addToCart(line)
    s.setQuantity('A-1', 500)
    expect(useStore.getState().cart[0].quantity).toBe(99)
    s.setQuantity('A-1', 0)
    expect(useStore.getState().cart[0].quantity).toBe(1)
    s.setQuantity('A-1', Number.NaN)
    expect(useStore.getState().cart[0].quantity).toBe(1)
  })

  it('remove e esvazia', () => {
    const s = useStore.getState()
    s.addToCart(line)
    s.addToCart({ ...line, ref: 'B-1' })
    s.removeFromCart('A-1')
    expect(useStore.getState().cart.map((l) => l.ref)).toEqual(['B-1'])
    s.clearCart()
    expect(useStore.getState().cart).toEqual([])
  })
})

describe('sessão', () => {
  it('termina a sessão, apaga o carrinho e guarda o motivo', () => {
    useStore.getState().setSession(session)
    useStore.getState().addToCart(line)
    useStore.getState().logout('A sessão expirou.')
    const s = useStore.getState()
    expect(s.session).toBeNull()
    expect(s.cart).toEqual([])
    expect(s.notice).toBe('A sessão expirou.')
  })

  it('não grava o token em nenhum armazenamento do browser', () => {
    useStore.getState().setSession(session)
    expect(JSON.stringify({ ...localStorage })).not.toContain('"t"')
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
  })
})
