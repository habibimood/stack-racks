import { Bar, BarChart, CartesianGrid, Cell, LabelList, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

import type { Schemas } from '@/api/client'
import { TOOLTIP_WRAPPER_STYLE } from '@/components/reports/chart-tooltip'
import { useIsMobile } from '@/hooks/use-mobile'
import { formatCents, formatDollarsCompact } from '@/lib/money'
import { formatMonth } from '@/lib/month'
import { HEAT } from '@/lib/report-chart'

type TrendPoint = Schemas['MonthlyReport']['trend'][number]

interface Point {
  month: string
  label: string
  income: number
  spending: number
}

const shortMonth = new Intl.DateTimeFormat('en-US', { month: 'short', timeZone: 'UTC' })
const label = (month: string) => {
  const [y, m] = month.split('-').map(Number)
  return shortMonth.format(new Date(Date.UTC(y, m - 1, 1)))
}
// "$4.1K" -> "4.1k" above the bars.
const barLabel = (v: unknown) => (typeof v === 'number' && v > 0 ? formatDollarsCompact(v).replace('$', '').toLowerCase() : '')

/** Income (green) beside spending (red) for each month; click a month to open it. */
export function IncomeExpenseChart({
  trend,
  selected,
  onSelect,
}: {
  trend: TrendPoint[]
  selected: string
  onSelect: (month: string) => void
}) {
  // Amount labels don't fit 24 bars on a phone; the tooltip still has them.
  const labels = !useIsMobile()
  const data: Point[] = trend.map((t) => ({
    month: t.month,
    label: label(t.month),
    income: t.income_cents,
    spending: Math.max(t.spending_cents, 0),
  }))
  const pick = (_: unknown, index: number) => onSelect(data[index].month)
  return (
    <div className="h-64 w-full">
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} margin={{ top: 20, right: 8, bottom: 0, left: 0 }} barGap={2}>
          <CartesianGrid vertical={false} stroke="var(--border)" />
          <XAxis dataKey="label" tickLine={false} axisLine={false} fontSize={12} stroke="var(--muted-foreground)" />
          <YAxis
            tickFormatter={(v: number) => formatDollarsCompact(Math.round(v))}
            tickLine={false}
            axisLine={false}
            width={52}
            fontSize={12}
            stroke="var(--muted-foreground)"
          />
          <Tooltip content={<TrendTooltip />} wrapperStyle={TOOLTIP_WRAPPER_STYLE} cursor={{ fill: 'var(--muted)' }} />
          {(['income', 'spending'] as const).map((key) => (
            <Bar
              key={key}
              dataKey={key}
              name={key === 'income' ? 'Income' : 'Spending'}
              radius={[3, 3, 0, 0]}
              maxBarSize={22}
              className="cursor-pointer"
              onClick={pick}
            >
              {data.map((d) => (
                <Cell
                  key={d.month}
                  fill={key === 'income' ? HEAT.under : HEAT.over}
                  fillOpacity={d.month === selected ? 1 : 0.55}
                />
              ))}
              {labels && (
                <LabelList dataKey={key} position="top" fontSize={10} fill="var(--muted-foreground)" formatter={barLabel} />
              )}
            </Bar>
          ))}
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

function TrendTooltip({ active, payload }: { active?: boolean; payload?: ReadonlyArray<{ payload?: Point }> }) {
  const d = payload?.[0]?.payload
  if (!active || !d) return null
  const net = d.income - d.spending
  return (
    <div className="bg-popover text-popover-foreground rounded-lg border px-3 py-2 text-xs opacity-100 shadow-lg">
      <div className="font-medium">{formatMonth(d.month)}</div>
      <div className="tabular-nums">Income {formatCents(d.income)}</div>
      <div className="tabular-nums">Spending {formatCents(d.spending)}</div>
      <div className={net < 0 ? 'text-destructive' : 'text-positive'}>
        {net < 0 ? `Spent ${formatCents(-net)} more than earned` : `Saved ${formatCents(net)}`}
      </div>
    </div>
  )
}
