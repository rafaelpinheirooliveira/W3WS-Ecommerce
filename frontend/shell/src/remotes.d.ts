// Tipos dos micro frontends carregados em tempo de execução (Module Federation).
declare module 'mf_catalog/Catalog' {
  import type { ComponentType } from 'react'
  import type { Api, CartLine } from './types'
  const Catalog: ComponentType<{
    api: Api
    onAddToCart: (line: Omit<CartLine, 'quantity'>) => void
  }>
  export default Catalog
}

declare module 'mf_orders/Orders' {
  import type { ComponentType } from 'react'
  import type { Api, CartLine } from './types'
  const Orders: ComponentType<{
    api: Api
    cart: CartLine[]
    onSetQuantity: (ref: string, qty: number) => void
    onRemove: (ref: string) => void
    onClearCart: () => void
  }>
  export default Orders
}
