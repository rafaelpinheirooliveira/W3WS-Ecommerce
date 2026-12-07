import { create } from 'zustand'
import type { CartLine, Session } from './types'

const MAX_QTY = 99

interface State {
  session: Session | null
  cart: CartLine[]
  notice: string | null
  setSession: (s: Session) => void
  logout: (reason?: string) => void
  addToCart: (line: Omit<CartLine, 'quantity'>, qty?: number) => void
  setQuantity: (ref: string, qty: number) => void
  removeFromCart: (ref: string) => void
  clearCart: () => void
  dismissNotice: () => void
}

const clamp = (n: number) => Math.min(MAX_QTY, Math.max(1, Math.floor(n) || 1))

/**
 * Estado global do shell: sessão e carrinho.
 * O token fica SÓ em memória (nunca em localStorage): um script injetado não o consegue ler do
 * armazenamento do browser. O custo é ter de voltar a entrar depois de recarregar a página.
 */
export const useStore = create<State>((set) => ({
  session: null,
  cart: [],
  notice: null,
  setSession: (session) => set({ session, notice: null }),
  logout: (reason) => set({ session: null, cart: [], notice: reason ?? null }),
  addToCart: (line, qty = 1) =>
    set((s) => {
      const existing = s.cart.find((l) => l.ref === line.ref)
      if (existing) {
        return { cart: s.cart.map((l) => (l.ref === line.ref ? { ...l, quantity: clamp(l.quantity + qty) } : l)) }
      }
      return { cart: [...s.cart, { ...line, quantity: clamp(qty) }] }
    }),
  setQuantity: (ref, qty) => set((s) => ({ cart: s.cart.map((l) => (l.ref === ref ? { ...l, quantity: clamp(qty) } : l)) })),
  removeFromCart: (ref) => set((s) => ({ cart: s.cart.filter((l) => l.ref !== ref) })),
  clearCart: () => set({ cart: [] }),
  dismissNotice: () => set({ notice: null }),
}))
