import { describe, expect, it } from 'vitest'

import { accountSlices, incomeSplit, otherSpending, usedPercent } from './budget-charts'
import type { CategoryBudget } from './budgets'

const totals = (income: number, spending: number) => ({
  income_cents: income,
  spending_cents: spending,
  net_savings_cents: income - spending,
  sent_to_people_cents: 0,
  received_from_people_cents: 0,
  net_cash_flow_cents: income - spending,
})

const acct = (id: number, spending: number) => ({
  account_id: id,
  name: `A${id}`,
  type: 'checking' as const,
  color: '#3b82f6',
  spending_cents: spending,
  income_cents: 0,
})

describe('accountSlices', () => {
  it('shares spending by account, largest first, skipping accounts with none', () => {
    const s = accountSlices([acct(1, 4100), acct(2, 0), acct(3, 5900)])
    expect(s.map((x) => [x.key, x.share])).toEqual([
      ['3', 0.59],
      ['1', 0.41],
    ])
  })

  it('cannot draw an account whose refunds outweigh its spending', () => {
    const s = accountSlices([acct(1, 1000), acct(2, -500)])
    expect(s.map((x) => [x.key, x.share])).toEqual([
      ['1', 1],
      ['2', 0],
    ])
  })
})

describe('incomeSplit', () => {
  it('splits income into spent and saved', () => {
    const s = incomeSplit(totals(800000, 300000))
    expect(s.savedCents).toBe(500000)
    expect(s.rate).toBe(0.625)
    expect(s.slices.map((x) => [x.name, x.share])).toEqual([
      ['Spent', 0.375],
      ['Saved', 0.625],
    ])
  })

  it('is all spending when spending outran income', () => {
    const s = incomeSplit(totals(100000, 150000))
    expect(s.savedCents).toBe(-50000)
    expect(s.rate).toBe(-0.5)
    expect(s.slices.map((x) => [x.name, x.share])).toEqual([['Spent', 1]])
  })

  it('has nothing to split without income', () => {
    const s = incomeSplit(totals(0, 5000))
    expect(s.rate).toBeNull()
    expect(s.slices).toEqual([])
  })
})

const row = (o: Partial<CategoryBudget>) =>
  ({
    category: { id: 1, name: 'X', color: '#000000', kind: 'expense', plaid_primary: null, custom: false, default_name: null, budget_group: 'wants', icon: 'category' },
    default_cents: null,
    override_cents: null,
    budgeted_cents: null,
    spent_cents: 0,
    remaining_cents: null,
    projected_cents: 0,
    alert: 'none',
    transaction_count: 0,
    ...o,
  }) as CategoryBudget

describe('otherSpending', () => {
  const cat = (id: number, name: string, kind: 'expense' | 'transfer' = 'expense') => ({
    id, name, color: '#000000', kind, plaid_primary: null, custom: false, default_name: null, budget_group: 'wants' as const, icon: 'category',
  })
  const dining = cat(8, 'Food & Drink')
  const travel = cat(16, 'Travel')
  const transferOut = cat(14, 'Transfer Out', 'transfer')
  const spend = (category: ReturnType<typeof cat> | null, amount: number) => ({
    category, amount_cents: amount, transaction_count: 1,
  })

  it('lists spending outside the budgeted categories, largest first', () => {
    const lines = otherSpending(
      [spend(dining, 9000), spend(travel, 2000), spend(transferOut, 6000), spend(null, 500), spend(cat(9, 'Medical'), 0)],
      [row({ category: dining, budgeted_cents: 10000 }), row({ category: travel })],
    )
    expect(lines.map((l) => [l.slice.name, l.slice.amountCents, l.budgetRow?.category.id ?? null])).toEqual([
      ['Transfer Out', 6000, null], // money sent to a person: spending, but not budgetable
      ['Travel', 2000, 16],
      ['Uncategorized', 500, null],
    ])
  })
})

describe('usedPercent', () => {
  it('rounds down so the badge never overstates', () => {
    expect(usedPercent(row({ budgeted_cents: 10000, spent_cents: 7999 }))).toBe(79)
    expect(usedPercent(row({ budgeted_cents: 10000, spent_cents: 14000 }))).toBe(140)
    expect(usedPercent(row({ budgeted_cents: 10000, spent_cents: -300 }))).toBe(0)
    expect(usedPercent(row({ budgeted_cents: null, spent_cents: 100 }))).toBeNull()
    expect(usedPercent(row({ budgeted_cents: 0, spent_cents: 100 }))).toBeNull()
  })
})
