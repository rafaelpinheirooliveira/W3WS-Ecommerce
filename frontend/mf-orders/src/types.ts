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

export interface OrderLine {
  supplier: string
  offerRef: string
  name: string
  quantity: number
  lineTotalCents: number
}

export interface Order {
  id: string
  status: 'placed' | 'delivered'
  createdAt: string
  deliveredAt?: string
  totalCents: number
  total: number
  lines: OrderLine[]
}

export interface TxInfo {
  hash: string
  status: 'pending' | 'success' | 'failed'
  blockNumber?: number
}
