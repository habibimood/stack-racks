import { CartesianGrid, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

import { TOOLTIP_WRAPPER_STYLE } from '@/components/reports/chart-tooltip'
import { formatRate, shortMonth, type Insights } from '@/lib/insights'
import { formatCents } from '@/lib/money'
import { formatMonth } from '@/lib/month'

type TrendMonth = Insights['savings']['trend'][number]

interface Point {
  month: string
  label: string
  // Percent, for drawing only (the label comes from rate_bp). Undefined without income: a gap.
  rate?: number
  source: TrendMonth
}

/** The savings rate month by month, with a line at 0%. */
export function SavingsTrendChart({ trend }: { trend: TrendMonth[] }) {
  const data: Point[] = trend.map((t) => ({
    month: t.month,
    label: shortMonth(t.month),
    rate: t.rate_bp === null ? undefined : t.rate_bp / 100,
    source: t,
  }))
  return (
    <div className="h-56 w-full" role="img" aria-label="Savings rate by month">
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
          <CartesianGrid vertical={false} stroke="var(--border)" />
          <XAxis dataKey="label" tickLine={false} axisLine={false} fontSize={12} stroke="var(--muted-foreground)" />
          <YAxis
            tickFormatter={(v: number) => `${Math.round(v)}%`}
            tickLine={false}
            axisLine={false}
            width={44}
            fontSize={12}
            stroke="var(--muted-foreground)"
          />
          <ReferenceLine y={0} stroke="var(--muted-foreground)" strokeDasharray="4 4" />
          <Tooltip content={<TrendTooltip />} wrapperStyle={TOOLTIP_WRAPPER_STYLE} />
          <Line
            dataKey="rate"
            type="monotone"
            stroke="var(--positive)"
            strokeWidth={2}
            dot={{ r: 3, fill: 'var(--positive)' }}
            connectNulls={false}
          />
        </LineChart>
      </ResponsiveContainer>
    </div>
  )
}

function TrendTooltip({ active, payload }: { active?: boolean; payload?: ReadonlyArray<{ payload?: Point }> }) {
  const d = payload?.[0]?.payload
  if (!active || !d) return null
  const s = d.source
  return (
    <div className="bg-popover text-popover-foreground rounded-lg border px-3 py-2 text-xs opacity-100 shadow-lg">
      <div className="font-medium">{formatMonth(d.month)}</div>
      {s.rate_bp === null ? (
        <div className="text-muted-foreground">No income</div>
      ) : (
        <div className="tabular-nums">Saved {formatRate(s.rate_bp)}</div>
      )}
      <div className={s.saved_cents < 0 ? 'text-negative tabular-nums' : 'text-positive tabular-nums'}>
        {formatCents(Math.abs(s.saved_cents))} {s.saved_cents < 0 ? 'more spent than earned' : 'saved'}
      </div>
    </div>
  )
}
