const eur = new Intl.NumberFormat('pt-PT', { style: 'currency', currency: 'EUR' })
export const formatEur = (n: number) => eur.format(n)
export const formatCents = (c: number) => eur.format(c / 100)
export const formatDate = (iso: string) => new Date(iso).toLocaleString('pt-PT')
export const shortId = (id: string) => id.slice(0, 8)

/** Fornecedores distintos de uma encomenda, por ordem. */
export function suppliersOf(lines: { supplier: string }[]): string[] {
  return [...new Set(lines.map((l) => l.supplier))].sort()
}
