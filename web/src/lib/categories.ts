import type { Schemas } from '@/api/client'

type Category = Schemas['Category']
type Kind = Schemas['CategoryKind']

export const KIND_LABELS: Record<Kind, string> = {
  expense: 'Expenses',
  income: 'Income',
  transfer: 'Transfers',
}

/** Categories grouped for a picker: expenses, income, transfers, each A–Z. */
export function groupByKind(categories: Category[]): [Kind, Category[]][] {
  const order: Kind[] = ['expense', 'income', 'transfer']
  return order
    .map((kind): [Kind, Category[]] => [
      kind,
      categories.filter((c) => c.kind === kind).sort((a, b) => a.name.localeCompare(b.name)),
    ])
    .filter(([, list]) => list.length > 0)
}
