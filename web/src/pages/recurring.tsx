import { CalendarClock, Check, EyeOff, RotateCcw } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router'

import { ApiError } from '@/api/client'
import { useBillDismissal, useRecurring } from '@/api/queries'
import { MonthPicker } from '@/components/reports/month-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { CategoryIcon } from '@/components/category-icon'
import { formatCents } from '@/lib/money'
import { currentMonth, formatDay, formatMonth, isMonth, shiftMonth } from '@/lib/month'
import { byDate, cadenceLabel, calendarWeeks, whatIf, type Bill, type BillEntry, type Recurring } from '@/lib/recurring'
import { cn } from '@/lib/utils'

/** How far ahead the calendar goes (the server allows 12 months). */
const MONTHS_AHEAD = 12

export function RecurringPage() {
  const thisMonth = currentMonth()
  const lastMonth = shiftMonth(thisMonth, MONTHS_AHEAD)
  const [params, setParams] = useSearchParams()
  const asked = params.get('month')
  const month = isMonth(asked) && asked >= thisMonth && asked <= lastMonth ? asked : thisMonth
  const { data, isPending, error, refetch } = useRecurring(month)
  const [ticked, setTicked] = useState<ReadonlySet<string>>(new Set())

  if (isPending) return <LoadingState rows={6} />
  if (error) return <ErrorState error={error} onRetry={() => refetch()} />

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
  const toggle = (id: string, on: boolean) =>
    setTicked((t) => {
      const next = new Set(t)
      if (on) next.add(id)
      else next.delete(id)
      return next
    })

  return (
    <div className="space-y-6">
      <SummaryCard data={data} />
      <CalendarCard data={data} month={data.month} min={thisMonth} max={lastMonth} onMonth={setMonth} />
      <BillsCard data={data} ticked={ticked} onToggle={toggle} onClear={() => setTicked(new Set())} />
      {data.dismissed.length > 0 && <DismissedCard data={data} />}
    </div>
  )
}

function SummaryCard({ data }: { data: Recurring }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Recurring payments</CardTitle>
        <CardDescription>
          Found in your spending: the same merchant at a steady pace. Paydays show on the calendar but aren't counted
          here.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <dl className="grid grid-cols-3 gap-3 text-sm" aria-label="Bills in total">
          <Stat label="Bills" value={String(data.bills.length)} />
          <Stat label="A month" value={formatCents(data.monthly_cents)} />
          <Stat label="A year" value={formatCents(data.yearly_cents)} />
        </dl>
      </CardContent>
    </Card>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className="text-lg font-semibold tabular-nums">{value}</dd>
    </div>
  )
}

const weekdays = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']

const statusText: Record<BillEntry['status'], string> = { paid: 'paid', due: 'due', late: 'late' }

/** Words for one entry, for screen readers and tooltips. */
function describe(e: BillEntry): string {
  const what = e.kind === 'paycheck' ? (e.status === 'paid' ? 'payday, received' : `payday, ${e.status === 'late' ? 'late' : 'expected'}`) : statusText[e.status]
  return `${e.name}, ${formatCents(e.amount_cents)}, ${what}`
}

function entryTone(e: BillEntry): string {
  if (e.kind === 'paycheck') return 'bg-positive/15 text-positive'
  if (e.status === 'paid') return 'bg-muted text-muted-foreground'
  if (e.status === 'late') return 'border-destructive text-destructive border'
  return 'bg-destructive/10 text-destructive'
}

function dotTone(e: BillEntry): string {
  if (e.kind === 'paycheck') return 'bg-positive'
  if (e.status === 'paid') return 'bg-muted-foreground'
  return 'bg-destructive'
}

function CalendarCard({
  data,
  month,
  min,
  max,
  onMonth,
}: {
  data: Recurring
  month: string
  min: string
  max: string
  onMonth: (m: string) => void
}) {
  const entries = byDate(data.calendar)
  const weeks = calendarWeeks(month)
  const isCurrent = month === min
  return (
    <Card>
      <CardHeader>
        <CardTitle>Bills calendar</CardTitle>
        <CardDescription>
          {isCurrent
            ? `${formatCents(data.paid_cents)} paid · ${formatCents(data.due_cents)} still due this month`
            : `${formatCents(data.due_cents)} expected in ${formatMonth(month)}`}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
          <MonthPicker month={month} onChange={onMonth} min={min} max={max} />
          <ul className="text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-xs" aria-label="Legend">
            <Legend className="bg-muted-foreground">Paid</Legend>
            <Legend className="bg-destructive">Due or late</Legend>
            <Legend className="bg-positive">Payday</Legend>
          </ul>
        </div>

        <div role="group" aria-label={`${formatMonth(month)} calendar`} className="overflow-hidden rounded-md border">
          <div className="bg-muted/50 text-muted-foreground grid grid-cols-7 text-center text-xs" aria-hidden="true">
            {weekdays.map((d) => (
              <div key={d} className="py-1.5">
                {d}
              </div>
            ))}
          </div>
          {weeks.map((week, i) => (
            <div key={i} className="grid grid-cols-7 border-t">
              {week.map((day, j) => (
                <DayCell key={day ?? `pad-${j}`} day={day} today={data.today} entries={day ? (entries.get(day) ?? []) : []} />
              ))}
            </div>
          ))}
        </div>

        {/* On a phone the cells only fit dots, so the details are listed below. */}
        <ol className="space-y-2 sm:hidden" aria-label="Payments by day">
          {[...entries].map(([day, list]) => (
            <li key={day} className="text-sm">
              <p className="text-muted-foreground text-xs font-medium">{formatDay(day)}</p>
              <ul className="space-y-1">
                {list.map((e, k) => (
                  <li key={k} className={cn('flex items-center justify-between gap-2 rounded px-2 py-1 text-xs', entryTone(e))}>
                    <span className="flex min-w-0 items-center gap-1">
                      {e.status === 'paid' && <Check className="size-3 shrink-0" aria-hidden="true" />}
                      <span className="truncate">{e.name}</span>
                      {e.status === 'late' && <span className="shrink-0 font-medium">late</span>}
                    </span>
                    <span className="shrink-0 tabular-nums">{formatCents(e.amount_cents)}</span>
                  </li>
                ))}
              </ul>
            </li>
          ))}
          {entries.size === 0 && <li className="text-muted-foreground text-sm">Nothing this month.</li>}
        </ol>
      </CardContent>
    </Card>
  )
}

function Legend({ className, children }: { className: string; children: React.ReactNode }) {
  return (
    <li className="flex items-center gap-1.5">
      <span className={cn('size-2 rounded-full', className)} aria-hidden="true" />
      {children}
    </li>
  )
}

function DayCell({ day, today, entries }: { day: string | null; today: string; entries: BillEntry[] }) {
  if (!day) return <div className="bg-muted/30 min-h-12 border-l first:border-l-0 sm:min-h-24" />
  const isToday = day === today
  return (
    <div className="min-h-12 min-w-0 space-y-1 border-l p-1 first:border-l-0 sm:min-h-24">
      <span
        className={cn(
          'inline-flex size-5 items-center justify-center rounded-full text-[11px] tabular-nums',
          isToday ? 'bg-primary text-primary-foreground font-semibold' : 'text-muted-foreground',
        )}
        aria-label={isToday ? `${formatDay(day)}, today` : formatDay(day)}
      >
        {Number(day.slice(8))}
      </span>
      {entries.length > 0 && (
        <>
          <div className="flex flex-wrap gap-0.5 sm:hidden" aria-hidden="true">
            {entries.map((e, k) => (
              <span key={k} className={cn('size-1.5 rounded-full', dotTone(e))} />
            ))}
          </div>
          <ul className="hidden space-y-0.5 sm:block">
            {entries.map((e, k) => (
              <li
                key={k}
                className={cn('rounded px-1 py-0.5 text-[11px] leading-tight', entryTone(e))}
                title={describe(e)}
                aria-label={describe(e)}
              >
                <span className="flex items-center gap-0.5">
                  {e.status === 'paid' && <Check className="size-3 shrink-0" aria-hidden="true" />}
                  <span className="truncate">{e.name}</span>
                </span>
                <span className="block tabular-nums">{formatCents(e.amount_cents)}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  )
}

function BillsCard({
  data,
  ticked,
  onToggle,
  onClear,
}: {
  data: Recurring
  ticked: ReadonlySet<string>
  onToggle: (id: string, on: boolean) => void
  onClear: () => void
}) {
  const dismissal = useBillDismissal()
  const sum = whatIf(data.bills, ticked)
  return (
    <Card>
      <CardHeader>
        <CardTitle>Bills & subscriptions</CardTitle>
        <CardDescription>
          Largest first. Tick bills to see what you'd keep in a year without them. Something here that isn't a bill?
          Mark it "Not a bill".
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        {data.bills.length === 0 ? (
          <EmptyState icon={CalendarClock} title="No recurring payments yet">
            A bill shows up here after three payments to the same merchant at a steady pace (two for yearly ones).
          </EmptyState>
        ) : (
          <ul className="divide-border divide-y" aria-label="Bills">
            {data.bills.map((b) => (
              <BillRow
                key={b.id}
                b={b}
                today={data.today}
                ticked={ticked.has(b.id)}
                busy={dismissal.isPending}
                onToggle={(on) => onToggle(b.id, on)}
                onDismiss={() => dismissal.mutate({ id: b.id, dismissed: true })}
              />
            ))}
          </ul>
        )}
        {dismissal.error && (
          <p className="text-destructive text-sm" role="alert">
            {dismissal.error instanceof ApiError ? dismissal.error.message : "Couldn't update the bill."}
          </p>
        )}
        {sum.count > 0 && (
          <div
            className="bg-positive/10 flex flex-wrap items-center justify-between gap-2 rounded-md px-3 py-2 text-sm"
            role="status"
          >
            <p>
              Without {sum.count === 1 ? 'this bill' : `these ${sum.count} bills`}, you'd keep{' '}
              <span className="text-positive font-semibold tabular-nums">{formatCents(sum.yearly)}</span> a year (
              <span className="tabular-nums">{formatCents(sum.monthly)}</span> a month).
            </p>
            <Button variant="ghost" size="sm" onClick={onClear}>
              Clear
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  )
}

function BillRow({
  b,
  today,
  ticked,
  busy,
  onToggle,
  onDismiss,
}: {
  b: Bill
  today: string
  ticked: boolean
  busy: boolean
  onToggle: (on: boolean) => void
  onDismiss: () => void
}) {
  const overdue = b.next_date < today
  return (
    <li className="flex items-start gap-3 py-3" aria-label={b.name}>
      <input
        type="checkbox"
        className="accent-primary mt-1 size-4 shrink-0"
        checked={ticked}
        onChange={(e) => onToggle(e.target.checked)}
        aria-label={`Without ${b.name}`}
      />
      <div className="min-w-0 flex-1 space-y-0.5">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
          {b.category && (
            <CategoryIcon icon={b.category.icon} color={b.category.color} className="text-sm" />
          )}
          <span className="[overflow-wrap:anywhere]">{b.name}</span>
          {b.varies && (
            <Badge variant="secondary" className="px-1.5 py-0 text-[10px]">
              Varies
            </Badge>
          )}
        </p>
        <p className="text-muted-foreground text-xs tabular-nums">
          {cadenceLabel(b.cadence)} · usually {formatCents(b.typical_cents)}
          {b.category && ` · ${b.category.name}`}
        </p>
        <p className={cn('text-xs', overdue ? 'text-destructive' : 'text-muted-foreground')}>
          {overdue ? `Expected ${formatDay(b.next_date)}, not paid yet` : `Next ${formatDay(b.next_date)}`}
        </p>
      </div>
      <div className="shrink-0 text-right">
        <p className="text-sm font-medium tabular-nums">{formatCents(b.monthly_cents)}/mo</p>
        <p className="text-muted-foreground text-xs tabular-nums">{formatCents(b.yearly_cents)}/yr</p>
        <Button
          variant="ghost"
          size="sm"
          className="text-muted-foreground -mr-2 h-7 px-2 text-xs"
          disabled={busy}
          onClick={onDismiss}
          aria-label={`${b.name} is not a bill`}
        >
          <EyeOff className="size-3.5" />
          Not a bill
        </Button>
      </div>
    </li>
  )
}

function DismissedCard({ data }: { data: Recurring }) {
  const dismissal = useBillDismissal()
  return (
    <Card>
      <CardHeader>
        <CardTitle>Not bills</CardTitle>
        <CardDescription>Hidden from your bills and the calendar. Restore one if it is a bill after all.</CardDescription>
      </CardHeader>
      <CardContent>
        <ul className="divide-border divide-y" aria-label="Not bills">
          {data.dismissed.map((d) => (
            <li key={d.id} className="flex items-center justify-between gap-3 py-2" aria-label={d.name}>
              <span className="min-w-0 text-sm [overflow-wrap:anywhere]">{d.name}</span>
              <Button
                variant="ghost"
                size="sm"
                disabled={dismissal.isPending}
                onClick={() => dismissal.mutate({ id: d.id, dismissed: false })}
                aria-label={`Restore ${d.name}`}
              >
                <RotateCcw className="size-3.5" />
                Restore
              </Button>
            </li>
          ))}
        </ul>
        {dismissal.error && (
          <p className="text-destructive mt-2 text-sm" role="alert">
            {dismissal.error instanceof ApiError ? dismissal.error.message : "Couldn't restore it."}
          </p>
        )}
      </CardContent>
    </Card>
  )
}
