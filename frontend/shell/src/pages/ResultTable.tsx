/** Tabela genérica para resultados SPARQL (linhas com variáveis diferentes por consulta). */
export default function ResultTable({ vars, rows }: { vars: string[]; rows: Record<string, unknown>[] }) {
  if (rows.length === 0) return <p className="muted">Sem resultados.</p>
  const cols = vars.length > 0 ? vars : Object.keys(rows[0])
  return (
    <div className="scroll">
      <table>
        <thead>
          <tr>
            {cols.map((c) => (
              <th key={c}>{c}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i}>
              {cols.map((c) => (
                <td key={c}>{r[c] === undefined ? '' : String(r[c])}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
