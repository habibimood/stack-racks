import { formatCents } from '@/lib/money'
import { CategoryIcon } from '@/components/category-icon'
import { formatShare, type Slice } from '@/lib/report-chart'

/** The categories behind the chart, largest first (also its accessible form). */
export function CategoryList({
  slices,
  details,
  onSelect,
}: {
  slices: Slice[]
  details?: Map<string, string>
  /** Opens the category's transactions. */
  onSelect?: (key: string) => void
}) {
  return (
    <ul className="divide-border divide-y" aria-label="Categories">
      {slices.map((s) => (
        <li key={s.key}>
          <button
            type="button"
            className="hover:bg-muted/60 focus-visible:ring-ring -mx-2 flex w-[calc(100%+1rem)] items-center gap-3 rounded-lg px-2 py-2.5 text-left outline-none focus-visible:ring-2 disabled:pointer-events-none"
            onClick={() => onSelect?.(s.key)}
            disabled={!onSelect}
            aria-haspopup="dialog"
          >
          <span
            className="flex size-9 shrink-0 items-center justify-center rounded-xl"
            style={{ background: `${s.color}2e` }}
            aria-hidden
          >
            <CategoryIcon icon={s.icon} color={s.color} className="text-lg" />
          </span>
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-medium">{s.name}</p>
            <p className="text-muted-foreground truncate text-xs">
              {s.countText ?? `${s.transactionCount} ${s.transactionCount === 1 ? 'transaction' : 'transactions'}`}
              {details?.get(s.key) && ` · ${details.get(s.key)}`}
            </p>
          </div>
          <div className="text-right">
            <p className="text-sm font-medium tabular-nums">{formatCents(s.amountCents)}</p>
            <p className="text-muted-foreground text-xs tabular-nums">{formatShare(s.share)}</p>
          </div>
          </button>
        </li>
      ))}
    </ul>
  )
}
