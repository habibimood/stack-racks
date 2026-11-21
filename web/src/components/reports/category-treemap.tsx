import { ResponsiveContainer, Tooltip, Treemap } from 'recharts'

import { formatCents } from '@/lib/money'

import { ChartTooltip, TOOLTIP_WRAPPER_STYLE } from './chart-tooltip'

export type Tile = {
  /** The slice key; React strips `key`, so Recharts passes this through instead. */
  tileKey: string
  name: string
  /** Tile area: the category's amount in cents (positive only). */
  amountCents: number
  /** Tile color (budget heat for spending, green for income). */
  fill: string
  /** Swatch in the tooltip: the category's own color. */
  color: string
  /** Second line on the tile, e.g. "82% of budget". */
  detail: string
}

/** Squares sized by amount, like a market heatmap. */
export function CategoryTreemap({ tiles, onSelect }: { tiles: Tile[]; onSelect?: (key: string) => void }) {
  return (
    <div className="h-80 w-full sm:h-96">
      <ResponsiveContainer width="100%" height="100%">
        <Treemap data={tiles} dataKey="amountCents" nameKey="name" isAnimationActive={false} content={<TileShape onSelect={onSelect} />}>
          <Tooltip content={<ChartTooltip />} wrapperStyle={TOOLTIP_WRAPPER_STYLE} />
        </Treemap>
      </ResponsiveContainer>
    </div>
  )
}

interface TileShapeProps {
  x?: number
  y?: number
  width?: number
  height?: number
  depth?: number
  name?: string
  fill?: string
  amountCents?: number
  detail?: string
  tileKey?: string
  onSelect?: (key: string) => void
}

// Recharts calls this for every node; depth 0 is the root (drawn as nothing).
function TileShape({ x = 0, y = 0, width = 0, height = 0, depth, name, fill, amountCents, detail, tileKey, onSelect }: TileShapeProps) {
  if (depth !== 1) return null
  const showName = width > 56 && height > 30
  const showAmount = width > 56 && height > 48
  const showDetail = width > 90 && height > 66
  const big = width > 160 && height > 100
  const maxChars = Math.max(3, Math.floor((width - 12) / (big ? 9 : 7)))
  const label = name && name.length > maxChars ? `${name.slice(0, maxChars - 1)}…` : name
  const cx = x + width / 2
  const lines = [showName, showAmount, showDetail].filter(Boolean).length
  const lineH = big ? 22 : 16
  const top = y + height / 2 - ((lines - 1) * lineH) / 2
  return (
    <g
      onClick={tileKey && onSelect ? () => onSelect(tileKey) : undefined}
      style={onSelect ? { cursor: 'pointer' } : undefined}
    >
      <rect x={x} y={y} width={width} height={height} rx={4} fill={fill} style={{ stroke: 'var(--card)', strokeWidth: 3 }} />
      {showName && (
        <text x={cx} y={top} textAnchor="middle" dominantBaseline="middle" fill="#fff" fontSize={big ? 15 : 12} fontWeight={600}>
          {label}
        </text>
      )}
      {showAmount && amountCents !== undefined && (
        <text x={cx} y={top + lineH} textAnchor="middle" dominantBaseline="middle" fill="#fff" fontSize={big ? 20 : 13} fontWeight={600}>
          {formatCents(amountCents)}
        </text>
      )}
      {showDetail && (
        <text x={cx} y={top + 2 * lineH} textAnchor="middle" dominantBaseline="middle" fill="#ffffffcc" fontSize={big ? 13 : 11}>
          {detail}
        </text>
      )}
    </g>
  )
}
