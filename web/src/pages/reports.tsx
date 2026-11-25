import { ChartPie, LayoutGrid, Pin } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'

import type { Schemas } from '@/api/client'
import { useMonthBudget, useMonthlyReport, useSettings, useUpdateSettings } from '@/api/queries'
import { CategoryList } from '@/components/reports/category-list'
import { CategoryPie } from '@/components/reports/category-pie'
import { CategoryTransactionsDialog } from '@/components/reports/category-transactions-dialog'
import { CategoryTreemap, type Tile } from '@/components/reports/category-treemap'
import { TagReportView } from '@/components/reports/tag-report'
import { MonthPicker } from '@/components/reports/month-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { formatCents } from '@/lib/money'
import { currentMonth, formatMonth, isMonth } from '@/lib/month'
import { budgetHeat, formatShare, heatLabel, incomeHeat, toSlices, type Slice } from '@/lib/report-chart'
import { cn } from '@/lib/utils'

type Flow = 'spending' | 'income'
type View = Schemas['ReportView']

export function ReportsPage() {
  const [params, setParams] = useSearchParams()
  const tagsMode = params.get('report') === 'tags'
  const tagParam = Number(params.get('tag'))
  const setParam = (key: string, value: string | null) =>
    setParams(
      (p) => {
        if (value === null) p.delete(key)
        else p.set(key, value)
        return p
      },
      { replace: true },
    )

  return (
    <div className="space-y-6">
      <ToggleGroup
        type="single"
        variant="outline"
        value={tagsMode ? 'tags' : 'monthly'}
        onValueChange={(v) => v && setParam('report', v === 'tags' ? 'tags' : null)}
        aria-label="Report"
      >
        <ToggleGroupItem value="monthly" className="px-3">
          Monthly
        </ToggleGroupItem>
        <ToggleGroupItem value="tags" className="px-3">
          By tag
        </ToggleGroupItem>
      </ToggleGroup>
      {tagsMode ? (
        <TagReportView
          tagId={Number.isInteger(tagParam) && tagParam > 0 ? tagParam : null}
          onTagChange={(id) => setParam('tag', String(id))}
        />
      ) : (
        <MonthlyReportView />
      )}
    </div>
  )
}

function MonthlyReportView() {
  const [params, setParams] = useSearchParams()
  const month = isMonth(params.get('month')) ? params.get('month')! : currentMonth()
  const setMonth = (m: string) =>
    setParams(
      (p) => {
        p.set('month', m)
        return p
      },
      { replace: true },
    )

  const [flow, setFlow] = useState<Flow>('spending')
  const [chosenView, setChosenView] = useState<View | null>(null)

  const settings = useSettings()
  const report = useMonthlyReport(month)
  const budget = useMonthBudget(month)
  const saveSettings = useUpdateSettings()

  const savedView = settings.data?.report_view ?? 'pie'
  const view = chosenView ?? savedView

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <MonthPicker month={month} onChange={setMonth} />
        <div className="flex flex-wrap items-center gap-2">
          <ToggleGroup
            type="single"
            variant="outline"
            value={flow}
            onValueChange={(v) => v && setFlow(v as Flow)}
            aria-label="Spending or income"
          >
            <ToggleGroupItem
              value="spending"
              className="data-[state=on]:bg-negative/15 data-[state=on]:text-negative px-3"
            >
              Expenses
            </ToggleGroupItem>
            <ToggleGroupItem
              value="income"
              className="data-[state=on]:bg-positive/15 data-[state=on]:text-positive px-3"
            >
              Income
            </ToggleGroupItem>
          </ToggleGroup>
          <ToggleGroup
            type="single"
            variant="outline"
            value={view}
            onValueChange={(v) => v && setChosenView(v as View)}
            aria-label="Chart"
          >
            <ToggleGroupItem value="pie" aria-label="Pie chart">
              <ChartPie />
            </ToggleGroupItem>
            <ToggleGroupItem value="treemap" aria-label="Squares">
              <LayoutGrid />
            </ToggleGroupItem>
          </ToggleGroup>
          {settings.isSuccess && view !== savedView && (
            <Button
              variant="ghost"
              size="sm"
              disabled={saveSettings.isPending}
              onClick={() => saveSettings.mutate({ report_view: view })}
            >
              <Pin />
              Set as default
            </Button>
          )}
        </div>
      </div>

      {report.isPending ? (
        <LoadingState />
      ) : report.error ? (
        <ErrorState error={report.error} onRetry={() => report.refetch()} />
      ) : (
        <>
          <Totals totals={report.data.totals} />
          <ChartCard
            month={month}
            flow={flow}
            view={view}
            report={report.data}
            budget={flow === 'spending' ? budget.data : undefined}
          />
        </>
      )}
    </div>
  )
}

function Totals({ totals }: { totals: Schemas['ReportTotals'] }) {
  const items = [
    { label: 'Income', cents: totals.income_cents, tone: 'text-positive' },
    { label: 'Spending', cents: totals.spending_cents, tone: 'text-negative' },
    {
      label: 'Net savings',
      cents: totals.net_savings_cents,
      tone: totals.net_savings_cents < 0 ? 'text-negative' : 'text-positive',
    },
    {
      label: 'Net cash flow',
      cents: totals.net_cash_flow_cents,
      tone: totals.net_cash_flow_cents < 0 ? 'text-negative' : 'text-positive',
    },
  ]
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      {items.map((i) => (
        <Card key={i.label} className="gap-1 py-4">
          <CardContent className="px-4">
            <p className="text-muted-foreground text-xs">{i.label}</p>
            <p className={cn('text-lg font-semibold tabular-nums sm:text-xl', i.tone)}>{formatCents(i.cents)}</p>
          </CardContent>
        </Card>
      ))}
    </div>
  )
}

function ChartCard({
  month,
  flow,
  view,
  report,
  budget,
}: {
  month: string
  flow: Flow
  view: View
  report: Schemas['MonthlyReport']
  budget?: Schemas['MonthBudget']
}) {
  const totals = flow === 'spending' ? report.spending_by_category : report.income_by_category
  const totalCents = flow === 'spending' ? report.totals.spending_cents : report.totals.income_cents
  const slices = useMemo(() => toSlices(totals), [totals])
  // The category whose transactions are open; tied to this month and flow so
  // switching either closes it.
  const [open, setOpen] = useState<{ key: string; month: string; flow: Flow } | null>(null)
  const selected =
    open && open.month === month && open.flow === flow ? (slices.find((s) => s.key === open.key) ?? null) : null
  const select = (key: string) => setOpen({ key, month, flow })

  // Budget status per category (spending only); also shown in the list.
  const heat = useMemo(() => {
    const byId = new Map(budget?.categories.map((c) => [c.category.id, c]))
    return new Map(
      slices.map((s) => {
        const b = s.categoryId === null ? undefined : byId.get(s.categoryId)
        return [s.key, budgetHeat(s.amountCents, b?.budgeted_cents)]
      }),
    )
  }, [slices, budget])

  if (!slices.some((s) => s.share > 0)) {
    return (
      <EmptyState icon={view === 'pie' ? ChartPie : LayoutGrid} title={`No ${flow} in ${formatMonth(month)}`}>
        {flow === 'spending'
          ? 'Spending shows up here once transactions for this month are synced.'
          : 'Income shows up here once deposits for this month are synced.'}
      </EmptyState>
    )
  }

  const details =
    flow === 'spending' && budget ? new Map([...heat].map(([k, h]) => [k, heatLabel(h)])) : undefined

  return (
    <Card>
      <CardContent className="space-y-6">
        {view === 'pie' ? (
          <div className="grid items-center gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
            <CategoryPie
              slices={slices}
              totalCents={totalCents}
              label={flow === 'spending' ? 'Total expenses' : 'Total income'}
              onSelect={select}
            />
            <CategoryList slices={slices} details={details} onSelect={select} />
          </div>
        ) : (
          <>
            <CategoryTreemap tiles={toTiles(slices, flow, heat)} onSelect={select} />
            {flow === 'spending' && <HeatLegend />}
            <CategoryList slices={slices} details={details} onSelect={select} />
          </>
        )}
      </CardContent>
      <CategoryTransactionsDialog month={month} flow={flow} slice={selected} onClose={() => setOpen(null)} />
    </Card>
  )
}

function toTiles(slices: Slice[], flow: Flow, heat: Map<string, ReturnType<typeof budgetHeat>>): Tile[] {
  const drawn = slices.filter((s) => s.share > 0)
  const maxShare = Math.max(...drawn.map((s) => s.share))
  return drawn.map((s) => {
    const h = heat.get(s.key)
    return {
      tileKey: s.key,
      name: s.name,
      amountCents: s.amountCents,
      color: s.color,
      fill: flow === 'spending' && h ? h.fill : incomeHeat(s.share, maxShare),
      detail: flow === 'spending' && h ? heatLabel(h) : `${formatShare(s.share)} of income`,
    }
  })
}

function HeatLegend() {
  return (
    <div className="text-muted-foreground flex flex-wrap items-center justify-center gap-x-4 gap-y-1 text-xs">
      <span className="flex items-center gap-1.5">
        <span className="size-2.5 rounded-sm bg-[#22c55e]" /> Under budget
      </span>
      <span className="flex items-center gap-1.5">
        <span className="size-2.5 rounded-sm bg-[#414554]" /> Near budget
      </span>
      <span className="flex items-center gap-1.5">
        <span className="size-2.5 rounded-sm bg-[#ef4444]" /> Over budget
      </span>
      <span className="flex items-center gap-1.5">
        <span className="size-2.5 rounded-sm bg-[#565b68]" /> No budget
      </span>
    </div>
  )
}
