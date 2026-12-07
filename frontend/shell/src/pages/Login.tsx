import { type FormEvent, useState } from 'react'
import { useStore } from '../store'
import type { Api, User } from '../types'

export default function Login({ api }: { api: Api }) {
  const setSession = useStore((s) => s.setSession)
  const [mode, setMode] = useState<'login' | 'register'>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [name, setName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function signIn() {
    const { access_token } = await api.post<{ access_token: string }>('/api/v1/auth/login', { email, password })
    // O /me é pedido com o token acabado de receber; só depois a sessão passa a existir.
    const res = await fetch('/api/v1/me', { headers: { Authorization: `Bearer ${access_token}` } })
    if (!res.ok) throw new Error('Não foi possível obter o perfil.')
    const user = (await res.json()) as User
    setSession({ token: access_token, user })
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      if (mode === 'register') await api.post('/api/v1/auth/register', { email, password, name })
      await signIn()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Erro inesperado')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card login" onSubmit={submit} aria-label={mode === 'login' ? 'Entrar' : 'Criar conta'}>
      <h1>Marketplace de fornecedores</h1>
      <p className="muted">Catálogos de vários fornecedores reunidos num só, com reputação registada na blockchain.</p>
      <div className="tabs" role="tablist">
        <button type="button" role="tab" aria-selected={mode === 'login'} onClick={() => setMode('login')}>
          Entrar
        </button>
        <button type="button" role="tab" aria-selected={mode === 'register'} onClick={() => setMode('register')}>
          Criar conta
        </button>
      </div>
      {mode === 'register' && (
        <label>
          Nome
          <input value={name} onChange={(e) => setName(e.target.value)} required maxLength={100} autoComplete="name" />
        </label>
      )}
      <label>
        Email
        <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoComplete="email" />
      </label>
      <label>
        Palavra-passe
        <input
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          required
          minLength={8}
          maxLength={72}
          autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
        />
      </label>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <button type="submit" className="primary" disabled={busy}>
        {busy ? 'A processar…' : mode === 'login' ? 'Entrar' : 'Criar conta e entrar'}
      </button>
    </form>
  )
}
