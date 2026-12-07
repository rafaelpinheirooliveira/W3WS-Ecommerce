import type { Api } from './types'

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

/**
 * Cliente HTTP do gateway. Junta o token a cada pedido e, se o gateway responder 401 a um pedido
 * autenticado (token caducado), avisa o shell para terminar a sessão.
 */
export function createApi(getToken: () => string | null, onUnauthorized: () => void): Api {
  async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const headers: Record<string, string> = {}
    const token = getToken()
    if (token) headers.Authorization = `Bearer ${token}`
    if (body !== undefined) headers['Content-Type'] = 'application/json'

    const res = await fetch(path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    const text = await res.text()
    let data: unknown = null
    try {
      data = text ? JSON.parse(text) : null
    } catch {
      /* resposta que não é JSON: fica null */
    }
    if (res.status === 401 && token) onUnauthorized()
    if (!res.ok) {
      const msg = (data as { error?: string } | null)?.error
      throw new ApiError(res.status, msg ?? `Erro ${res.status}`)
    }
    return data as T
  }
  return {
    get: <T,>(path: string) => request<T>('GET', path),
    post: <T,>(path: string, body?: unknown) => request<T>('POST', path, body),
  }
}
