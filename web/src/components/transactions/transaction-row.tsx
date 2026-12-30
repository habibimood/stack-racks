import { Pencil, Tag } from 'lucide-react'
import { useState } from 'react'

import { CashLinesField } from '@/components/cash-lines-field'
import { TransactionEditForm } from '@/components/transaction-edit-form'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { CategoryIcon } from '@/components/category-icon'
import { formatCents } from '@/lib/money'
import { formatDay } from '@/lib/month'
import { UNCATEGORIZED_COLOR } from '@/lib/report-chart'
import {
  cashSummary,
  categorySourceLabel,
  detailedCategoryLabel,
  isCashLinePart,
  isPaybackPart,
  paidBackSummary,
  paybackSummary,
  type Transaction,
} from '@/lib/transactions'
import { cn } from '@/lib/utils'

/**
 * One transaction: name, amount, date, account, and an edit button that opens
 * the edit form in a popup. `details` adds the bank fields (the report popup);
 * `showCategory` adds the category chip (the transactions list). With
 * `onSelectChange`, a checkbox selects the row for bulk edits.
 */
export function TransactionRow({
  t,
  account,
  details = false,
  showCategory = false,
  selected,
  onSelectChange,
}: {
  t: Transaction
  account?: string
  details?: boolean
  showCategory?: boolean
  selected?: boolean
  onSelectChange?: (selected: boolean) => void
}) {
  const [editing, setEditing] = useState(false)
  const bankTitle = t.display_name ?? t.merchant_name ?? t.name
  // A report's copy for one cash line shows the line; it is edited on its
  // withdrawal.
  const line = t.cash_line ?? null
  const title = line ? line.description : bankTitle
  const shownCents = line ? t.counted_cents : t.amount_cents
  const credit = shownCents > 0
  const color = t.category?.color ?? UNCATEGORIZED_COLOR

  const fields: [string, string][] = []
  // With a name of the user's own, keep the bank's name in view.
  if (line) fields.push(['Cash from', `${bankTitle} · ${formatCents(-t.amount_cents)} on ${formatDay(t.date)}`])
  else if (t.display_name) fields.push(['Bank name', t.merchant_name ?? t.description])
  if (details && !line) {
    if (t.merchant_name && t.merchant_name !== title && !t.display_name) fields.push(['Merchant', t.merchant_name])
    // Already shown as "Bank name" when the bank gave no merchant.
    const shownAsBankName = t.display_name && !t.merchant_name
    if (t.description !== title && !shownAsBankName) fields.push(['Bank description', t.description])
    const detailed = detailedCategoryLabel(t.plaid_category_detailed, t.category?.plaid_primary)
    if (detailed) fields.push(['Bank category', detailed])
    const source = categorySourceLabel(t.category_source)
    if (source) fields.push(['Categorized by', source])
    if (t.authorized_date && t.authorized_date !== t.date) fields.push(['Authorized', formatDay(t.authorized_date)])
  }
  const paidBack = paidBackSummary(t)
  if (paidBack) fields.push(['Paid back', paidBack])
  const payback = paybackSummary(t)
  if (payback) fields.push(['Pays back', payback])
  // A tag payback listed under one of the categories it lowers.
  const part = isPaybackPart(t)
  if (part) fields.push(['Counts here', formatCents(t.counted_cents, { plusSign: true })])
  const cash = line ? null : cashSummary(t)
  if (cash) fields.push(['Cash spending', cash])
  if (t.notes) fields.push(['Notes', t.notes])

  return (
    <li className={cn('flex gap-3 py-3', selected && 'bg-primary/5 -mx-2 rounded-lg px-2')}>
      {onSelectChange && (
        <input
          type="checkbox"
          className="accent-primary mt-2.5 size-4 shrink-0"
          checked={selected ?? false}
          aria-label={`Select ${title}`}
          onChange={(e) => onSelectChange(e.target.checked)}
        />
      )}
      <MerchantMark name={title} logo={t.merchant_logo_url} color={color} />
      <div className="min-w-0 flex-1">
        <div className="flex items-start justify-between gap-3">
          <p className="min-w-0 text-sm font-medium [overflow-wrap:anywhere]">{title}</p>
          <div className="flex shrink-0 items-center gap-1">
            <p className={cn('text-sm font-medium tabular-nums', credit && 'text-positive')}>
              {formatCents(shownCents, { plusSign: true })}
            </p>
            {!line && (
              <Button
                variant="ghost"
                size="icon"
                className="text-muted-foreground -my-1 size-7"
                aria-label={`Edit ${title}`}
                aria-haspopup="dialog"
                onClick={() => setEditing(true)}
              >
                <Pencil className="size-3.5" />
              </Button>
            )}
          </div>
        </div>
        <div className="text-muted-foreground mt-0.5 flex flex-wrap items-center gap-x-1.5 gap-y-1 text-xs">
          <span>{formatDay(line ? line.date : t.date)}</span>
          {account && <span>· {account}</span>}
          {showCategory && (
            <>
              <span aria-hidden>·</span>
              <span className="text-foreground/80 flex items-center gap-1">
                <CategoryIcon icon={t.category?.icon} color={color} className="text-sm" />
                <span>{t.category?.name ?? 'Uncategorized'}</span>
              </span>
            </>
          )}
          {t.tag && (
            <Badge variant="secondary" className="gap-1 px-1.5 py-0 text-[10px]">
              <Tag className="size-2.5" aria-hidden />
              <span className="sr-only">Tag: </span>
              {t.tag.name}
            </Badge>
          )}
          {t.pending && <SmallBadge>Pending</SmallBadge>}
          {t.flow === 'spending' && credit && !part && !line && (
            <SmallBadge className="text-positive">Refund</SmallBadge>
          )}
          {isCashLinePart(t) && <SmallBadge>Cash</SmallBadge>}
          {(t.flow === 'payback' || part) && <SmallBadge className="text-positive">Payback</SmallBadge>}
          {t.flow === 'transfer_internal' && <SmallBadge>Transfer · not counted</SmallBadge>}
        </div>
        {fields.length > 0 && (
          <dl className="mt-1.5 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-0.5 text-xs">
            {fields.map(([label, value]) => (
              <div key={label} className="contents">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="break-words whitespace-pre-wrap">{value}</dd>
              </div>
            ))}
          </dl>
        )}
      </div>
      <Dialog open={editing} onOpenChange={setEditing}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Edit transaction</DialogTitle>
            <DialogDescription>
              <span className="text-foreground block font-medium">{title}</span>
              <span>
                {formatCents(t.amount_cents, { plusSign: true })} · {formatDay(t.date)}
              </span>
            </DialogDescription>
          </DialogHeader>
          <TransactionEditForm t={t} onDone={() => setEditing(false)} />
          {t.cash_withdrawal && <CashLinesField t={t} />}
        </DialogContent>
      </Dialog>
    </li>
  )
}

function SmallBadge({ className, children }: { className?: string; children: string }) {
  return (
    <Badge variant="outline" className={cn('px-1.5 py-0 text-[10px]', className)}>
      {children}
    </Badge>
  )
}

/** The merchant's logo from the bank feed, else its initial on the category color. */
function MerchantMark({ name, logo, color }: { name: string; logo?: string | null; color: string }) {
  const [failed, setFailed] = useState(false)
  if (logo && !failed) {
    return (
      <img
        src={logo}
        alt=""
        referrerPolicy="no-referrer"
        className="bg-muted size-9 shrink-0 rounded-xl object-cover"
        onError={() => setFailed(true)}
      />
    )
  }
  return (
    <span
      className="flex size-9 shrink-0 items-center justify-center rounded-xl text-sm font-semibold"
      style={{ background: `${color}2e`, color }}
      aria-hidden
    >
      {name.trim().charAt(0).toUpperCase() || '?'}
    </span>
  )
}
