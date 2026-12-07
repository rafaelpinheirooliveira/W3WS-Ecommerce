import { useCallback, useEffect, useState } from 'react'
import { formatCents, formatDate, formatEur, shortId, suppliersOf } from './format'
import RateSupplier from './RateSupplier'
import type { Api, CartLine, Order } from './types'

export interface OrdersProps {
  api: Api
  cart: CartLine[]
  onSetQuantity: (ref: string, qty: number) => void
  onRemove: (ref: string) => void
  onClearCart: () => void
}

export default function Orders({ api, cart, onSetQuantity, onRemove, onClearCart }: OrdersProps) {
  const [orders, setOrders] = useState<Order[]>([])
  const [error, setError] = useState<string | null>(null)
  const [placing, setPlacing] = useState(false)
  const [message, setMessage] = useState<string | null>(null)

  const load = useCallback(async () => {
    try {
      const r = await api.get<{ items: Order[] }>('/api/v1/orders')
      setOrders(r.items)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Erro inesperado')
    }
  }, [api])

  useEffect(() => {
    void load()
  }, [load])

  // Estimativa sem IVA: o total definitivo (com IVA) é calculado pelo servidor com os preços do catálogo.
  const estimate = cart.reduce((sum, l) => sum + l.unitPriceExclVat * l.quantity, 0)

  async function checkout() {
    setPlacing(true)
    setError(null)
    setMessage(null)
    try {
      const o = await api.post<Order>('/api/v1/orders', { lines: cart.map((l) => ({ ref: l.ref, quantity: l.quantity })) })
      onClearCart()
      setMessage(`Encomenda ${shortId(o.id)} registada: ${formatCents(o.totalCents)} (com IVA).`)
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Erro inesperado')
    } finally {
      setPlacing(false)
    }
  }

  async function deliver(id: string) {
    setError(null)
    try {
      await api.post<Order>(`/api/v1/orders/${id}/deliver`)
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Erro inesperado')
    }
  }

  return (
    <section>
      <h2>Carrinho e encomendas</h2>
      {message && (
        <p className="ok" role="status">
          {message}
        </p>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}

      <div className="card">
        <h3>Carrinho</h3>
        {cart.length === 0 ? (
          <p className="muted">O carrinho está vazio. Escolhe ofertas no catálogo.</p>
        ) : (
          <>
            <div className="scroll">
              <table>
                <thead>
                  <tr>
                    <th>Produto</th>
                    <th>Fornecedor</th>
                    <th>Preço (sem IVA)</th>
                    <th>Quantidade</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {cart.map((l) => (
                    <tr key={l.ref}>
                      <td>{l.productName}</td>
                      <td>{l.supplierName}</td>
                      <td>{formatEur(l.unitPriceExclVat)}</td>
                      <td>
                        <input
                          className="qty"
                          type="number"
                          min={1}
                          max={99}
                          value={l.quantity}
                          aria-label={`Quantidade de ${l.productName} (${l.supplierName})`}
                          onChange={(e) => onSetQuantity(l.ref, Number(e.target.value))}
                        />
                      </td>
                      <td>
                        <button onClick={() => onRemove(l.ref)} aria-label={`Remover ${l.productName} (${l.supplierName})`}>
                          Remover
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p className="total">Subtotal sem IVA: {formatEur(estimate)}</p>
            <div className="actions">
              <button className="primary" onClick={checkout} disabled={placing}>
                {placing ? 'A registar…' : 'Finalizar encomenda'}
              </button>
              <button onClick={onClearCart} disabled={placing}>
                Esvaziar
              </button>
            </div>
          </>
        )}
      </div>

      <div className="card">
        <h3>As minhas encomendas</h3>
        {orders.length === 0 ? (
          <p className="muted">Ainda não fizeste nenhuma encomenda.</p>
        ) : (
          orders.map((o) => (
            <article key={o.id} className="card" aria-label={`Encomenda ${shortId(o.id)}`}>
              <h3>
                Encomenda {shortId(o.id)}{' '}
                <span className={o.status === 'delivered' ? 'pill best' : 'pill'}>{o.status === 'delivered' ? 'entregue' : 'registada'}</span>
              </h3>
              <p className="muted">
                {formatDate(o.createdAt)} · total {formatCents(o.totalCents)} (com IVA)
              </p>
              <ul>
                {o.lines.map((l) => (
                  <li key={l.offerRef}>
                    {l.quantity} × {l.name} <span className="muted">({l.supplier}, {l.offerRef})</span> — {formatCents(l.lineTotalCents)}
                  </li>
                ))}
              </ul>
              {o.status === 'placed' ? (
                <button onClick={() => deliver(o.id)}>Confirmar entrega (simulação)</button>
              ) : (
                <div>
                  <p className="muted">Avalia os fornecedores desta encomenda. A nota fica registada na blockchain e não pode ser alterada.</p>
                  {suppliersOf(o.lines).map((s) => (
                    <div key={s}>
                      <RateSupplier api={api} orderId={o.id} supplier={s} />
                    </div>
                  ))}
                </div>
              )}
            </article>
          ))
        )}
      </div>
    </section>
  )
}
