import { Bar, CartesianGrid, Cell, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

import type { Schemas } from '@/api/client'
import { TOOLTIP_WRAPPER_STYLE } from '@/components/reports/chart-tooltip'
import { formatCents, formatDollarsCompact } from '@/lib/money'
import { formatMonth } from '@/lib/month'
import { HEAT } from '@/lib/report-chart'

type HistoryMonth = Schemas['BudgetHistory']['months'][number]

interface Point {
  month: string
  label: string
  // Undefined for months without a budget: no bar, a gap in the line.
  spent?: number
  budget?: number
  remaining: number
}

const shortMonth = new Intl.DateTimeFormat('en-US', { month: 'short', timeZone: 'UTC' })
const label = (month: string) => {
  const [y, m] = month.split('-').map(Number)
  return shortMonth.format(new Date(Date.UTC(y, m - 1, 1)))
}

/** Spent (bars: green under, red over) against budget (line) for each month. */
export function BudgetHistoryChart({
  months,
  selected,
  onSelect,
}: {
  months: HistoryMonth[]
  selected: string
  onSelect: (month: string) => void
}) {
  const data: Point[] = months.map((m) => {
    const budgeted = m.budgeted_cents > 0
    return {
      month: m.month,
      label: label(m.month),
      spent: budgeted ? m.spent_in_budgeted_cents : undefined,
      budget: budgeted ? m.budgeted_cents : undefined,
      remaining: m.remaining_cents,
    }
  })
  return (
    <div className="h-56 w-full">
      <ResponsiveContainer width="100%" height="100%">
        <ComposedChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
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
          <Tooltip content={<HistoryTooltip />} wrapperStyle={TOOLTIP_WRAPPER_STYLE} cursor={{ fill: 'var(--muted)' }} />
          <Bar
            dataKey="spent"
            radius={[4, 4, 0, 0]}
            maxBarSize={32}
            className="cursor-pointer"
            onClick={(_, index) => onSelect(data[index].month)}
          >
            {data.map((d) => (
              <Cell
                key={d.month}
                fill={d.remaining < 0 ? HEAT.over : HEAT.under}
                fillOpacity={d.month === selected ? 1 : 0.6}
              />
            ))}
          </Bar>
          <Line
            dataKey="budget"
            type="stepAfter"
            stroke="var(--foreground)"
            strokeDasharray="4 4"
            strokeWidth={1.5}
            dot={false}
            connectNulls={false}
          />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  )
}

function HistoryTooltip({ active, payload }: { active?: boolean; payload?: ReadonlyArray<{ payload?: Point }> }) {
  const d = payload?.[0]?.payload
  if (!active || !d) return null
  return (
    <div className="bg-popover text-popover-foreground rounded-lg border px-3 py-2 text-xs opacity-100 shadow-lg">
      <div className="font-medium">{formatMonth(d.month)}</div>
      {d.budget === undefined ? (
        <div className="text-muted-foreground">No budget</div>
      ) : (
        <>
          <div className="tabular-nums">
            Spent {formatCents(d.spent ?? 0)} of {formatCents(d.budget)}
          </div>
          <div className={d.remaining < 0 ? 'text-destructive' : 'text-positive'}>
            {formatCents(Math.abs(d.remaining))} {d.remaining < 0 ? 'over' : 'under'}
          </div>
        </>
      )}
    </div>
  )
}
