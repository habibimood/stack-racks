import { PartyPopper, Pencil, PiggyBank, Plus, TrendingUp, TriangleAlert } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router'

import { useBudgetHistory, useMonthBudget } from '@/api/queries'
import { BudgetDialog } from '@/components/budgets/budget-dialog'
import { BudgetHistoryChart } from '@/components/budgets/budget-history-chart'
import { MonthPicker } from '@/components/reports/month-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  barPercent,
  projectionText,
  splitBudgeted,
  summarize,
  type CategoryBudget,
  type MonthBudget,
} from '@/lib/budgets'
import { formatCents } from '@/lib/money'
import { currentMonth, formatMonth, isMonth } from '@/lib/month'
import { cn } from '@/lib/utils'

export function BudgetsPage() {
  const [params, setParams] = useSearchParams()
  const today = currentMonth()
  const raw = params.get('month')
  // Budgets can be planned ahead, but the picker stops at this month like the
  // other pages; a bookmarked future month still opens.
  const month = isMonth(raw) ? raw : today
  const setMonth = (m: string) =>
    setParams(
      (p) => {
        p.set('month', m)
        return p
      },
      { replace: true },
    )

  const budget = useMonthBudget(month)
  const [editing, setEditing] = useState<CategoryBudget | null>(null)

  return (
    <div className="space-y-6">
      <MonthPicker month={month} onChange={setMonth} />

      {budget.isPending ? (
        <LoadingState rows={6} />
      ) : budget.error ? (
        <ErrorState error={budget.error} onRetry={() => budget.refetch()} />
      ) : (
        <>
          <SummaryBanner b={budget.data} />
          <CategoryCards b={budget.data} onEdit={setEditing} />
          <BudgetDialog
            row={editing}
            month={month}
            status={budget.data.period.status}
            onOpenChange={(open) => !open && setEditing(null)}
          />
        </>
      )}

      <HistoryCard month={month} today={today} onSelect={setMonth} />
    </div>
  )
}

function SummaryBanner({ b }: { b: MonthBudget }) {
  const s = summarize(b)
  if (!s) {
    return (
      <EmptyState icon={PiggyBank} title={`No budgets for ${formatMonth(b.month)}`}>
        Set a budget on any category below to see how your spending compares.
      </EmptyState>
    )
  }
  const over = s.tone === 'over'
  const past = b.period.status === 'past'
  const projection = projectionText(b)
  const Icon = over ? TriangleAlert : past ? PartyPopper : TrendingUp
  return (
    <section
      aria-label="Budget summary"
      className={cn(
        'flex gap-3 rounded-xl border p-4',
        over ? 'border-destructive/40 bg-destructive/10' : 'border-positive/40 bg-positive/10',
      )}
    >
      <Icon className={cn('mt-0.5 size-5 shrink-0', over ? 'text-destructive' : 'text-positive')} aria-hidden />
      <div className="min-w-0 space-y-1">
        <p className={cn('font-semibold', past ? 'text-lg' : 'text-base')}>{s.headline}</p>
        {s.detail && <p className="text-sm">{s.detail}</p>}
        {projection && <p className="text-muted-foreground text-sm">{projection}</p>}
        <p className="text-muted-foreground text-xs tabular-nums">
          {formatCents(b.totals.spent_in_budgeted_cents)} spent of {formatCents(b.totals.budgeted_cents)} budgeted
        </p>
      </div>
    </section>
  )
}

function CategoryCards({ b, onEdit }: { b: MonthBudget; onEdit: (row: CategoryBudget) => void }) {
  const [budgeted, unbudgeted] = splitBudgeted(b.categories)
  const showPace = b.period.status === 'current'
  const pace = b.period.days_in_month > 0 ? (b.period.days_elapsed / b.period.days_in_month) * 100 : 0
  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
      <Card>
        <CardHeader>
          <CardTitle>Budgets</CardTitle>
          {showPace && (
            <CardDescription>
              Day {b.period.days_elapsed} of {b.period.days_in_month}. The line on each bar marks how far through the
              month you are.
            </CardDescription>
          )}
        </CardHeader>
        <CardContent>
          {budgeted.length === 0 ? (
            <p className="text-muted-foreground text-sm">No category has a budget this month yet.</p>
          ) : (
            <ul className="divide-border divide-y" aria-label="Budgeted categories">
              {budgeted.map((c) => (
                <BudgetRow key={c.category.id} c={c} pace={showPace ? pace : null} onEdit={() => onEdit(c)} />
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>No budget</CardTitle>
          <CardDescription>
            {b.totals.unbudgeted_spending_cents > 0
              ? `${formatCents(b.totals.unbudgeted_spending_cents)} spent outside your budgets this month, including uncategorized spending and payments to unlinked accounts.`
              : 'Nothing spent outside your budgets this month.'}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="divide-border divide-y" aria-label="Categories without a budget">
            {unbudgeted.map((c) => (
              <li key={c.category.id} className="flex items-center gap-3 py-2">
                <span className="size-2.5 shrink-0 rounded-full" style={{ background: c.category.color }} aria-hidden />
                <span className="min-w-0 flex-1 truncate text-sm">{c.category.name}</span>
                {c.spent_cents !== 0 && (
                  <span className="text-muted-foreground text-sm tabular-nums">{formatCents(c.spent_cents)}</span>
                )}
                <Button
                  variant="ghost"
                  size="sm"
                  className="-my-1 h-7 px-2 text-xs"
                  aria-label={`Set budget for ${c.category.name}`}
                  onClick={() => onEdit(c)}
                >
                  <Plus className="size-3.5" />
                  Set budget
                </Button>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}

function BudgetRow({ c, pace, onEdit }: { c: CategoryBudget; pace: number | null; onEdit: () => void }) {
  const budget = c.budgeted_cents ?? 0
  const remaining = c.remaining_cents ?? 0
  const over = remaining < 0
  const fill = c.alert === 'reached' ? 'bg-destructive' : c.alert === 'near' ? 'bg-amber-500' : 'bg-positive'
  return (
    <li className="space-y-2 py-3" aria-label={c.category.name}>
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <span className="size-2.5 shrink-0 rounded-full" style={{ background: c.category.color }} aria-hidden />
          <span className="text-sm font-medium [overflow-wrap:anywhere]">{c.category.name}</span>
          {c.override_cents !== null && (
            <Badge variant="outline" className="px-1.5 py-0 text-[10px]">
              This month only
            </Badge>
          )}
          {c.alert === 'near' && (
            <Badge variant="outline" className="border-amber-500/50 px-1.5 py-0 text-[10px] text-amber-600 dark:text-amber-400">
              80% used
            </Badge>
          )}
          {c.alert === 'reached' && (
            <Badge variant="outline" className="border-destructive/50 text-destructive px-1.5 py-0 text-[10px]">
              {over ? 'Over budget' : 'At limit'}
            </Badge>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <span className="text-sm tabular-nums">
            <span className="font-medium">{formatCents(c.spent_cents)}</span>
            <span className="text-muted-foreground"> of {formatCents(budget)}</span>
          </span>
          <Button
            variant="ghost"
            size="icon"
            className="text-muted-foreground -my-1 size-7"
            aria-label={`Edit budget for ${c.category.name}`}
            aria-haspopup="dialog"
            onClick={onEdit}
          >
            <Pencil className="size-3.5" />
          </Button>
        </div>
      </div>
      <div
        className="bg-muted relative h-2 rounded-full"
        role="progressbar"
        aria-label={`${c.category.name} spending`}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(barPercent(c))}
      >
        <div className={cn('h-full rounded-full', fill)} style={{ width: `${barPercent(c)}%` }} />
        {pace !== null && (
          <div
            className="bg-foreground/70 absolute -top-1 -bottom-1 w-0.5 rounded-full"
            style={{ left: `calc(${pace}% - 1px)` }}
            aria-hidden
          />
        )}
      </div>
      <div className="text-muted-foreground flex justify-between gap-3 text-xs tabular-nums">
        <span>{pace !== null ? `Projected ${formatCents(c.projected_cents)}` : ''}</span>
        <span className={cn(over && 'text-destructive font-medium')}>
          {over ? `${formatCents(-remaining)} over` : `${formatCents(remaining)} left`}
        </span>
      </div>
    </li>
  )
}

function HistoryCard({ month, today, onSelect }: { month: string; today: string; onSelect: (m: string) => void }) {
  // Always the last 12 months up to now, so the chart stays put while you
  // click through months.
  const history = useBudgetHistory(today, 12)
  return (
    <Card>
      <CardHeader>
        <CardTitle>Last 12 months</CardTitle>
        <CardDescription>Spent in budgeted categories against the budget. Click a month to open it.</CardDescription>
      </CardHeader>
      <CardContent>
        {history.isPending ? (
          <LoadingState rows={3} />
        ) : history.error ? (
          <ErrorState error={history.error} onRetry={() => history.refetch()} />
        ) : !history.data.some((m) => m.budgeted_cents > 0) ? (
          <p className="text-muted-foreground text-sm">Once you set budgets, each month's result shows up here.</p>
        ) : (
          <>
            <BudgetHistoryChart months={history.data} selected={month} onSelect={onSelect} />
            <table className="sr-only" aria-label="Budget history">
              <thead>
                <tr>
                  <th>Month</th>
                  <th>Budgeted</th>
                  <th>Spent</th>
                  <th>Result</th>
                </tr>
              </thead>
              <tbody>
                {history.data.map((m) => (
                  <tr key={m.month}>
                    <td>{formatMonth(m.month)}</td>
                    <td>{m.budgeted_cents > 0 ? formatCents(m.budgeted_cents) : 'No budget'}</td>
                    <td>{formatCents(m.spent_in_budgeted_cents)}</td>
                    <td>
                      {m.budgeted_cents === 0
                        ? ''
                        : m.remaining_cents < 0
                          ? `${formatCents(-m.remaining_cents)} over`
                          : `${formatCents(m.remaining_cents)} under`}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        )}
      </CardContent>
    </Card>
  )
}
