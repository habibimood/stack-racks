import { formatCents } from '@/lib/money'
import { formatShare, type Slice } from '@/lib/report-chart'

/** The categories behind the chart, largest first (also its accessible form). */
export function CategoryList({ slices, details }: { slices: Slice[]; details?: Map<string, string> }) {
  return (
    <ul className="divide-border divide-y" aria-label="Categories">
      {slices.map((s) => (
        <li key={s.key} className="flex items-center gap-3 py-2.5">
          <span
            className="flex size-9 shrink-0 items-center justify-center rounded-xl"
            style={{ background: `${s.color}2e` }}
            aria-hidden
          >
            <span className="size-3 rounded-full" style={{ background: s.color }} />
          </span>
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-medium">{s.name}</p>
            <p className="text-muted-foreground truncate text-xs">
              {s.transactionCount} {s.transactionCount === 1 ? 'transaction' : 'transactions'}
              {details?.get(s.key) && ` · ${details.get(s.key)}`}
            </p>
          </div>
          <div className="text-right">
            <p className="text-sm font-medium tabular-nums">{formatCents(s.amountCents)}</p>
            <p className="text-muted-foreground text-xs tabular-nums">{formatShare(s.share)}</p>
          </div>
        </li>
      ))}
    </ul>
  )
}
