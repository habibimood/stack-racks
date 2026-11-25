import {
  amountCents,
  budgetsToSave,
  currentAmounts,
  hasBudgets,
  incomeCents,
  initialIncome,
  isUnused,
  planTotals,
  suggestedAmounts,
  type Builder,
  type BuilderCategory,
} from './budget-builder'

const cat = (id: number, group: 'needs' | 'wants' | 'savings') => ({
  id, name: `C${id}`, color: '#000000', kind: 'expense' as const, plaid_primary: null, custom: false, default_name: null, budget_group: group, icon: 'category',
})
function row(id: number, group: 'needs' | 'wants' | 'savings', o: Partial<BuilderCategory> = {}): BuilderCategory {
  return {
    category: cat(id, group), current_budget_cents: null, last_month_cents: 0, average_3_cents: 0, average_6_cents: 0,
    transaction_count: 0, suggested_cents: null, ...o,
  }
}
function builder(o: Partial<Builder['income']> = {}, categories: BuilderCategory[] = []): Builder {
  return {
    month: '2026-11', history_months: 6, template: 'none', saved_template: null, income_cents: 0, targets: null,
    income: {
      planned_cents: null, last_month_cents: 410000, average_3_cents: 400000, average_6_cents: 390000,
      recurring_monthly_cents: 0, recurring_deposits: [], ...o,
    },
    categories,
  }
}
const deposit = (name: string, monthly: number) => ({
  name, cadence: 'biweekly' as const, occurrences: 6, typical_cents: monthly, monthly_cents: monthly, last_date: '2026-11-14',
})

describe('income', () => {
  it('starts like the server: planned, else recurring, else the 3-month average', () => {
    expect(initialIncome(builder({ planned_cents: 500000 }))).toMatchObject({ source: 'planned', custom: '5000.00' })
    const rec = builder({ recurring_monthly_cents: 433333, recurring_deposits: [deposit('Acme', 433333)] })
    expect(initialIncome(rec)).toMatchObject({ source: 'recurring', deposits: [true] })
    expect(initialIncome(builder())).toMatchObject({ source: 'average_3', custom: '' })
  })

  it('adds up the ticked deposits and parses typed income', () => {
    const b = builder({ recurring_deposits: [deposit('Acme', 433333), deposit('Gig', 50000)] })
    expect(incomeCents(b, { source: 'recurring', deposits: [true, true], custom: '' })).toBe(483333)
    expect(incomeCents(b, { source: 'recurring', deposits: [false, true], custom: '' })).toBe(50000)
    expect(incomeCents(b, { source: 'average_6', deposits: [], custom: '' })).toBe(390000)
    expect(incomeCents(b, { source: 'custom', deposits: [], custom: '4,500.5' })).toBe(450050)
    expect(incomeCents(b, { source: 'custom', deposits: [], custom: 'lots' })).toBeNull()
  })
})

describe('amounts', () => {
  it('reads blank as no budget and rejects bad amounts', () => {
    expect(amountCents('')).toBeNull()
    expect(amountCents('  ')).toBeNull()
    expect(amountCents('250')).toBe(25000)
    expect(amountCents('-5')).toBeUndefined()
    expect(amountCents('10000000.01')).toBeUndefined()
  })

  it('fills from suggestions and totals by group', () => {
    const cats = [
      row(1, 'needs', { suggested_cents: 150000 }),
      row(2, 'wants', { suggested_cents: 30000 }),
      row(3, 'wants'),
      row(4, 'savings', { suggested_cents: 50000 }),
    ]
    const a = suggestedAmounts(builder({}, cats))
    expect(a).toEqual({ 1: '1500.00', 2: '300.00', 3: '', 4: '500.00' })
    expect(planTotals(cats, { ...a, 3: 'x' })).toEqual({
      groups: { needs: 150000, wants: 30000, savings: 50000 },
      budgetedCents: 230000,
      invalid: [3],
    })
  })
})

it('reads the budgets as they stand for editing', () => {
  const cats = [row(1, 'needs', { current_budget_cents: 150000, suggested_cents: 99 }), row(2, 'wants', { current_budget_cents: 0 }), row(3, 'wants')]
  expect(currentAmounts(builder({}, cats))).toEqual({ 1: '1500.00', 2: '0.00', 3: '' })
  expect(hasBudgets(builder({}, cats))).toBe(true)
  expect(hasBudgets(builder({}, [row(3, 'wants')]))).toBe(false)
})

describe('budgetsToSave', () => {
  const cats = [
    row(1, 'needs', { current_budget_cents: 150000 }), // unchanged
    row(2, 'wants', { current_budget_cents: 30000 }), // cleared
    row(3, 'wants'), // new
    row(4, 'savings'), // still blank
  ]
  const amounts = { 1: '1500', 2: '', 3: '75', 4: '' }

  it('sends only changes from this month on', () => {
    expect(budgetsToSave(cats, amounts, 'this_month')).toEqual([
      { category_id: 2, amount_cents: null },
      { category_id: 3, amount_cents: 7500 },
    ])
  })

  it('rewrites every budgeted category for all months', () => {
    expect(budgetsToSave(cats, amounts, 'all_months')).toEqual([
      { category_id: 1, amount_cents: 150000 },
      { category_id: 2, amount_cents: null },
      { category_id: 3, amount_cents: 7500 },
    ])
  })
})

it('calls a category unused only with no spending, budget, or amount', () => {
  expect(isUnused(row(1, 'wants'), '')).toBe(true)
  expect(isUnused(row(1, 'wants', { transaction_count: 2 }), '')).toBe(false)
  expect(isUnused(row(1, 'wants', { current_budget_cents: 0 }), '')).toBe(false)
  expect(isUnused(row(1, 'wants'), '20')).toBe(false)
})
