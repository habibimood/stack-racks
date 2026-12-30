import { ReceiptText } from 'lucide-react'
import { useState } from 'react'

import { useAccounts, useCategoryTransactions } from '@/api/queries'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { TransactionRow } from '@/components/transactions/transaction-row'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { CategoryIcon } from '@/components/category-icon'
import { formatCents } from '@/lib/money'
import { formatMonth } from '@/lib/month'
import type { Slice } from '@/lib/report-chart'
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
      <DialogContent className="flex max-h-[85vh] flex-col gap-0 overflow-hidden p-0">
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
          <CategoryIcon icon={slice.icon} color={slice.color} className="text-base" />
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
                key={`${t.id}-${t.cash_line?.entry_id ?? ''}`}
                t={t}
                account={accountNames.get(t.account_id)}
                details
              />
            ))}
          </ul>
        )}
      </div>
    </>
  )
}
