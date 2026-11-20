import { Pencil, ReceiptText } from 'lucide-react'
import { useState } from 'react'

import { useAccounts, useCategoryTransactions } from '@/api/queries'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { TransactionEditForm } from '@/components/transaction-edit-form'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { formatCents } from '@/lib/money'
import { formatDay, formatMonth } from '@/lib/month'
import type { Slice } from '@/lib/report-chart'
import { categorySourceLabel, detailedCategoryLabel, type Transaction } from '@/lib/transactions'
import { cn } from '@/lib/utils'

type Flow = 'spending' | 'income'

/** Popup listing the transactions behind one report category, total on top. */
export function CategoryTransactionsDialog({
  month,
  flow,
  slice,
  onClose,
}: {
  month: string
  flow: Flow
  slice: Slice | null
  onClose: () => void
}) {
  // Keep showing the last category while the popup animates closed; emptying
  // it mid-animation can leave the closed popup stuck over the page.
  const [shown, setShown] = useState(slice)
  if (slice && slice !== shown) setShown(slice)
  const current = slice ?? shown

  return (
    <Dialog open={slice !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="flex max-h-[85vh] flex-col gap-0 overflow-hidden p-0 sm:max-w-xl">
        {current && <Body key={current.key} month={month} flow={flow} slice={current} />}
      </DialogContent>
    </Dialog>
  )
}

function Body({ month, flow, slice }: { month: string; flow: Flow; slice: Slice }) {
  const detail = useCategoryTransactions(month, flow, slice.categoryId)
  const accounts = useAccounts()
  const accountNames = new Map(accounts.data?.map((a) => [a.id, a.mask ? `${a.name} ••${a.mask}` : a.name]))

  const total = detail.data?.total_cents ?? slice.amountCents
  const count = detail.data?.transactions.length ?? slice.transactionCount

  return (
    <>
      <DialogHeader className="items-center gap-1 border-b px-6 pt-7 pb-5 text-center sm:text-center">
        <p
          className={cn(
            'text-3xl font-semibold tabular-nums',
            flow === 'spending' ? 'text-negative' : 'text-positive',
          )}
          aria-label="Category total"
        >
          {formatCents(total)}
        </p>
        <DialogTitle className="flex items-center gap-2 text-base">
          <span className="size-2.5 rounded-full" style={{ background: slice.color }} aria-hidden />
          {slice.name}
        </DialogTitle>
        <DialogDescription>
          {formatMonth(month)} · {count} {count === 1 ? 'transaction' : 'transactions'}
        </DialogDescription>
      </DialogHeader>
      <div className="overflow-y-auto px-6 py-2">
        {detail.isPending ? (
          <div className="py-4">
            <LoadingState rows={3} />
          </div>
        ) : detail.error ? (
          <div className="py-4">
            <ErrorState error={detail.error} onRetry={() => detail.refetch()} />
          </div>
        ) : detail.data.transactions.length === 0 ? (
          <EmptyState icon={ReceiptText} title="No transactions">
            Nothing in this category counts toward {formatMonth(month)}.
          </EmptyState>
        ) : (
          <ul className="divide-border divide-y" aria-label="Transactions">
            {detail.data.transactions.map((t) => (
              <TransactionRow
                key={t.id}
                t={t}
                flow={flow}
                color={slice.color}
                account={accountNames.get(t.account_id)}
              />
            ))}
          </ul>
        )}
      </div>
    </>
  )
}

function TransactionRow({ t, flow, color, account }: { t: Transaction; flow: Flow; color: string; account?: string }) {
  const [editing, setEditing] = useState(false)
  const title = t.display_name ?? t.merchant_name ?? t.name
  const credit = t.amount_cents > 0
  const fields: [string, string][] = []
  if (t.merchant_name && t.merchant_name !== title) fields.push(['Merchant', t.merchant_name])
  if (t.description !== title) fields.push(['Bank description', t.description])
  const detailed = detailedCategoryLabel(t.plaid_category_detailed, t.category?.plaid_primary)
  if (detailed) fields.push(['Bank category', detailed])
  const source = categorySourceLabel(t.category_source)
  if (source) fields.push(['Categorized by', source])
  if (t.authorized_date && t.authorized_date !== t.date) fields.push(['Authorized', formatDay(t.authorized_date)])
  if (t.notes) fields.push(['Notes', t.notes])

  return (
    <li className="flex gap-3 py-3">
      <MerchantMark name={title} logo={t.merchant_logo_url} color={color} />
      <div className="min-w-0 flex-1">
        <div className="flex items-start justify-between gap-3">
          <p className="min-w-0 truncate text-sm font-medium">{title}</p>
          <div className="flex shrink-0 items-center gap-1">
            <p className={cn('text-sm font-medium tabular-nums', credit && 'text-positive')}>
              {formatCents(t.amount_cents, { plusSign: true })}
            </p>
            {!editing && (
              <Button
                variant="ghost"
                size="icon"
                className="text-muted-foreground -my-1 size-7"
                aria-label={`Edit ${title}`}
                onClick={() => setEditing(true)}
              >
                <Pencil className="size-3.5" />
              </Button>
            )}
          </div>
        </div>
        <div className="text-muted-foreground mt-0.5 flex flex-wrap items-center gap-x-1.5 gap-y-1 text-xs">
          <span>{formatDay(t.date)}</span>
          {account && <span>· {account}</span>}
          {t.pending && (
            <Badge variant="outline" className="px-1.5 py-0 text-[10px]">
              Pending
            </Badge>
          )}
          {flow === 'spending' && credit && (
            <Badge variant="outline" className="text-positive px-1.5 py-0 text-[10px]">
              Refund
            </Badge>
          )}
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
        {editing && <TransactionEditForm t={t} onDone={() => setEditing(false)} />}
      </div>
    </li>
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
