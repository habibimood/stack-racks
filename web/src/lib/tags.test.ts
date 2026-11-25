import {
  bulkSummary,
  CASH_COLOR,
  cleanTagName,
  matchesTag,
  parseTagFilter,
  tagChange,
  tagReportSlices,
  type TagReport,
} from './tags'
import type { Transaction } from './transactions'

const vegas = { id: 2, name: 'Vegas' }

function txn(id: number, over: Partial<Transaction> = {}): Transaction {
  return {
    id, account_id: 1, date: '2026-11-01', authorized_date: null, amount_cents: -100, name: `T${id}`,
    description: '', merchant_name: null, merchant_logo_url: null, display_name: null, category: null,
    category_source: null, category_overridden: false, rule_id: null, bank_category: null,
    plaid_category_detailed: null, notes: null, hidden: false, tag: null, pending: false, flow: 'spending',
    transfer_match_id: null, removed: false, removed_at: null, source: 'plaid', created_at: '', updated_at: '',
    ...over,
  }
}

describe('tagChange', () => {
  it('sends nothing when the tag is unchanged, ignoring case and spaces', () => {
    expect(tagChange(null, '')).toBeNull()
    expect(tagChange(null, '   ')).toBeNull()
    expect(tagChange(vegas, 'vegas')).toBeNull()
    expect(tagChange(vegas, '  Vegas ')).toBeNull()
  })
  it('removes the tag when cleared', () => {
    expect(tagChange(vegas, '')).toEqual({ tag_id: null })
  })
  it('sends a cleaned name otherwise', () => {
    expect(tagChange(null, ' New   York ')).toEqual({ tag_name: 'New York' })
    expect(tagChange(vegas, 'Reno')).toEqual({ tag_name: 'Reno' })
  })
})

describe('tag filter', () => {
  it('parses', () => {
    expect(parseTagFilter(null)).toBeNull()
    expect(parseTagFilter('none')).toBe('none')
    expect(parseTagFilter('7')).toBe(7)
    expect(parseTagFilter('0')).toBeNull()
    expect(parseTagFilter('x')).toBeNull()
  })
  it('matches', () => {
    const tagged = txn(1, { tag: vegas })
    const plain = txn(2)
    expect([tagged, plain].filter((t) => matchesTag(t, null))).toHaveLength(2)
    expect([tagged, plain].filter((t) => matchesTag(t, 'none'))).toEqual([plain])
    expect([tagged, plain].filter((t) => matchesTag(t, 2))).toEqual([tagged])
    expect([tagged, plain].filter((t) => matchesTag(t, 3))).toEqual([])
  })
  it('cleans names like the server', () => {
    expect(cleanTagName('  a   b  ')).toBe('a b')
  })
})

describe('tagReportSlices', () => {
  const accounts = [
    { id: 1, name: 'Checking', color: '#111111' },
    { id: 3, name: 'Card', color: '#333333' },
  ]
  const report = (over: Partial<TagReport>): TagReport => ({
    tag: { id: 2, name: 'Vegas', transaction_count: 3, cash_entry_count: 1, created_at: '', updated_at: '' },
    include_cash: true, spending_cents: 8000, cash_cents: 2000, total_cents: 10000,
    accounts: [
      { account_id: 3, spending_cents: 6000 },
      { account_id: 1, spending_cents: 2000 },
    ],
    transactions: [], cash_entries: [], ...over,
  })

  it('adds a cash slice and shares the total', () => {
    const slices = tagReportSlices(report({}), accounts)
    expect(slices.map((s) => [s.key, s.name, s.color, s.amountCents, s.share])).toEqual([
      ['3', 'Card', '#333333', 6000, 0.6],
      ['1', 'Checking', '#111111', 2000, 0.2],
      ['cash', 'Cash', CASH_COLOR, 2000, 0.2],
    ])
  })
  it('leaves cash out when not included or zero, and keeps refunds-only accounts at share 0', () => {
    const slices = tagReportSlices(
      report({ include_cash: false, accounts: [{ account_id: 1, spending_cents: 5000 }, { account_id: 3, spending_cents: -500 }] }),
      accounts,
    )
    expect(slices.map((s) => [s.key, s.share])).toEqual([
      ['1', 1],
      ['3', 0],
    ])
    expect(tagReportSlices(report({ cash_cents: 0 }), accounts).some((s) => s.key === 'cash')).toBe(false)
  })
})

describe('bulkSummary', () => {
  const food = { id: 8, name: 'Food', kind: 'expense', plaid_primary: null, custom: false, default_name: null, color: '#000000', budget_group: 'wants', icon: 'category' } as const
  const list = [txn(1, { category: food }), txn(2, { tag: vegas }), txn(3, { tag: { id: 9, name: 'Work' } })]

  it('says how many change category', () => {
    expect(bulkSummary(list, { kind: 'category', categoryId: 8, name: 'Food' })).toBe(
      'Put 3 transactions in Food? 2 transactions will change; the rest are already there.',
    )
    expect(bulkSummary(list, { kind: 'category', categoryId: 5, name: 'Travel' })).toBe('Put 3 transactions in Travel?')
  })
  it('warns about replaced tags and describes removing', () => {
    expect(bulkSummary(list, { kind: 'tag', name: 'vegas' })).toBe(
      'Tag 3 transactions “vegas”? 1 transaction will lose another tag.',
    )
    expect(bulkSummary(list, { kind: 'tag', name: '' })).toBe('Remove the tag from 3 transactions? 2 transactions have one.')
  })
  it('explains hiding', () => {
    expect(bulkSummary([list[0]], { kind: 'hide' })).toBe(
      "Hide 1 transaction? Hidden transactions don't count in reports or budgets.",
    )
  })
})
