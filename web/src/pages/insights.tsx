import { ArrowDownRight, ArrowUpRight, PartyPopper, ReceiptText, WandSparkles } from 'lucide-react'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { useInsights } from '@/api/queries'
import { SavingsTrendChart } from '@/components/insights/savings-trend-chart'
import { CategoryTransactionsDialog } from '@/components/reports/category-transactions-dialog'
import { MonthPicker } from '@/components/reports/month-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  formatChange,
  formatRate,
  shortMonthYear,
  throughLabel,
  type CategoryChange,
  type Insights,
  type SavingsPoint,
} from '@/lib/insights'
import { formatCents } from '@/lib/money'
import { currentMonth, formatMonth, isMonth, shiftMonth } from '@/lib/month'
import { UNCATEGORIZED_COLOR, type Slice } from '@/lib/report-chart'
import { cn } from '@/lib/utils'

export function InsightsPage() {
  const thisMonth = currentMonth()
  const [params, setParams] = useSearchParams()
  const asked = params.get('month')
  const month = isMonth(asked) && asked <= thisMonth ? asked : thisMonth
  const { data, isPending, error, refetch } = useInsights(month)
  const [shown, setShown] = useState<Slice | null>(null)

  const setMonth = (m: string) =>
    setParams(
      (p) => {
        const next = new URLSearchParams(p)
        if (m === thisMonth) next.delete('month')
        else next.set('month', m)
        return next
      },
      { replace: true },
    )

  return (
    <div className="space-y-6">
      <MonthPicker month={month} onChange={setMonth} />
      {isPending ? (
        <LoadingState rows={6} />
      ) : error ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : (
        <>
          <TopCategoriesCard data={data} onShow={setShown} />
          <OverspendingCard data={data} />
          <SavingsCard data={data} />
          <CategoryTransactionsDialog
            month={data.month}
            flow="spending"
            slice={shown}
            onClose={() => setShown(null)}
          />
        </>
      )}
    </div>
  )
}

function TopCategoriesCard({ data, onShow }: { data: Insights; onShow: (s: Slice) => void }) {
  const previous = shiftMonth(data.month, -1)
  const days = throughLabel(data.month, data.through_day)
  const description = days
    ? `${days} compared with ${throughLabel(previous, data.through_day)}, so a month in progress isn't measured against a full one.`
    : `Compared with ${formatMonth(previous)}.`
  return (
    <Card>
      <CardHeader>
        <CardTitle>Top categories</CardTitle>
        <CardDescription>{description} Click a category for its transactions.</CardDescription>
      </CardHeader>
      <CardContent>
        {data.top_categories.length === 0 ? (
          <EmptyState icon={ReceiptText} title="No spending yet">
            Nothing spent in {formatMonth(data.month)} so far.
          </EmptyState>
        ) : (
          <ol className="divide-y" aria-label="Top categories">
            {data.top_categories.map((c, i) => (
              <TopCategoryRow key={c.category?.id ?? 'none'} rank={i + 1} change={c} onShow={onShow} />
            ))}
          </ol>
        )}
      </CardContent>
    </Card>
  )
}

function TopCategoryRow({ rank, change: c, onShow }: { rank: number; change: CategoryChange; onShow: (s: Slice) => void }) {
  const name = c.category?.name ?? 'Uncategorized'
  const color = c.category?.color ?? UNCATEGORIZED_COLOR
  const up = c.change_cents > 0
  const flat = c.change_cents === 0
  const Arrow = up ? ArrowUpRight : ArrowDownRight
  return (
    <li aria-label={name}>
      <button
        type="button"
        className="hover:bg-muted/60 flex w-full items-center gap-3 rounded-md px-2 py-3 text-left"
        onClick={() =>
          onShow({
            key: String(c.category?.id ?? 'none'),
            categoryId: c.category?.id ?? null,
            name,
            color,
            amountCents: c.amount_cents,
            transactionCount: 0,
            share: 0,
          })
        }
      >
        <span className="text-muted-foreground w-4 text-sm tabular-nums">{rank}</span>
        <span className="size-3 shrink-0 rounded-full" style={{ backgroundColor: color }} aria-hidden />
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">{name}</span>
          <span className="text-muted-foreground block text-xs tabular-nums">
            {c.previous_cents > 0 ? `${formatCents(c.previous_cents)} last month` : 'Nothing last month'}
          </span>
        </span>
        <span className="text-right">
          <span className="block font-semibold tabular-nums">{formatCents(c.amount_cents)}</span>
          <span
            className={cn(
              'inline-flex items-center gap-0.5 text-xs font-medium tabular-nums',
              flat ? 'text-muted-foreground' : up ? 'text-negative' : 'text-positive',
            )}
            aria-label={changeLabel(c)}
          >
            {!flat && c.change_percent !== null && <Arrow className="size-3" aria-hidden />}
            {formatChange(c.change_percent)}
          </span>
        </span>
      </button>
    </li>
  )
}

function changeLabel(c: CategoryChange): string {
  if (c.change_percent === null) return 'new this month'
  if (c.change_cents === 0) return 'same as last month'
  const amount = formatCents(Math.abs(c.change_cents))
  return `${c.change_cents > 0 ? 'up' : 'down'} ${amount}, ${formatChange(c.change_percent)}`
}

function OverspendingCard({ data }: { data: Insights }) {
  const through = formatMonth(data.streak_through)
  return (
    <Card>
      <CardHeader>
        <CardTitle>Over budget month after month</CardTitle>
        <CardDescription>
          Categories over budget at least 3 full months in a row, through {through}. Each month counts against the
          budget you had then.
        </CardDescription>
      </CardHeader>
      <CardContent>
        {data.overspending.length === 0 ? (
          <EmptyState icon={PartyPopper} title="No repeat overspending">
            No category has been over budget 3 months in a row.
          </EmptyState>
        ) : (
          <ul className="divide-y" aria-label="Over budget month after month">
            {data.overspending.map((o) => (
              <li key={o.category.id} aria-label={o.category.name} className="flex items-start gap-3 py-3">
                <span
                  className="mt-1.5 size-3 shrink-0 rounded-full"
                  style={{ backgroundColor: o.category.color }}
                  aria-hidden
                />
                <div className="min-w-0 flex-1">
                  <div className="font-medium">{o.category.name}</div>
                  <div className="text-muted-foreground text-xs">
                    {o.streak_months} months in a row, since {shortMonthYear(o.since)}
                  </div>
                  <div className="text-muted-foreground text-xs tabular-nums">
                    {shortMonthYear(data.streak_through)}: {formatCents(o.spent_cents)} of {formatCents(o.budgeted_cents)}
                  </div>
                </div>
                <div className="text-right">
                  <div className="text-negative font-semibold tabular-nums">{formatCents(o.over_cents)} over</div>
                  <div className="text-muted-foreground text-xs tabular-nums">
                    about {formatCents(o.average_over_cents)} a month
                  </div>
                </div>
              </li>
            ))}
          </ul>
        )}
        {data.overspending.length > 0 && (
          <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t pt-4">
            <p className="text-muted-foreground text-sm">Raise these budgets, or spend less there.</p>
            <Button variant="outline" size="sm" asChild>
              <Link to="/budgets/builder">
                <WandSparkles className="size-3.5" />
                Edit budgets
              </Link>
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  )
}

function SavingsCard({ data }: { data: Insights }) {
  const s = data.savings
  const year = data.month.slice(0, 4)
  return (
    <Card>
      <CardHeader>
        <CardTitle>Savings rate</CardTitle>
        <CardDescription>
          What's left of your income after spending. Transfers between your accounts and money from people don't count
          as income.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        <dl className="grid grid-cols-1 gap-4 sm:grid-cols-3">
          <RateStat
            label={data.through_day ? `${formatMonth(data.month)} so far` : formatMonth(data.month)}
            point={s.month}
          />
          <RateStat label={`${year} so far`} point={s.year_to_date} />
          <RateStat label={s.since ? `All time, since ${shortMonthYear(s.since.slice(0, 7))}` : 'All time'} point={s.all_time} />
        </dl>
        <SavingsTrendChart trend={s.trend} />
      </CardContent>
    </Card>
  )
}

function RateStat({ label, point }: { label: string; point: SavingsPoint }) {
  const negative = point.saved_cents < 0
  return (
    <div aria-label={label} className="bg-muted/50 rounded-lg p-3">
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd
        className={cn(
          'text-2xl font-semibold tabular-nums',
          point.rate_bp === null ? 'text-muted-foreground' : negative ? 'text-negative' : 'text-positive',
        )}
      >
        {formatRate(point.rate_bp)}
      </dd>
      <dd className="text-muted-foreground text-xs tabular-nums">
        {point.rate_bp === null && point.spending_cents <= 0
          ? 'No income or spending'
          : negative
            ? `${formatCents(-point.saved_cents)} more spent than earned`
            : `${formatCents(point.saved_cents)} saved of ${formatCents(point.income_cents)}`}
      </dd>
    </div>
  )
}
