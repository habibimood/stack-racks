import type { Schemas } from '@/api/client'
import type { Slice } from '@/lib/report-chart'
import type { Transaction } from '@/lib/transactions'

// Tags: one optional label per transaction (CLAUDE.md, owner 2026-11-25). The
// server does the report math; this only shapes what the page shows and sends.

export type Tag = Schemas['Tag']
export type TagRef = Schemas['TagRef']
export type TagReport = Schemas['TagReport']
export type CashEntry = Schemas['CashEntry']

export const TAG_NAME_MAX = 50

/** Spaces collapsed, as the server stores names. */
export function cleanTagName(name: string): string {
  return name.trim().split(/\s+/).filter(Boolean).join(' ')
}

/**
 * What to send for a typed tag: null when it's unchanged, `{ tag_id: null }`
 * to remove the tag, else `{ tag_name }` (the server reuses a tag with that
 * name, ignoring case, or creates one).
 */
export function tagChange(
  current: TagRef | null | undefined,
  typed: string,
): { tag_id: null } | { tag_name: string } | null {
  const name = cleanTagName(typed)
  if (name === '') return current ? { tag_id: null } : null
  if (current && current.name.toLowerCase() === name.toLowerCase()) return null
  return { tag_name: name }
}

/** Filter for the transactions list: a tag id, 'none' for untagged, null for all. */
export type TagFilter = number | 'none' | null

export function parseTagFilter(s: string | null): TagFilter {
  if (s === 'none') return 'none'
  const n = Number(s)
  return s && Number.isInteger(n) && n > 0 ? n : null
}

export function matchesTag(t: Transaction, filter: TagFilter): boolean {
  if (filter === null) return true
  if (filter === 'none') return t.tag == null
  return t.tag?.id === filter
}

/** Cash's slice color in the tag report's account pie. */
export const CASH_COLOR = '#84cc16'

/**
 * The account pie: each account's spending plus a Cash slice when cash is
 * included. Only positive amounts can be drawn; the rest keep share 0.
 */
export function tagReportSlices(
  report: TagReport,
  accounts: { id: number; name: string; color: string }[],
): Slice[] {
  const byId = new Map(accounts.map((a) => [a.id, a]))
  const rows = report.accounts
    .filter((a) => a.spending_cents !== 0)
    .map((a) => ({
      key: String(a.account_id),
      name: byId.get(a.account_id)?.name ?? 'Account',
      color: byId.get(a.account_id)?.color ?? '#9ca3af',
      amountCents: a.spending_cents,
    }))
  if (report.include_cash && report.cash_cents > 0) {
    rows.push({ key: 'cash', name: 'Cash', color: CASH_COLOR, amountCents: report.cash_cents })
  }
  const drawable = rows.reduce((sum, r) => sum + Math.max(r.amountCents, 0), 0)
  return rows
    .map((r) => ({
      ...r,
      categoryId: null,
      transactionCount: 0,
      share: drawable > 0 && r.amountCents > 0 ? r.amountCents / drawable : 0,
    }))
    .sort((a, b) => b.amountCents - a.amountCents)
}

/** "1 transaction", "3 transactions". */
export function countLabel(n: number, one = 'transaction', many = `${one}s`): string {
  return `${n} ${n === 1 ? one : many}`
}

/** What a bulk change will do, for its confirmation. */
export function bulkSummary(
  selected: Transaction[],
  change: { kind: 'category'; categoryId: number; name: string } | { kind: 'tag'; name: string } | { kind: 'hide' },
): string {
  const n = countLabel(selected.length)
  switch (change.kind) {
    case 'category': {
      const other = selected.filter((t) => t.category?.id !== change.categoryId).length
      const moving = other === selected.length ? '' : ` ${countLabel(other)} will change; the rest are already there.`
      return `Put ${n} in ${change.name}?${moving}`
    }
    case 'tag': {
      if (change.name === '') {
        const tagged = selected.filter((t) => t.tag).length
        return `Remove the tag from ${n}?${tagged === selected.length ? '' : ` ${countLabel(tagged)} have one.`}`
      }
      const retag = selected.filter((t) => t.tag && t.tag.name.toLowerCase() !== change.name.toLowerCase()).length
      return `Tag ${n} “${change.name}”?${retag > 0 ? ` ${countLabel(retag)} will lose another tag.` : ''}`
    }
    case 'hide':
      return `Hide ${n}? Hidden transactions don't count in reports or budgets.`
  }
}
