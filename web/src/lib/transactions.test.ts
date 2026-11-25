import {
  detailedCategoryLabel,
  matchesCategory,
  matchesSearch,
  parseCategoryFilter,
  sortTransactions,
  type Transaction,
} from './transactions'

const food = { id: 8, name: 'Food & Drink', kind: 'expense', plaid_primary: 'FOOD_AND_DRINK', custom: false, default_name: 'Food & Drink', color: '#f59e0b', budget_group: 'wants', icon: 'restaurant' } as const

function txn(id: number, date: string, amount: number, over: Partial<Transaction> = {}): Transaction {
  return {
    id, account_id: 1, date, authorized_date: null, amount_cents: amount, name: `Txn ${id}`,
    description: `POS ${id}`, merchant_name: null, merchant_logo_url: null, display_name: null,
    category: food, category_source: 'bank', category_overridden: false, rule_id: null,
    bank_category: null, plaid_category_detailed: null, notes: null, hidden: false, tag: null, pending: false,
    flow: 'spending', transfer_match_id: null, removed: false, removed_at: null, source: 'plaid',
    created_at: '', updated_at: '', ...over,
  }
}

describe('sortTransactions', () => {
  const list = [
    txn(1, '2026-11-03', -4000),
    txn(2, '2026-11-20', -1000),
    txn(3, '2026-11-20', 250000), // paycheck
    txn(4, '2026-11-10', -9000),
    txn(5, '2026-11-15', 1500), // refund
  ]
  const ids = (l: Transaction[]) => l.map((t) => t.id)

  it('orders by date, ties by newest id', () => {
    expect(ids(sortTransactions(list, 'newest'))).toEqual([3, 2, 5, 4, 1])
    expect(ids(sortTransactions(list, 'oldest'))).toEqual([1, 4, 5, 2, 3])
  })

  it('orders by money out; money in costs least', () => {
    expect(ids(sortTransactions(list, 'cost-desc'))).toEqual([4, 1, 2, 5, 3])
    expect(ids(sortTransactions(list, 'cost-asc'))).toEqual([3, 5, 2, 1, 4])
  })

  it('does not reorder the input', () => {
    sortTransactions(list, 'cost-desc')
    expect(ids(list)).toEqual([1, 2, 3, 4, 5])
  })
})

describe('filters', () => {
  it('searches names, bank text, and notes, ignoring case', () => {
    const t = txn(1, '2026-11-03', -500, {
      merchant_name: 'Starbucks', description: 'SQ *STARBUCKS 0423', display_name: 'Coffee run', notes: 'with Sam',
    })
    for (const q of ['star', 'COFFEE', '0423', 'sam', '  bucks  ', '']) expect(matchesSearch(t, q)).toBe(true)
    expect(matchesSearch(t, 'chipotle')).toBe(false)
  })

  it('filters by category, uncategorized, or all', () => {
    const none = txn(2, '2026-11-03', -500, { category: null })
    expect(matchesCategory(txn(1, '2026-11-03', -500), 8)).toBe(true)
    expect(matchesCategory(txn(1, '2026-11-03', -500), 9)).toBe(false)
    expect(matchesCategory(none, 'none')).toBe(true)
    expect(matchesCategory(none, 8)).toBe(false)
    expect(matchesCategory(none, null)).toBe(true)
  })

  it('parses the category URL value', () => {
    expect(parseCategoryFilter('8')).toBe(8)
    expect(parseCategoryFilter('none')).toBe('none')
    for (const bad of [null, '', '0', '-3', '1.5', 'food']) expect(parseCategoryFilter(bad)).toBe(null)
  })

  it('labels Plaid detailed categories', () => {
    expect(detailedCategoryLabel('FOOD_AND_DRINK_COFFEE', 'FOOD_AND_DRINK')).toBe('Coffee')
    expect(detailedCategoryLabel('LOAN_PAYMENTS_CAR_PAYMENT', 'LOAN_PAYMENTS')).toBe('Car payment')
    expect(detailedCategoryLabel(null, 'X')).toBe(null)
  })
})
