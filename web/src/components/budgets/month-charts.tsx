import { Link } from 'react-router'

import { ApiError, type Schemas } from '@/api/client'
import { useGoals, useUpdateAccount } from '@/api/queries'
import { ColorPicker } from '@/components/color-picker'
import { CategoryPie } from '@/components/reports/category-pie'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { accountSlices, incomeSplit } from '@/lib/budget-charts'
import { flowFor } from '@/lib/goals'
import { formatCents } from '@/lib/money'
import { formatMonth } from '@/lib/month'
import { formatShare } from '@/lib/report-chart'
import { cn } from '@/lib/utils'

type MonthlyReport = Schemas['MonthlyReport']

/** Donut of the month's spending by account, total in the middle; colors are editable. */
export function AccountSpendCard({ report }: { report: MonthlyReport }) {
  const slices = accountSlices(report.accounts)
  const save = useUpdateAccount()
  return (
    <Card>
      <CardHeader>
        <CardTitle>Spend by account</CardTitle>
        <CardDescription>
          Card purchases count on the card. Card payments and transfers between your accounts don't count.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {slices.length === 0 ? (
          <p className="text-muted-foreground text-sm">No spending in {formatMonth(report.month)}.</p>
        ) : (
          <>
            <CategoryPie slices={slices} totalCents={report.totals.spending_cents} label="Total spent" />
            <ul className="space-y-1" aria-label="Spending by account">
              {slices.map((s) => (
                <li key={s.key} className="flex items-center gap-3 text-sm">
                  <ColorPicker
                    color={s.color}
                    label={`Color for ${s.name}`}
                    disabled={save.isPending}
                    onChange={(color) => save.mutate({ id: Number(s.key), body: { color } })}
                  />
                  <Link
                    to={`/transactions?month=${report.month}&account=${s.key}`}
                    className="min-w-0 flex-1 truncate hover:underline"
                  >
                    {s.name}
                  </Link>
                  <span className="tabular-nums">{formatCents(s.amountCents)}</span>
                  <span className="text-muted-foreground w-10 text-right tabular-nums">{formatShare(s.share)}</span>
                </li>
              ))}
            </ul>
            {save.error && (
              <p className="text-destructive text-sm">
                {save.error instanceof ApiError ? save.error.message : "Couldn't save the color."}
              </p>
            )}
          </>
        )}
      </CardContent>
    </Card>
  )
}

/** Where the month's income went: spent or saved, with the savings rate in the middle. */
export function SavingsCard({ report }: { report: MonthlyReport }) {
  const s = incomeSplit(report.totals)
  const overspent = s.savedCents < 0
  return (
    <Card>
      <CardHeader>
        <CardTitle>Savings</CardTitle>
        <CardDescription>Where this month's income went. Saved = income minus spending.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {s.rate === null ? (
          <p className="text-muted-foreground text-sm">No income in {formatMonth(report.month)} yet.</p>
        ) : (
          <>
            <CategoryPie
              slices={s.slices}
              totalCents={s.incomeCents}
              label={overspent ? 'Overspent' : 'Saved'}
              center={
                <span
                  className={cn('text-3xl font-semibold tabular-nums', overspent ? 'text-negative' : 'text-positive')}
                  aria-label="Savings rate"
                >
                  {Math.round(s.rate * 100)}%
                </span>
              }
            />
            <dl className="grid grid-cols-[1fr_auto] gap-x-3 gap-y-1 text-sm">
              <dt className="text-muted-foreground">Income</dt>
              <dd className="text-right tabular-nums">{formatCents(s.incomeCents)}</dd>
              <dt className="text-muted-foreground">Spent</dt>
              <dd className="text-right tabular-nums">{formatCents(s.spentCents)}</dd>
              <dt className="font-medium">{overspent ? 'Spent more than earned' : 'Saved'}</dt>
              <dd className={cn('text-right font-medium tabular-nums', overspent ? 'text-negative' : 'text-positive')}>
                {formatCents(Math.abs(s.savedCents))}
              </dd>
            </dl>
          </>
        )}
        <GoalsLine month={report.month} />
      </CardContent>
    </Card>
  )
}

/** What went into the savings account that month, against what the goals need. */
function GoalsLine({ month }: { month: string }) {
  const { data } = useGoals()
  if (!data || data.accounts.length === 0) return null
  const f = flowFor(data, month)
  if (!f) return null
  const current = month === data.month
  const need = current ? data.needed_this_month_cents : 0
  return (
    <section className="space-y-1 border-t pt-3 text-sm" aria-label="Savings goals">
      <div className="flex justify-between gap-3">
        <span className="text-muted-foreground">Moved to savings</span>
        <span
          className={cn(
            'tabular-nums',
            (f.contributed_cents < 0 || (need > 0 && f.contributed_cents < need)) && 'text-destructive',
          )}
        >
          {formatCents(f.contributed_cents)}
          {need > 0 && <span className="text-muted-foreground"> of {formatCents(need)} your goals need</span>}
        </span>
      </div>
      {f.withdrawals_cents > 0 && (
        <p className="text-destructive text-xs" role="alert">
          You took {formatCents(f.withdrawals_cents)} out of savings{current ? ' this month' : ''}.
        </p>
      )}
      <Link to="/budgets/goals" className="text-muted-foreground text-xs underline underline-offset-2">
        See goals
      </Link>
    </section>
  )
}
