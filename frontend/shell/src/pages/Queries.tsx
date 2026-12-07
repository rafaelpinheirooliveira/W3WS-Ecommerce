import { useEffect, useState } from 'react'
import type { Api } from '../types'
import ResultTable from './ResultTable'

interface QueryInfo {
  id: string
  title: string
  description: string
}
interface QueryResult {
  id?: string
  query?: string
  question?: string
  vars: string[]
  rows: Record<string, unknown>[]
  count: number
}

const SAMPLE = `PREFIX : <https://example.org/marketplace#>
SELECT ?produto ?preco WHERE {
  ?o :forProduct ?p ; :priceExclVat ?preco .
  ?p :productName ?produto .
} ORDER BY ?preco LIMIT 5`

export default function Queries({ api, isAdmin }: { api: Api; isAdmin: boolean }) {
  const [list, setList] = useState<QueryInfo[]>([])
  const [selected, setSelected] = useState('')
  const [result, setResult] = useState<QueryResult | null>(null)
  const [free, setFree] = useState(SAMPLE)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api
      .get<{ queries: QueryInfo[] }>('/api/v1/semantic/queries')
      .then((r) => {
        setList(r.queries)
        if (r.queries.length > 0) setSelected(r.queries[0].id)
      })
      .catch((e: Error) => setError(e.message))
  }, [api])

  async function run(fn: () => Promise<QueryResult>) {
    setBusy(true)
    setError(null)
    try {
      setResult(await fn())
    } catch (e) {
      setResult(null)
      setError(e instanceof Error ? e.message : 'Erro inesperado')
    } finally {
      setBusy(false)
    }
  }

  const current = list.find((q) => q.id === selected)
  return (
    <section>
      <h2>Consultas SPARQL</h2>
      <p className="muted">Perguntas sobre o catálogo respondidas pelos dados semânticos (RDF no Apache Jena Fuseki).</p>

      <div className="card">
        <label>
          Consulta predefinida
          <select value={selected} onChange={(e) => setSelected(e.target.value)}>
            {list.map((q) => (
              <option key={q.id} value={q.id}>
                {q.id}: {q.title}
              </option>
            ))}
          </select>
        </label>
        {current && <p>{current.description}</p>}
        <button className="primary" disabled={busy || !selected} onClick={() => run(() => api.get<QueryResult>(`/api/v1/semantic/queries/${selected}`))}>
          Executar
        </button>
      </div>

      {isAdmin && (
        <div className="card">
          <h3>Consulta livre (administrador)</h3>
          <p className="muted">Só SELECT e ASK. SERVICE, FROM e operações de escrita são recusados.</p>
          <textarea rows={8} value={free} onChange={(e) => setFree(e.target.value)} spellCheck={false} aria-label="Consulta SPARQL" />
          <button className="primary" disabled={busy} onClick={() => run(() => api.post<QueryResult>('/api/v1/semantic/sparql', { query: free }))}>
            Executar consulta livre
          </button>
        </div>
      )}

      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {result && (
        <div className="card">
          <h3>Resultado ({result.count} linhas)</h3>
          <ResultTable vars={result.vars} rows={result.rows} />
          {result.query && (
            <details>
              <summary>Ver a consulta</summary>
              <pre>{result.query}</pre>
            </details>
          )}
        </div>
      )}
    </section>
  )
}
