import { CategoryIcon } from '@/components/category-icon'
import { formatCents } from '@/lib/money'

/**
 * Props for every chart's <Tooltip>: the tooltip sits above anything drawn
 * over the chart (like the donut's center total) and is fully opaque.
 */
export const TOOLTIP_WRAPPER_STYLE = { zIndex: 50, opacity: 1, outline: 'none' } as const

// Recharts passes the hovered datum as payload[0].payload.
export interface TooltipDatum {
  name: string
  color: string
  /** A category's icon; charts of accounts have none and show a dot. */
  icon?: string
  amountCents: number
  detail?: string
}

export function ChartTooltip({
  active,
  payload,
}: {
  active?: boolean
  payload?: ReadonlyArray<{ payload?: TooltipDatum }>
}) {
  const d = payload?.[0]?.payload
  if (!active || !d) return null
  return (
    <div className="bg-popover text-popover-foreground rounded-lg border px-3 py-2 text-xs opacity-100 shadow-lg">
      <div className="flex items-center gap-2 font-medium">
        {d.icon ? (
          <CategoryIcon icon={d.icon} color={d.color} className="text-sm" />
        ) : (
          <span className="size-2.5 rounded-full" style={{ background: d.color }} />
        )}
        {d.name}
      </div>
      <div className="mt-0.5 tabular-nums">{formatCents(d.amountCents)}</div>
      {d.detail && <div className="text-muted-foreground">{d.detail}</div>}
    </div>
  )
}
