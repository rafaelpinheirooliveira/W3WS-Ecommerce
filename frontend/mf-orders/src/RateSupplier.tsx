import { useEffect, useRef, useState } from 'react'
import type { Api, TxInfo } from './types'

interface Props {
  api: Api
  orderId: string
  supplier: string
  pollMs?: number
}

type Phase =
  | { kind: 'idle' }
  | { kind: 'sending' }
  | { kind: 'pending'; txHash: string; explorer: string }
  | { kind: 'done'; txHash: string; explorer: string }
  | { kind: 'failed'; message: string }

/**
 * Avalia um fornecedor de uma encomenda entregue. O pedido vai para o serviço reputation, que
 * verifica a encomenda e regista a nota num contrato na Sepolia. A transação demora ~12 s a
 * ser incluída num bloco, por isso consultamos o estado até ficar confirmada.
 */
export default function RateSupplier({ api, orderId, supplier, pollMs = 4000 }: Props) {
  const [score, setScore] = useState(5)
  const [phase, setPhase] = useState<Phase>({ kind: 'idle' })
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)

  useEffect(() => () => clearTimeout(timer.current), [])

  function poll(txHash: string, explorer: string, attemptsLeft: number) {
    timer.current = setTimeout(async () => {
      try {
        const tx = await api.get<TxInfo>(`/api/v1/reputation/transactions/${txHash}`)
        if (tx.status === 'success') return setPhase({ kind: 'done', txHash, explorer })
        if (tx.status === 'failed') return setPhase({ kind: 'failed', message: 'A transação foi recusada pela blockchain.' })
      } catch {
        /* falha de rede momentânea: tenta outra vez */
      }
      if (attemptsLeft > 1) poll(txHash, explorer, attemptsLeft - 1)
      else setPhase({ kind: 'failed', message: 'A confirmação está a demorar; verifica no explorador de blocos.' })
    }, pollMs)
  }

  async function submit() {
    setPhase({ kind: 'sending' })
    try {
      const r = await api.post<{ txHash: string; explorer: string }>('/api/v1/reputation/ratings', { supplier, orderId, score })
      setPhase({ kind: 'pending', txHash: r.txHash, explorer: r.explorer })
      poll(r.txHash, r.explorer, 45)
    } catch (e) {
      setPhase({ kind: 'failed', message: e instanceof Error ? e.message : 'Erro inesperado' })
    }
  }

  if (phase.kind === 'done' || phase.kind === 'pending') {
    return (
      <span className={phase.kind === 'done' ? 'ok' : 'muted'} role="status">
        {phase.kind === 'done' ? 'Avaliação registada na blockchain' : 'A registar na blockchain…'}{' '}
        <a href={phase.explorer} target="_blank" rel="noreferrer">
          ver transação
        </a>
      </span>
    )
  }
  return (
    <span className="actions">
      <label className="inline">
        Fornecedor {supplier}
        <select value={score} onChange={(e) => setScore(Number(e.target.value))} aria-label={`Nota para o fornecedor ${supplier}`}>
          {[5, 4, 3, 2, 1].map((n) => (
            <option key={n} value={n}>
              {'★'.repeat(n)} ({n})
            </option>
          ))}
        </select>
      </label>
      <button onClick={submit} disabled={phase.kind === 'sending'}>
        {phase.kind === 'sending' ? 'A enviar…' : 'Avaliar'}
      </button>
      {phase.kind === 'failed' && (
        <span className="error" role="alert">
          {phase.message}
        </span>
      )}
    </span>
  )
}
