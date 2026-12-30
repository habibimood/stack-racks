import {
  canBePayback,
  cashRoom,
  cashSummary,
  isCashLinePart,
  detailedCategoryLabel,
  isPaybackPart,
  paidBackSummary,
  paybackChange,
  paybackMode,
  paybackSummary,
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
    flow: 'spending', counted_cents: amount, paid_back_cents: 0, payback: null, cash_withdrawal: false, cash_lines_cents: 0, cash_line: null, transfer_match_id: null,
    removed: false, removed_at: null, source: 'plaid', created_at: '', updated_at: '', ...over,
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

describe('paybacks', () => {
  const money = txn(1, '2026-12-02', 30000, { flow: 'transfer_external', category: null })
  const forHotel = {
    ...money, flow: 'payback' as const, counted_cents: 0,
    payback: { for_transaction: { id: 5, name: 'Hilton', date: '2026-11-10', amount_cents: -90000 }, tag: false, applied_cents: 30000, parts: [] },
  }
  const forTag = { ...money, tag: { id: 3, name: 'Trip' }, flow: 'payback' as const, counted_cents: 0, payback: { for_transaction: null, tag: true, applied_cents: 30000, parts: [] } }

  it('is offered on money received from people only', () => {
    expect(canBePayback(money)).toBe(true)
    expect(canBePayback(forHotel)).toBe(true)
    expect(canBePayback(txn(2, '2026-12-02', -900))).toBe(false)
    expect(canBePayback(txn(3, '2026-12-02', 500000, { flow: 'income' }))).toBe(false)
    // A payback that no longer applies can still be ended.
    expect(canBePayback({ ...forHotel, flow: 'excluded' })).toBe(true)
  })

  it('sends only what changes', () => {
    expect(paybackChange(money, 'none', null)).toEqual({})
    expect(paybackChange(money, 'purchase', null)).toEqual({}) // nothing picked yet
    expect(paybackChange(money, 'purchase', 5)).toEqual({ payback_for_id: 5 })
    expect(paybackChange(forHotel, 'purchase', 5)).toEqual({})
    expect(paybackChange(forHotel, 'purchase', 6)).toEqual({ payback_for_id: 6 })
    expect(paybackChange(forHotel, 'none', 5)).toEqual({ payback_for_id: null })
    expect(paybackChange(forHotel, 'tag', 5)).toEqual({ payback_tag: true })
    expect(paybackChange(forTag, 'tag', null)).toEqual({})
    expect(paybackChange(forTag, 'none', null)).toEqual({ payback_tag: false })
    expect(paybackMode(forTag)).toBe('tag')
  })

  it('describes paybacks and paid back purchases', () => {
    expect(paybackSummary(money)).toBeNull()
    expect(paybackSummary(forHotel)).toBe('$300.00 of Hilton (Tue, Nov 10)')
    expect(paybackSummary({ ...forTag, counted_cents: 5000 })).toBe('$300.00 of the tag Trip · $50.00 kept as received')
    expect(paybackSummary({ ...forHotel, flow: 'transfer_external', payback: { ...forHotel.payback, applied_cents: 0 } })).toBe(
      'For Hilton (Tue, Nov 10) · not counted right now',
    )
    const hotel = txn(5, '2026-11-10', -90000, { paid_back_cents: 60000, counted_cents: -30000 })
    expect(paidBackSummary(hotel)).toBe('$900.00 · $600.00 paid back · your share $300.00')
    expect(paidBackSummary(txn(6, '2026-11-10', -900))).toBeNull()
  })

  it('tells tag payback parts apart from refunds', () => {
    expect(isPaybackPart({ ...forTag, flow: 'spending' })).toBe(true)
    expect(isPaybackPart(txn(7, '2026-11-10', 1500))).toBe(false)
  })
})

describe('cash lines', () => {
  it('sums up what a withdrawal accounts for and what room is left', () => {
    const atm = txn(7, '2026-11-28', -20000, { cash_withdrawal: true, cash_lines_cents: 14000, counted_cents: -6000 })
    expect(cashSummary(atm)).toBe('$200.00 · $140.00 accounted for · $60.00 left')
    expect(cashSummary(txn(8, '2026-11-28', -20000))).toBeNull()
    expect(cashRoom(atm, [6000, 8000])).toBe(6000)
    // Someone paid back $50 of it: only $150 can be cash spending.
    expect(cashRoom({ ...atm, paid_back_cents: 5000 }, [6000, 8000])).toBe(1000)
    // A purchase paid back in part still shows its own share.
    expect(paidBackSummary({ ...atm, paid_back_cents: 5000, counted_cents: -1000 })).toBe(
      '$200.00 · $50.00 paid back · your share $150.00',
    )
    expect(isCashLinePart(atm)).toBe(false)
    expect(isCashLinePart({ ...atm, cash_line: { entry_id: 1, description: 'Taxi', date: '2026-11-29' } })).toBe(true)
  })
})
