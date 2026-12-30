import { useId, useState } from 'react'

import { usePaybackTargets } from '@/api/queries'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { formatCents } from '@/lib/money'
import { formatDay } from '@/lib/month'
import { matchesSearch, type PaybackMode, type Transaction } from '@/lib/transactions'
import { cn } from '@/lib/utils'

/**
 * "Payback for…" on money received from a person: nothing, a purchase it pays
 * back (picked from the server's list, searchable), or its tag. The server
 * decides how much applies; this only picks.
 */
export function PaybackField({
  t,
  tagName,
  mode,
  purchaseId,
  disabled,
  onModeChange,
  onPurchaseChange,
}: {
  t: Transaction
  /** The tag as typed in the form (the payback follows the tag being saved). */
  tagName: string
  mode: PaybackMode
  purchaseId: number | null
  disabled?: boolean
  onModeChange: (mode: PaybackMode) => void
  onPurchaseChange: (id: number) => void
}) {
  const id = useId()
  const hasTag = tagName.trim() !== ''
  return (
    <div className="space-y-1.5">
      <Label htmlFor={`${id}-mode`}>Payback for</Label>
      <Select value={mode} disabled={disabled} onValueChange={(v) => onModeChange(v as PaybackMode)}>
        <SelectTrigger id={`${id}-mode`} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="none">Not a payback</SelectItem>
          <SelectItem value="purchase">A purchase</SelectItem>
          <SelectItem value="tag" disabled={!hasTag}>
            {hasTag ? `The tag “${tagName.trim()}”` : 'Its tag (add a tag first)'}
          </SelectItem>
        </SelectContent>
      </Select>
      <p className="text-muted-foreground text-xs">
        {mode === 'purchase'
          ? 'Lowers that purchase in its own month. Anything over what is left stays received money.'
          : mode === 'tag'
            ? "Lowers the tag's spending, split across its categories, in this month."
            : 'Money received from a person counts in cash flow, not as income.'}
      </p>
      {mode === 'tag' && !hasTag && (
        <p className="text-destructive text-xs" role="alert">
          A tag payback needs a tag.
        </p>
      )}
      {mode === 'purchase' && (
        <PurchasePicker transactionId={t.id} value={purchaseId} disabled={disabled} onChange={onPurchaseChange} />
      )}
    </div>
  )
}

function PurchasePicker({
  transactionId,
  value,
  disabled,
  onChange,
}: {
  transactionId: number
  value: number | null
  disabled?: boolean
  onChange: (id: number) => void
}) {
  const id = useId()
  const [query, setQuery] = useState('')
  const targets = usePaybackTargets(transactionId, true)
  const shown = (targets.data ?? []).filter((o) => matchesSearch(o.transaction, query))

  return (
    <div className="space-y-1.5 pt-1">
      <Label htmlFor={`${id}-search`} className="sr-only">
        Search purchases
      </Label>
      <Input
        id={`${id}-search`}
        value={query}
        placeholder="Search purchases"
        disabled={disabled}
        onChange={(e) => setQuery(e.target.value)}
      />
      {targets.isPending && <p className="text-muted-foreground text-xs">Loading purchases…</p>}
      {targets.error && <p className="text-destructive text-xs">Couldn't load purchases.</p>}
      {targets.data && shown.length === 0 && (
        <p className="text-muted-foreground text-xs">{query ? 'No purchase matches.' : 'No purchases to pick from.'}</p>
      )}
      {shown.length > 0 && (
        <ul aria-label="Purchases" className="max-h-56 divide-y overflow-y-auto rounded-lg border">
          {shown.map(({ transaction: p, remaining_cents }) => {
            const selected = p.id === value
            const name = p.display_name ?? p.merchant_name ?? p.name
            return (
              <li key={p.id}>
                <button
                  type="button"
                  aria-pressed={selected}
                  disabled={disabled}
                  className={cn(
                    'hover:bg-muted/60 flex w-full items-start justify-between gap-3 px-3 py-2 text-left text-sm',
                    selected && 'bg-primary/10',
                  )}
                  onClick={() => onChange(p.id)}
                >
                  <span className="min-w-0">
                    <span className="block font-medium [overflow-wrap:anywhere]">{name}</span>
                    <span className="text-muted-foreground block text-xs">{formatDay(p.date)}</span>
                  </span>
                  <span className="shrink-0 text-right tabular-nums">
                    <span className="block">{formatCents(p.amount_cents)}</span>
                    {remaining_cents !== -p.amount_cents && (
                      <span className="text-muted-foreground block text-xs">{formatCents(remaining_cents)} left</span>
                    )}
                  </span>
                </button>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
