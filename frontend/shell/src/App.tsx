import { lazy, useMemo } from 'react'
import { NavLink, Navigate, Route, Routes } from 'react-router-dom'
import { createApi } from './api'
import Login from './pages/Login'
import Queries from './pages/Queries'
import Reputation from './pages/Reputation'
import { RemoteBoundary } from './RemoteBoundary'
import { useStore } from './store'

// Micro frontends: carregados só quando o utilizador abre a página respetiva.
const Catalog = lazy(() => import('mf_catalog/Catalog'))
const Orders = lazy(() => import('mf_orders/Orders'))

export default function App() {
  const session = useStore((s) => s.session)
  const cart = useStore((s) => s.cart)
  const notice = useStore((s) => s.notice)
  const { logout, addToCart, setQuantity, removeFromCart, clearCart, dismissNotice } = useStore.getState()

  // O cliente lê o token do estado no momento de cada pedido (nunca o guarda em variáveis soltas).
  const api = useMemo(
    () => createApi(() => useStore.getState().session?.token ?? null, () => useStore.getState().logout('A sessão expirou. Entra outra vez.')),
    [],
  )

  if (!session) {
    return (
      <main className="auth">
        {notice && (
          <div className="card notice" role="status">
            {notice} <button onClick={dismissNotice}>Fechar</button>
          </div>
        )}
        <Login api={api} />
      </main>
    )
  }

  const count = cart.reduce((n, l) => n + l.quantity, 0)
  return (
    <>
      <header className="topbar">
        <h1>Marketplace</h1>
        <nav aria-label="Principal">
          <NavLink to="/" end>
            Catálogo
          </NavLink>
          <NavLink to="/orders">Carrinho e encomendas{count > 0 && <span className="badge">{count}</span>}</NavLink>
          <NavLink to="/queries">Consultas SPARQL</NavLink>
          <NavLink to="/reputation">Reputação (blockchain)</NavLink>
        </nav>
        <div className="user">
          <span>
            {session.user.name} <small className="muted">({session.user.role})</small>
          </span>
          <button onClick={() => logout()}>Sair</button>
        </div>
      </header>
      <main>
        <Routes>
          <Route
            path="/"
            element={
              <RemoteBoundary name="catálogo">
                <Catalog api={api} onAddToCart={(line) => addToCart(line)} />
              </RemoteBoundary>
            }
          />
          <Route
            path="/orders"
            element={
              <RemoteBoundary name="encomendas">
                <Orders api={api} cart={cart} onSetQuantity={setQuantity} onRemove={removeFromCart} onClearCart={clearCart} />
              </RemoteBoundary>
            }
          />
          <Route path="/queries" element={<Queries api={api} isAdmin={session.user.role === 'admin'} />} />
          <Route path="/reputation" element={<Reputation api={api} />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
    </>
  )
}
