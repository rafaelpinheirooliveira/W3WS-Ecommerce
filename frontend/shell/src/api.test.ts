import { ApiError, createApi } from './api'

function mockFetch(status: number, body: unknown) {
  const fn = vi.fn(async () => new Response(typeof body === 'string' ? body : JSON.stringify(body), { status }))
  vi.stubGlobal('fetch', fn)
  return fn
}

afterEach(() => vi.unstubAllGlobals())

describe('createApi', () => {
  it('junta o token a cada pedido', async () => {
    const f = mockFetch(200, { ok: true })
    const api = createApi(() => 'tok', () => undefined)
    await api.get('/api/v1/x')
    const init = (f.mock.calls[0] as unknown as [string, RequestInit])[1]
    expect((init.headers as Record<string, string>).Authorization).toBe('Bearer tok')
  })

  it('não envia Authorization sem sessão e envia JSON nos POST', async () => {
    const f = mockFetch(201, { id: '1' })
    const api = createApi(() => null, () => undefined)
    await api.post('/api/v1/auth/login', { a: 1 })
    const init = (f.mock.calls[0] as unknown as [string, RequestInit])[1]
    expect((init.headers as Record<string, string>).Authorization).toBeUndefined()
    expect((init.headers as Record<string, string>)['Content-Type']).toBe('application/json')
    expect(init.body).toBe('{"a":1}')
  })

  it('transforma erros da API em ApiError com a mensagem do servidor', async () => {
    mockFetch(409, { error: 'esta encomenda já avaliou este fornecedor' })
    const api = createApi(() => 'tok', () => undefined)
    await expect(api.post('/x')).rejects.toMatchObject({ status: 409, message: 'esta encomenda já avaliou este fornecedor' })
    await expect(api.post('/x')).rejects.toBeInstanceOf(ApiError)
  })

  it('termina a sessão quando um pedido autenticado recebe 401, mas não no login falhado', async () => {
    const out = vi.fn()
    mockFetch(401, { error: 'token inválido ou em falta' })
    await expect(createApi(() => 'tok', out).get('/api/v1/me')).rejects.toThrow()
    expect(out).toHaveBeenCalledTimes(1)

    const out2 = vi.fn()
    mockFetch(401, { error: 'credenciais inválidas' })
    await expect(createApi(() => null, out2).post('/api/v1/auth/login', {})).rejects.toThrow('credenciais inválidas')
    expect(out2).not.toHaveBeenCalled()
  })

  it('aguenta respostas que não são JSON', async () => {
    mockFetch(502, '<html>Bad Gateway</html>')
    await expect(createApi(() => null, () => undefined).get('/x')).rejects.toMatchObject({ status: 502, message: 'Erro 502' })
  })
})
