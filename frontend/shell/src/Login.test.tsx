import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import Login from './pages/Login'
import { useStore } from './store'
import type { Api } from './types'

beforeEach(() => useStore.setState({ session: null, cart: [], notice: null }))
afterEach(() => vi.unstubAllGlobals())

function fill(email: string, password: string) {
  fireEvent.change(screen.getByLabelText('Email'), { target: { value: email } })
  fireEvent.change(screen.getByLabelText('Palavra-passe'), { target: { value: password } })
}

describe('Login', () => {
  it('entra, pede o perfil com o token novo e guarda a sessão', async () => {
    const api = { post: vi.fn(async () => ({ access_token: 'jwt1' })), get: vi.fn() } as unknown as Api
    const f = vi.fn(async () => new Response(JSON.stringify({ id: 'u1', email: 'a@b.pt', name: 'Ana', role: 'buyer' })))
    vi.stubGlobal('fetch', f)
    render(<Login api={api} />)
    fill('a@b.pt', 'segredo123')
    fireEvent.submit(screen.getByRole('form', { name: 'Entrar' }))
    await waitFor(() => expect(useStore.getState().session?.user.name).toBe('Ana'))
    expect(useStore.getState().session?.token).toBe('jwt1')
    expect((f.mock.calls[0] as unknown as [string, RequestInit])[1].headers).toEqual({ Authorization: 'Bearer jwt1' })
  })

  it('mostra o erro do servidor sem criar sessão', async () => {
    const api = { post: vi.fn(async () => { throw new Error('credenciais inválidas') }), get: vi.fn() } as unknown as Api
    render(<Login api={api} />)
    fill('a@b.pt', 'errada1234')
    fireEvent.submit(screen.getByRole('form', { name: 'Entrar' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('credenciais inválidas')
    expect(useStore.getState().session).toBeNull()
  })

  it('no registo envia o nome, regista e só depois entra', async () => {
    const post = vi.fn(async (path: string, _body?: unknown) => (path.endsWith('login') ? { access_token: 'jwt2' } : { id: 'u2' }))
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ id: 'u2', email: 'n@b.pt', name: 'Nuno', role: 'buyer' }))))
    render(<Login api={{ post, get: vi.fn() } as unknown as Api} />)
    fireEvent.click(screen.getByRole('tab', { name: 'Criar conta' }))
    fireEvent.change(screen.getByLabelText('Nome'), { target: { value: 'Nuno' } })
    fill('n@b.pt', 'segredo123')
    fireEvent.submit(screen.getByRole('form', { name: 'Criar conta' }))
    await waitFor(() => expect(useStore.getState().session?.user.name).toBe('Nuno'))
    expect(post.mock.calls.map((c) => c[0])).toEqual(['/api/v1/auth/register', '/api/v1/auth/login'])
    expect(post.mock.calls[0][1]).toEqual({ email: 'n@b.pt', password: 'segredo123', name: 'Nuno' })
  })
})
