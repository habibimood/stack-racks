import type { ReactNode } from 'react'
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from 'recharts'

import { formatCents } from '@/lib/money'
import { formatShare, type Slice } from '@/lib/report-chart'

import { ChartTooltip, TOOLTIP_WRAPPER_STYLE } from './chart-tooltip'

/** Donut of shares with the month's total (or `center`) in the middle. */
export function CategoryPie({
  slices,
  totalCents,
  label,
  center,
  onSelect,
}: {
  slices: Slice[]
  totalCents: number
  label: string
  /** Replaces the total in the middle. */
  center?: ReactNode
  onSelect?: (key: string) => void
}) {
  const data = slices
    .filter((s) => s.share > 0)
    .map((s) => ({ ...s, detail: `${formatShare(s.share)} of total` }))
  return (
    <div className="relative mx-auto aspect-square w-full max-w-80">
      <ResponsiveContainer width="100%" height="100%">
        <PieChart>
          <Pie
            data={data}
            dataKey="amountCents"
            nameKey="name"
            innerRadius="66%"
            outerRadius="94%"
            paddingAngle={data.length > 1 ? 2 : 0}
            cornerRadius={5}
            stroke="none"
            animationDuration={600}
            onClick={(_, index) => onSelect?.(data[index].key)}
            className={onSelect ? 'cursor-pointer' : undefined}
          >
            {data.map((s) => (
              <Cell key={s.key} fill={s.color} />
            ))}
          </Pie>
          <Tooltip content={<ChartTooltip />} wrapperStyle={TOOLTIP_WRAPPER_STYLE} />
        </PieChart>
      </ResponsiveContainer>
      <div className="pointer-events-none absolute inset-0 z-0 flex flex-col items-center justify-center">
        <span className="text-muted-foreground text-xs">{label}</span>
        {center ?? <span className="text-2xl font-semibold tabular-nums">{formatCents(totalCents)}</span>}
      </div>
    </div>
  )
}
