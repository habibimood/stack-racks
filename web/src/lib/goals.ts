import type { Schemas } from '@/api/client'
import { centsToInput, formatCents, parseDollars } from '@/lib/money'
import { formatMonth } from '@/lib/month'

export type Goals = Schemas['Goals']
export type Goal = Schemas['Goal']
export type SavingsFlow = Schemas['SavingsFlow']

export const MAX_GOAL_CENTS = 1_000_000_000

/** How full a goal is, 0-100. */
export function goalPercent(g: Goal): number {
  return g.target_cents > 0 ? Math.min(100, Math.round((g.saved_cents / g.target_cents) * 100)) : 0
}

export type Pace = { tone: 'good' | 'bad' | 'neutral'; text: string }

/** One line on an open goal's pace, from the server's projection. */
export function paceOf(g: Goal): Pace {
  const by = g.target_month ? formatMonth(g.target_month) : null
  const reached = g.projected_month ? formatMonth(g.projected_month) : null
  if (by && g.monthly_needed_cents !== null) {
    const need = `${formatCents(g.monthly_needed_cents)} a month to reach it by ${by}`
    if (g.on_track) return { tone: 'good', text: `On track for ${reached}. Needs ${need}.` }
    if (reached) return { tone: 'bad', text: `Behind: at your pace, reached ${reached}. Needs ${need}.` }
    return { tone: 'bad', text: `No recent contributions. Needs ${need}.` }
  }
  if (reached) return { tone: 'neutral', text: `At your pace, reached ${reached}.` }
  return { tone: 'neutral', text: 'No recent contributions to project from.' }
}

/** The goal form's fields, as typed. */
export interface GoalDraft {
  name: string
  amount: string
  month: string // YYYY-MM or ''
}

export const draftOf = (g?: Goal): GoalDraft => ({
  name: g?.name ?? '',
  amount: g ? centsToInput(g.target_cents) : '',
  month: g?.target_month ?? '',
})

/** The request body for a draft, or the first problem with it. */
export function goalInput(d: GoalDraft): { body: Schemas['GoalInput'] } | { error: string } {
  const name = d.name.trim()
  if (!name) return { error: 'Give the goal a name.' }
  if (name.length > 100) return { error: 'Keep the name to 100 characters.' }
  const cents = parseDollars(d.amount)
  if (cents === null || cents <= 0 || cents > MAX_GOAL_CENTS) {
    return { error: 'Enter a target like 5000 or 4999.99 (up to $10,000,000).' }
  }
  return { body: { name, target_cents: cents, target_month: d.month || null } }
}

/** Moves the goal at index `from` by `delta` places, as the new id order. */
export function moved(goals: Goal[], from: number, delta: number): number[] {
  const ids = goals.map((g) => g.id)
  const to = from + delta
  if (to < 0 || to >= ids.length) return ids
  ;[ids[from], ids[to]] = [ids[to], ids[from]]
  return ids
}

/** The month's flow from the summary's history (null outside the last 12 months). */
export const flowFor = (goals: Goals, month: string): SavingsFlow | null =>
  goals.history.find((f) => f.month === month) ?? null
