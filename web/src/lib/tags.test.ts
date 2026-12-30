import { UNCATEGORIZED_COLOR } from '@/lib/report-chart'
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
    counted_cents: -100, paid_back_cents: 0, payback: null, cash_withdrawal: false, cash_lines_cents: 0, cash_line: null, transfer_match_id: null, removed: false, removed_at: null, source: 'plaid', created_at: '', updated_at: '',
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
  const cat = (id: number, name: string, color: string) =>
    ({ id, name, kind: 'expense', plaid_primary: null, custom: false, default_name: null, color, budget_group: 'wants', icon: 'flight' }) as const
  const report = (over: Partial<TagReport>): TagReport => ({
    tag: { id: 2, name: 'Vegas', transaction_count: 3, cash_entry_count: 1, created_at: '', updated_at: '' },
    include_cash: true, spending_cents: 8000, cash_cents: 2000, total_cents: 10000,
    categories: [
      { category: cat(4, 'Travel', '#333333'), amount_cents: 6000, transaction_count: 2 },
      { category: null, amount_cents: 2000, transaction_count: 1 },
    ],
    transactions: [],
    cash_entries: [{ id: 1, tag_id: 2, withdrawal_id: null, category: null, date: '2026-11-04', amount_cents: 2000, applied_cents: 0, description: 'Taxi', notes: null, created_at: '', updated_at: '' }],
    ...over,
  })

  it('draws categories like the monthly pie and adds a cash slice', () => {
    const slices = tagReportSlices(report({}))
    expect(slices.map((s) => [s.key, s.name, s.color, s.amountCents, s.share])).toEqual([
      ['4', 'Travel', '#333333', 6000, 0.6],
      ['uncategorized', 'Uncategorized', UNCATEGORIZED_COLOR, 2000, 0.2],
      ['cash', 'Cash', CASH_COLOR, 2000, 0.2],
    ])
    expect(slices[0].icon).toBe('flight')
    expect(slices[2].countText).toBe('1 cash entry')
  })
  it('leaves cash out when not included or zero, and keeps refund-only categories at share 0', () => {
    const slices = tagReportSlices(
      report({
        include_cash: false,
        categories: [
          { category: cat(4, 'Travel', '#333333'), amount_cents: 5000, transaction_count: 1 },
          { category: cat(5, 'Shops', '#555555'), amount_cents: -500, transaction_count: 1 },
          { category: cat(6, 'Gas', '#666666'), amount_cents: 0, transaction_count: 2 },
        ],
      }),
    )
    expect(slices.map((s) => [s.key, s.share])).toEqual([
      ['4', 1],
      ['5', 0],
    ])
    expect(tagReportSlices(report({ cash_cents: 0 })).some((s) => s.key === 'cash')).toBe(false)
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
