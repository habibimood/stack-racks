import { Bar, BarChart, CartesianGrid, Cell, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

import { TOOLTIP_WRAPPER_STYLE } from '@/components/reports/chart-tooltip'
import type { SavingsFlow } from '@/lib/goals'
import { formatCents, formatDollarsCompact } from '@/lib/money'
import { formatMonth } from '@/lib/month'
import { HEAT } from '@/lib/report-chart'

const shortMonth = new Intl.DateTimeFormat('en-US', { month: 'short', timeZone: 'UTC' })
const label = (month: string) => {
  const [y, m] = month.split('-').map(Number)
  return shortMonth.format(new Date(Date.UTC(y, m - 1, 1)))
}

/** Each month's contribution to savings: green in, red when more came out. */
export function ContributionsChart({ history }: { history: SavingsFlow[] }) {
  const data = history.map((f) => ({ ...f, label: label(f.month) }))
  return (
    <div className="h-56 w-full">
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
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
          <ReferenceLine y={0} stroke="var(--muted-foreground)" />
          <Tooltip content={<FlowTooltip />} wrapperStyle={TOOLTIP_WRAPPER_STYLE} cursor={{ fill: 'var(--muted)' }} />
          <Bar dataKey="contributed_cents" radius={[4, 4, 0, 0]} maxBarSize={32}>
            {data.map((d) => (
              <Cell key={d.month} fill={d.contributed_cents < 0 ? HEAT.over : HEAT.under} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

function FlowTooltip({ active, payload }: { active?: boolean; payload?: ReadonlyArray<{ payload?: SavingsFlow }> }) {
  const d = payload?.[0]?.payload
  if (!active || !d) return null
  return (
    <div className="bg-popover text-popover-foreground space-y-0.5 rounded-lg border px-3 py-2 text-xs opacity-100 shadow-lg">
      <div className="font-medium">{formatMonth(d.month)}</div>
      <div className="tabular-nums">Put in {formatCents(d.deposits_cents)}</div>
      {d.withdrawals_cents > 0 && (
        <div className="text-destructive tabular-nums">Taken out {formatCents(d.withdrawals_cents)}</div>
      )}
      {d.interest_cents > 0 && <div className="text-muted-foreground tabular-nums">Interest {formatCents(d.interest_cents)}</div>}
    </div>
  )
}
