import { ChevronRight, ChartPie, Landmark, PiggyBank, ReceiptText, Target, Wallet, type LucideIcon } from 'lucide-react'
import { useMemo, type ReactNode } from 'react'
import { Link } from 'react-router'

import type { Schemas } from '@/api/client'
import { useAccounts, useGoals, useMonthBudget, useMonthlyReport, useRecurring, useSettings } from '@/api/queries'
import { CategoryPie } from '@/components/reports/category-pie'
import { ErrorState, LoadingState } from '@/components/states'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { barPercent } from '@/lib/budgets'
import { greeting, stripAccounts, topSpends, upcomingBills } from '@/lib/dashboard'
import { goalPercent } from '@/lib/goals'
import { formatCents } from '@/lib/money'
import { currentMonth, formatDay, formatMonth } from '@/lib/month'
import { cadenceLabel } from '@/lib/recurring'
import { formatShare, toSlices } from '@/lib/report-chart'
import { cn } from '@/lib/utils'

const today = new Intl.DateTimeFormat('en-US', { weekday: 'long', month: 'long', day: 'numeric' })

/** Home: a greeting, every balance, and this month at a glance. Each card opens its page. */
export function DashboardPage() {
  const month = currentMonth()
  const settings = useSettings()
  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-2xl font-semibold tracking-tight">
          {settings.isPending ? ' ' : greeting(settings.data?.display_name)}
        </h2>
        <p className="text-muted-foreground text-sm">{today.format(new Date())}</p>
      </div>
      <AccountStrip />
      <div className="grid gap-6 lg:grid-cols-2 [&>*]:min-w-0">
        <BudgetCell month={month} />
        <GoalsCell />
        <SpendingCell month={month} />
        <BillsCell month={month} />
      </div>
    </div>
  )
}

const TYPE_LABELS: Record<Schemas['AccountType'], string> = {
  checking: 'Checking',
  savings: 'Savings',
  credit_card: 'Credit card',
  cash: 'Cash',
  investment: 'Investment',
  loan: 'Loan',
  other: 'Other',
}

function AccountStrip() {
  const { data, isPending, error, refetch } = useAccounts()
  if (isPending) return <LoadingState rows={1} />
  if (error) return <ErrorState error={error} onRetry={() => refetch()} />
  const accounts = stripAccounts(data)
  if (accounts.length === 0) {
    return (
      <p className="text-muted-foreground text-sm">
        No accounts yet. <Link to="/profile" className="text-foreground underline underline-offset-4">Link a bank</Link>{' '}
        to see your balances here.
      </p>
    )
  }
  return (
    <ul
      aria-label="Account balances"
      className="-mx-4 flex snap-x snap-mandatory gap-3 overflow-x-auto px-4 pb-2 md:mx-0 md:px-0"
    >
      {accounts.map((a) => {
        const cents = a.balance?.current_cents ?? null
        return (
          <li key={a.id} aria-label={a.name} className="shrink-0 snap-start">
            <Card className="w-56 gap-2 py-4">
              <CardContent className="space-y-1 px-4">
                <div className="flex items-center gap-2">
                  <span className="size-2.5 shrink-0 rounded-full" style={{ background: a.color }} aria-hidden />
                  <span className="truncate text-sm font-medium">{a.name}</span>
                </div>
                <p className="text-muted-foreground truncate text-xs">
                  {[a.institution, TYPE_LABELS[a.type], a.mask && `••${a.mask}`].filter(Boolean).join(' · ')}
                </p>
                <p className={cn('text-xl font-semibold tabular-nums', cents !== null && cents < 0 && 'text-negative')}>
                  {cents === null ? '—' : formatCents(cents)}
                </p>
              </CardContent>
            </Card>
          </li>
        )
      })}
    </ul>
  )
}

/** A dashboard card that opens a page: the whole card is the link. */
function Cell({
  to,
  icon: Icon,
  title,
  description,
  children,
}: {
  to: string
  icon: LucideIcon
  title: string
  description: string
  children: ReactNode
}) {
  return (
    <Link
      to={to}
      className="group focus-visible:ring-ring/50 block rounded-xl outline-none focus-visible:ring-[3px]"
    >
      <Card className="group-hover:border-foreground/20 h-full transition-colors">
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <Icon className="text-muted-foreground size-4" aria-hidden />
            {title}
            <ChevronRight
              className="text-muted-foreground ml-auto size-4 transition-transform group-hover:translate-x-0.5"
              aria-hidden
            />
          </CardTitle>
          <CardDescription>{description}</CardDescription>
        </CardHeader>
        <CardContent>{children}</CardContent>
      </Card>
    </Link>
  )
}

function Query<T>({ q, children }: { q: { isPending: boolean; error: Error | null; data: T | undefined }; children: (d: T) => ReactNode }) {
  if (q.isPending) return <LoadingState rows={3} />
  // A retry button would sit inside the card's link; the page's own load retries.
  if (q.error || q.data === undefined) return <p className="text-destructive text-sm">Couldn't load this.</p>
  return <>{children(q.data)}</>
}

function Empty({ children }: { children: ReactNode }) {
  return <p className="text-muted-foreground py-6 text-center text-sm">{children}</p>
}

function BudgetCell({ month }: { month: string }) {
  const q = useMonthBudget(month)
  return (
    <Cell to="/budgets" icon={Wallet} title="Budget" description={`${formatMonth(month)} so far`}>
      <Query q={q}>
        {(b) => {
          const t = b.totals
          const budgeted = b.categories.some((c) => c.budgeted_cents !== null)
          const top = topSpends(b)
          const over = t.remaining_cents < 0
          const pct = t.budgeted_cents > 0 ? Math.min(100, (t.spent_in_budgeted_cents / t.budgeted_cents) * 100) : 0
          return (
            <div className="space-y-5">
              {budgeted ? (
                <div className="space-y-2">
                  <div className="flex items-baseline justify-between gap-3">
                    <span className="text-2xl font-semibold tabular-nums">{formatCents(t.spent_in_budgeted_cents)}</span>
                    <span className="text-muted-foreground text-sm tabular-nums">of {formatCents(t.budgeted_cents)}</span>
                  </div>
                  <div
                    className="bg-muted h-2 rounded-full"
                    role="progressbar"
                    aria-label="Budget used"
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={Math.round(pct)}
                  >
                    <div
                      className={cn('h-full rounded-full', over ? 'bg-negative' : 'bg-positive')}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                  <p className={cn('text-sm font-medium', over ? 'text-negative' : 'text-positive')}>
                    {over
                      ? `${formatCents(-t.remaining_cents)} over budget`
                      : `${formatCents(t.remaining_cents)} left`}
                  </p>
                </div>
              ) : (
                <p className="text-muted-foreground text-sm">
                  No budgets yet. {formatCents(t.spent_cents)} spent this month.
                </p>
              )}
              <div className="space-y-3">
                <h3 className="text-muted-foreground text-xs font-medium tracking-wide uppercase">Top spending</h3>
                {top.length === 0 ? (
                  <p className="text-muted-foreground text-sm">Nothing spent yet this month.</p>
                ) : (
                  <ol aria-label="Top spending" className="space-y-3">
                    {top.map((c) => (
                      <li key={c.category.id} aria-label={c.category.name} className="space-y-1.5">
                        <div className="flex items-center justify-between gap-3 text-sm">
                          <span className="flex min-w-0 items-center gap-2">
                            <span
                              className="size-2.5 shrink-0 rounded-full"
                              style={{ background: c.category.color }}
                              aria-hidden
                            />
                            <span className="truncate">{c.category.name}</span>
                          </span>
                          <span className="shrink-0 tabular-nums">
                            <span className="font-medium">{formatCents(c.spent_cents)}</span>
                            {c.budgeted_cents !== null && (
                              <span className="text-muted-foreground"> of {formatCents(c.budgeted_cents)}</span>
                            )}
                          </span>
                        </div>
                        {c.budgeted_cents !== null && (
                          <div className="bg-muted h-1.5 rounded-full" aria-hidden>
                            <div
                              className={cn(
                                'h-full rounded-full',
                                c.remaining_cents !== null && c.remaining_cents < 0 ? 'bg-negative' : 'bg-positive',
                              )}
                              style={{ width: `${barPercent(c)}%` }}
                            />
                          </div>
                        )}
                      </li>
                    ))}
                  </ol>
                )}
              </div>
            </div>
          )
        }}
      </Query>
    </Cell>
  )
}

function GoalsCell() {
  const q = useGoals()
  return (
    <Cell to="/budgets/goals" icon={Target} title="Goals" description="Funded from your savings balance">
      <Query q={q}>
        {(g) => (
          <div className="space-y-5">
            <div className="flex items-center gap-3">
              <PiggyBank className="text-positive size-8 shrink-0" aria-hidden />
              <div>
                <p className="text-2xl font-semibold tabular-nums">{formatCents(g.balance_cents)}</p>
                <p className="text-muted-foreground text-xs">
                  {g.accounts.length === 0 ? 'No savings account linked' : 'In savings'}
                </p>
              </div>
            </div>
            {g.goals.length === 0 ? (
              <Empty>
                {g.completed.length > 0
                  ? `All ${g.completed.length} of your goals are funded. Set a new one.`
                  : 'No goals yet. Set one to start saving toward it.'}
              </Empty>
            ) : (
              <ul aria-label="Goals" className="space-y-4">
                {g.goals.slice(0, 3).map((goal) => {
                  const pct = goalPercent(goal)
                  return (
                    <li key={goal.id} aria-label={goal.name} className="space-y-1.5">
                      <div className="flex items-center justify-between gap-3 text-sm">
                        <span className="truncate font-medium">{goal.name}</span>
                        <span className="text-muted-foreground shrink-0 tabular-nums">
                          {formatCents(goal.saved_cents)} of {formatCents(goal.target_cents)}
                        </span>
                      </div>
                      <div
                        className="bg-muted h-2 rounded-full"
                        role="progressbar"
                        aria-label={`${goal.name} progress`}
                        aria-valuemin={0}
                        aria-valuemax={100}
                        aria-valuenow={pct}
                      >
                        <div className="bg-positive h-full rounded-full" style={{ width: `${pct}%` }} />
                      </div>
                      <p className="text-muted-foreground text-xs tabular-nums">
                        {pct}%{goal.target_month ? ` · by ${formatMonth(goal.target_month)}` : ''}
                      </p>
                    </li>
                  )
                })}
                {g.goals.length > 3 && (
                  <li className="text-muted-foreground text-xs">and {g.goals.length - 3} more</li>
                )}
              </ul>
            )}
          </div>
        )}
      </Query>
    </Cell>
  )
}

function SpendingCell({ month }: { month: string }) {
  const q = useMonthlyReport(month)
  const slices = useMemo(() => (q.data ? toSlices(q.data.spending_by_category) : []), [q.data])
  const drawn = slices.filter((s) => s.share > 0)
  return (
    <Cell to="/reports" icon={ChartPie} title="Spending by category" description={formatMonth(month)}>
      <Query q={q}>
        {(r) =>
          drawn.length === 0 ? (
            <Empty>No spending yet this month.</Empty>
          ) : (
            <div className="grid items-center gap-6 sm:grid-cols-2 [&>*]:min-w-0">
              <div className="mx-auto w-full max-w-56">
                <CategoryPie slices={slices} totalCents={r.totals.spending_cents} label="Spent" />
              </div>
              <ul aria-label="Spending by category" className="space-y-2 text-sm">
                {drawn.slice(0, 5).map((s) => (
                  <li key={s.key} className="flex items-center justify-between gap-3">
                    <span className="flex min-w-0 items-center gap-2">
                      <span className="size-2.5 shrink-0 rounded-full" style={{ background: s.color }} aria-hidden />
                      <span className="truncate">{s.name}</span>
                    </span>
                    <span className="text-muted-foreground shrink-0 tabular-nums">{formatShare(s.share)}</span>
                  </li>
                ))}
                {drawn.length > 5 && (
                  <li className="text-muted-foreground text-xs">and {drawn.length - 5} more</li>
                )}
              </ul>
            </div>
          )
        }
      </Query>
    </Cell>
  )
}

function BillsCell({ month }: { month: string }) {
  const q = useRecurring(month)
  return (
    <Cell to="/budgets/recurring" icon={ReceiptText} title="Upcoming bills" description="Next expected payments">
      <Query q={q}>
        {(r) => {
          const bills = upcomingBills(r.bills, r.today)
          if (bills.length === 0) return <Empty>No recurring bills found yet.</Empty>
          return (
            <div className="space-y-4">
              <ul aria-label="Upcoming bills" className="divide-y">
                {bills.map((b) => (
                  <li key={b.id} aria-label={b.name} className="flex items-center gap-3 py-2.5">
                    <span
                      className="size-2.5 shrink-0 rounded-full"
                      style={{ background: b.category?.color ?? 'var(--muted-foreground)' }}
                      aria-hidden
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">{b.name}</span>
                      <span className={cn('block text-xs', b.late ? 'text-negative font-medium' : 'text-muted-foreground')}>
                        {b.late ? `Late · expected ${formatDay(b.next_date)}` : formatDay(b.next_date)} ·{' '}
                        {cadenceLabel(b.cadence)}
                      </span>
                    </span>
                    <span className="shrink-0 text-sm font-medium tabular-nums">
                      {b.varies ? '~' : ''}
                      {formatCents(b.typical_cents)}
                    </span>
                  </li>
                ))}
              </ul>
              <p className="text-muted-foreground flex items-center justify-between gap-3 border-t pt-3 text-xs tabular-nums">
                <span className="flex items-center gap-1.5">
                  <Landmark className="size-3.5" aria-hidden />
                  Still due in {formatMonth(month)}
                </span>
                <span className="text-foreground font-medium">{formatCents(r.due_cents)}</span>
              </p>
            </div>
          )
        }}
      </Query>
    </Cell>
  )
}
