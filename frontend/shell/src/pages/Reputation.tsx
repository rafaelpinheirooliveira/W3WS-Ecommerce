import { useEffect, useState } from 'react'
import type { Api } from '../types'

interface Status {
  chain: { chainId: number; contract: string; operator: string; canWrite: boolean }
  suppliers: string[]
  explorer: string
}
interface Summary {
  supplier: string
  ratingCount: number
  average: number
}
interface Ratings {
  total: number
  items: { index: number; score: number; timestamp: number; orderRef: string }[]
}

export default function Reputation({ api }: { api: Api }) {
  const [status, setStatus] = useState<Status | null>(null)
  const [data, setData] = useState<Record<string, { summary: Summary; ratings: Ratings }>>({})
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    async function load() {
      try {
        const st = await api.get<Status>('/api/v1/reputation/status')
        const entries = await Promise.all(
          st.suppliers.map(async (s) => {
            const [summary, ratings] = await Promise.all([
              api.get<Summary>(`/api/v1/reputation/suppliers/${s}`),
              api.get<Ratings>(`/api/v1/reputation/suppliers/${s}/ratings?limit=10`),
            ])
            return [s, { summary, ratings }] as const
          }),
        )
        if (!cancelled) {
          setStatus(st)
          setData(Object.fromEntries(entries))
        }
      } catch (e) {
        if (!cancelled) setError(e instanceof Error ? e.message : 'Erro inesperado')
      }
    }
    void load()
    return () => {
      cancelled = true
    }
  }, [api])

  return (
    <section>
      <h2>Reputação dos fornecedores (blockchain)</h2>
      <p className="muted">
        As avaliações estão num contrato na testnet Sepolia. O contrato não tem nenhuma função que as altere ou apague:
        o histórico só cresce e qualquer pessoa o pode verificar.
      </p>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {status && (
        <div className="card">
          <p>
            Rede <strong>{status.chain.chainId}</strong> (Sepolia) · contrato{' '}
            <a href={status.explorer} target="_blank" rel="noreferrer">
              <code>{status.chain.contract}</code>
            </a>
          </p>
          <p className="muted">Operador autorizado a registar: {status.chain.operator}</p>
        </div>
      )}
      {Object.entries(data).map(([s, { summary, ratings }]) => (
        <div className="card" key={s}>
          <h3>
            Fornecedor {s}{' '}
            <span className="stars" aria-label={`média ${summary.average.toFixed(2)} em 5`}>
              ★ {summary.ratingCount > 0 ? summary.average.toFixed(2) : '—'}
            </span>{' '}
            <small className="muted">({summary.ratingCount} avaliações)</small>
          </h3>
          {ratings.items.length === 0 ? (
            <p className="muted">Ainda sem avaliações.</p>
          ) : (
            <table>
              <thead>
                <tr>
                  <th>#</th>
                  <th>Nota</th>
                  <th>Data</th>
                  <th>Referência da encomenda (hash)</th>
                </tr>
              </thead>
              <tbody>
                {ratings.items.map((r) => (
                  <tr key={r.index}>
                    <td>{r.index}</td>
                    <td>{'★'.repeat(r.score)}</td>
                    <td>{new Date(r.timestamp * 1000).toLocaleString('pt-PT')}</td>
                    <td>
                      <code>{r.orderRef.slice(0, 18)}…</code>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      ))}
    </section>
  )
}
