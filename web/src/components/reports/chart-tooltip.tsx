import { formatCents } from '@/lib/money'

// Recharts passes the hovered datum as payload[0].payload.
export interface TooltipDatum {
  name: string
  color: string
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
    <div className="bg-popover text-popover-foreground rounded-lg border px-3 py-2 text-xs shadow-md">
      <div className="flex items-center gap-2 font-medium">
        <span className="size-2.5 rounded-full" style={{ background: d.color }} />
        {d.name}
      </div>
      <div className="mt-0.5 tabular-nums">{formatCents(d.amountCents)}</div>
      {d.detail && <div className="text-muted-foreground">{d.detail}</div>}
    </div>
  )
}
