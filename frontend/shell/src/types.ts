export interface User {
  id: string
  email: string
  name: string
  role: 'buyer' | 'admin'
}

export interface Session {
  token: string
  user: User
}

export interface CartLine {
  ref: string // referência da oferta (A-00001)
  supplier: string // código do fornecedor (A)
  supplierName: string
  productName: string
  unitPriceExclVat: number
  quantity: number
}

/** Cliente da API entregue aos micro frontends: eles nunca veem o token. */
export interface Api {
  get<T>(path: string): Promise<T>
  post<T>(path: string, body?: unknown): Promise<T>
}
