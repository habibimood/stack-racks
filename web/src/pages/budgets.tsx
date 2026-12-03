import { ChevronRight, PartyPopper, Pencil, PiggyBank, Plus, TrendingUp, TriangleAlert, WandSparkles } from 'lucide-react'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { useBudgetHistory, useMonthBudget, useMonthlyReport } from '@/api/queries'
import { BudgetDialog } from '@/components/budgets/budget-dialog'
import { BudgetHistoryChart } from '@/components/budgets/budget-history-chart'
import { IncomeExpenseChart } from '@/components/budgets/income-expense-chart'
import { AccountSpendCard, SavingsCard } from '@/components/budgets/month-charts'
import { OtherDialog } from '@/components/budgets/other-dialog'
import { CategoryTransactionsDialog } from '@/components/reports/category-transactions-dialog'
import { MonthPicker } from '@/components/reports/month-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from '@/components/ui/accordion'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { CategoryIcon } from '@/components/category-icon'
import { usedPercent } from '@/lib/budget-charts'
import {
  barPercent,
  projectionText,
  splitBlank,
  splitBudgeted,
  summarize,
  type CategoryBudget,
  type MonthBudget,
} from '@/lib/budgets'
import { formatCents } from '@/lib/money'
import { currentMonth, formatMonth, isMonth } from '@/lib/month'
import type { Slice } from '@/lib/report-chart'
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
  const report = useMonthlyReport(month)
  const [editing, setEditing] = useState<CategoryBudget | null>(null)
  const [otherOpen, setOtherOpen] = useState(false)
  const [shown, setShown] = useState<Slice | null>(null)
  const show = (slice: Slice) => {
    setOtherOpen(false)
    setShown(slice)
  }
  const showRow = (c: CategoryBudget) =>
    show({
      key: String(c.category.id),
      categoryId: c.category.id,
      name: c.category.name,
      color: c.category.color,
      icon: c.category.icon,
      amountCents: c.spent_cents,
      transactionCount: c.transaction_count,
      share: 0,
    })
  const edit = (c: CategoryBudget) => {
    setOtherOpen(false)
    setEditing(c)
  }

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
          <MonthCharts report={report} />
          <BudgetsCard b={budget.data} onEdit={edit} onShow={showRow} onOther={() => setOtherOpen(true)} />
          <OtherDialog
            open={otherOpen}
            month={month}
            categories={budget.data.categories}
            spending={report.data?.spending_by_category}
            totalCents={budget.data.totals.unbudgeted_spending_cents}
            onClose={() => setOtherOpen(false)}
            onShow={show}
            onSetBudget={edit}
          />
          <CategoryTransactionsDialog month={month} flow="spending" slice={shown} onClose={() => setShown(null)} />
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


function MonthCharts({ report }: { report: ReturnType<typeof useMonthlyReport> }) {
  if (report.isPending) return <LoadingState rows={4} />
  if (report.error) return <ErrorState error={report.error} onRetry={() => report.refetch()} />
  return (
    <div className="grid gap-6 md:grid-cols-2 [&>*]:min-w-0">
      <AccountSpendCard report={report.data} />
      <SavingsCard report={report.data} />
    </div>
  )
}

function BudgetsCard({
  b,
  onEdit,
  onShow,
  onOther,
}: {
  b: MonthBudget
  onEdit: (row: CategoryBudget) => void
  onShow: (row: CategoryBudget) => void
  onOther: () => void
}) {
  const [budgeted] = splitBudgeted(b.categories)
  const [shown, blank] = splitBlank(b.categories)
  const showPace = b.period.status === 'current'
  const pace = b.period.days_in_month > 0 ? (b.period.days_elapsed / b.period.days_in_month) * 100 : 0
  return (
    <Card>
      <CardHeader>
        <CardTitle>Budgets</CardTitle>
        <CardDescription className="col-span-2">
          {showPace && (
            <>
              Day {b.period.days_elapsed} of {b.period.days_in_month}; the line on each bar marks how far through the
              month you are.{' '}
            </>
          )}
          Click a category for its transactions. Flagged at {b.alert_percent}% used (
          <Link to="/profile" className="underline underline-offset-2">
            change
          </Link>
          ).
        </CardDescription>
        <CardAction className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" size="sm" asChild>
            <Link to="/budgets/builder">
              <WandSparkles className="size-3.5" />
              {budgeted.length > 0 ? 'Edit budgets' : 'Build budget'}
            </Link>
          </Button>
          <Button variant="outline" size="sm" onClick={onOther}>
            <Plus className="size-3.5" />
            Add budget
          </Button>
        </CardAction>
      </CardHeader>
      <CardContent>
        <ul className="divide-border divide-y" aria-label="Budgeted categories">
          {shown.length === 0 && (
            <li className="text-muted-foreground py-3 text-sm">No category has a budget this month yet.</li>
          )}
          {shown.map((c) => (
            <BudgetRow
              key={c.category.id}
              c={c}
              pace={showPace ? pace : null}
              onShow={() => onShow(c)}
              onEdit={() => onEdit(c)}
            />
          ))}
          {blank.length > 0 && (
            <li>
              <Accordion type="single" collapsible>
                <AccordionItem value="blank" className="border-b-0">
                  <AccordionTrigger className="py-3">
                    <span className="min-w-0 flex-1">
                      <span className="block">Blank/Not Set Budgets</span>
                      <span className="text-muted-foreground block text-xs font-normal">
                        {blank.length} {blank.length === 1 ? 'category' : 'categories'} with a $0 budget or none
                      </span>
                    </span>
                  </AccordionTrigger>
                  <AccordionContent className="pb-1">
                    <ul className="divide-border divide-y" aria-label="Blank or not set budgets">
                      {blank.map((c) =>
                        c.budgeted_cents === null ? (
                          <UnsetRow key={c.category.id} c={c} onShow={() => onShow(c)} onEdit={() => onEdit(c)} />
                        ) : (
                          <BudgetRow
                            key={c.category.id}
                            c={c}
                            pace={showPace ? pace : null}
                            onShow={() => onShow(c)}
                            onEdit={() => onEdit(c)}
                          />
                        ),
                      )}
                    </ul>
                  </AccordionContent>
                </AccordionItem>
              </Accordion>
            </li>
          )}
          <li>
            <button
              type="button"
              onClick={onOther}
              aria-haspopup="dialog"
              className="hover:bg-muted/60 -mx-2 flex w-[calc(100%+1rem)] items-center gap-3 rounded-md px-2 py-3 text-left"
            >
              <span className="bg-muted-foreground/50 size-2.5 shrink-0 rounded-full" aria-hidden />
              <span className="min-w-0 flex-1">
                <span className="block text-sm font-medium">Other</span>
                <span className="text-muted-foreground block text-xs">Categories without a budget</span>
              </span>
              <span className="text-sm font-medium tabular-nums">
                {formatCents(b.totals.unbudgeted_spending_cents)}
              </span>
              <ChevronRight className="text-muted-foreground size-4 shrink-0" aria-hidden />
            </button>
          </li>
        </ul>
      </CardContent>
    </Card>
  )
}

/** The flag on a budget row: solid amber at the alert percent, solid red at 100%. */
function UsageBadge({ c }: { c: CategoryBudget }) {
  if (c.alert === 'none') return null
  const pct = usedPercent(c)
  const over = (c.remaining_cents ?? 0) < 0
  const text =
    c.alert === 'near'
      ? `${pct}% used`
      : over
        ? pct === null
          ? 'Over budget'
          : `Over budget · ${pct}%`
        : '100% used'
  return (
    <Badge
      className={cn(
        'gap-1 border-transparent px-2 py-0.5 text-xs font-semibold text-white',
        c.alert === 'near' ? 'bg-amber-500 dark:bg-amber-600' : 'bg-destructive',
      )}
    >
      <TriangleAlert className="size-3" aria-hidden />
      {text}
    </Badge>
  )
}

function BudgetRow({
  c,
  pace,
  onShow,
  onEdit,
}: {
  c: CategoryBudget
  pace: number | null
  onShow: () => void
  onEdit: () => void
}) {
  const budget = c.budgeted_cents ?? 0
  const remaining = c.remaining_cents ?? 0
  const over = remaining < 0
  const fill = c.alert === 'reached' ? 'bg-destructive' : c.alert === 'near' ? 'bg-amber-500' : 'bg-positive'
  return (
    <li className="flex items-start gap-1 py-1" aria-label={c.category.name}>
      <button
        type="button"
        onClick={onShow}
        aria-haspopup="dialog"
        aria-label={`${c.category.name} transactions`}
        className="hover:bg-muted/60 -ml-2 min-w-0 flex-1 space-y-2 rounded-md px-2 py-2 text-left"
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
            <CategoryIcon icon={c.category.icon} color={c.category.color} className="text-base" />
            <span className="text-sm font-medium [overflow-wrap:anywhere]">{c.category.name}</span>
            <UsageBadge c={c} />
            {c.override_cents !== null && (
              <Badge variant="outline" className="px-1.5 py-0 text-[10px]">
                This month only
              </Badge>
            )}
          </div>
          <span className="shrink-0 text-sm tabular-nums">
            <span className="font-medium">{formatCents(c.spent_cents)}</span>
            <span className="text-muted-foreground"> of {formatCents(budget)}</span>
          </span>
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
      </button>
      <Button
        variant="ghost"
        size="icon"
        className="text-muted-foreground mt-1.5 size-7 shrink-0"
        aria-label={`Edit budget for ${c.category.name}`}
        aria-haspopup="dialog"
        onClick={onEdit}
      >
        <Pencil className="size-3.5" />
      </Button>
    </li>
  )
}

/** A category without a budget, inside "Blank/Not Set Budgets". */
function UnsetRow({ c, onShow, onEdit }: { c: CategoryBudget; onShow: () => void; onEdit: () => void }) {
  return (
    <li className="flex items-center gap-1 py-1" aria-label={c.category.name}>
      <button
        type="button"
        onClick={onShow}
        aria-haspopup="dialog"
        aria-label={`${c.category.name} transactions`}
        className="hover:bg-muted/60 -ml-2 flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-2 text-left"
      >
        <CategoryIcon icon={c.category.icon} color={c.category.color} className="text-base" />
        <span className="min-w-0 flex-1 text-sm font-medium [overflow-wrap:anywhere]">{c.category.name}</span>
        <span className="shrink-0 text-sm tabular-nums">
          <span className="font-medium">{formatCents(c.spent_cents)}</span>
          <span className="text-muted-foreground"> · not set</span>
        </span>
      </button>
      <Button
        variant="ghost"
        size="icon"
        className="text-muted-foreground size-7 shrink-0"
        aria-label={`Set budget for ${c.category.name}`}
        aria-haspopup="dialog"
        onClick={onEdit}
      >
        <Pencil className="size-3.5" />
      </Button>
    </li>
  )
}

type HistoryView = 'income' | 'budget'

function HistoryCard({ month, today, onSelect }: { month: string; today: string; onSelect: (m: string) => void }) {
  const [view, setView] = useState<HistoryView>('income')
  return (
    <Card>
      <CardHeader>
        <CardTitle>Last 12 months</CardTitle>
        <CardDescription className="col-span-2">
          {view === 'income'
            ? 'Income against spending each month. Click a month to open it.'
            : 'Spent in budgeted categories against the budget. Click a month to open it.'}
        </CardDescription>
        <CardAction>
          <ToggleGroup
            type="single"
            variant="outline"
            size="sm"
            value={view}
            onValueChange={(v) => v && setView(v as HistoryView)}
            aria-label="Chart"
          >
            <ToggleGroupItem value="income" className="px-3 text-xs">
              Income vs spending
            </ToggleGroupItem>
            <ToggleGroupItem value="budget" className="px-3 text-xs">
              Budget
            </ToggleGroupItem>
          </ToggleGroup>
        </CardAction>
      </CardHeader>
      <CardContent>
        {view === 'income' ? (
          <IncomeHistory month={month} today={today} onSelect={onSelect} />
        ) : (
          <BudgetHistory month={month} today={today} onSelect={onSelect} />
        )}
      </CardContent>
    </Card>
  )
}

// Both charts always show the last 12 months up to now, so they stay put while
// you click through months.
function IncomeHistory({ month, today, onSelect }: { month: string; today: string; onSelect: (m: string) => void }) {
  const report = useMonthlyReport(today, 12)
  if (report.isPending) return <LoadingState rows={3} />
  if (report.error) return <ErrorState error={report.error} onRetry={() => report.refetch()} />
  const trend = report.data.trend
  return (
    <>
      <IncomeExpenseChart trend={trend} selected={month} onSelect={onSelect} />
      <table className="sr-only" aria-label="Income and spending by month">
        <thead>
          <tr>
            <th>Month</th>
            <th>Income</th>
            <th>Spending</th>
          </tr>
        </thead>
        <tbody>
          {trend.map((t) => (
            <tr key={t.month}>
              <td>{formatMonth(t.month)}</td>
              <td>{formatCents(t.income_cents)}</td>
              <td>{formatCents(t.spending_cents)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}

function BudgetHistory({ month, today, onSelect }: { month: string; today: string; onSelect: (m: string) => void }) {
  const history = useBudgetHistory(today, 12)
  return (
    <>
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
    </>
  )
}
