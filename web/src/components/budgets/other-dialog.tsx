import { ChevronRight, Plus } from 'lucide-react'

import type { Schemas } from '@/api/client'
import { LoadingState } from '@/components/states'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { CategoryIcon } from '@/components/category-icon'
import { otherSpending } from '@/lib/budget-charts'
import { splitBudgeted, type CategoryBudget } from '@/lib/budgets'
import { formatCents } from '@/lib/money'
import { formatMonth } from '@/lib/month'
import type { Slice } from '@/lib/report-chart'

/**
 * "Other": spending outside the budgeted categories. Each line opens its
 * transactions; every unbudgeted expense category can be given a budget here.
 */
export function OtherDialog({
  open,
  month,
  categories,
  spending,
  totalCents,
  onClose,
  onShow,
  onSetBudget,
}: {
  open: boolean
  month: string
  /** The month budget's categories. */
  categories: CategoryBudget[]
  /** The month report's spending by category; undefined while it loads. */
  spending: Schemas['MonthlyReport']['spending_by_category'] | undefined
  totalCents: number
  onClose: () => void
  onShow: (s: Slice) => void
  onSetBudget: (c: CategoryBudget) => void
}) {
  const lines = spending ? otherSpending(spending, categories) : null
  const listed = new Set(lines?.map((l) => l.slice.categoryId))
  const idle = splitBudgeted(categories)[1].filter((c) => !listed.has(c.category.id))
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="flex max-h-[85vh] flex-col gap-0 overflow-hidden p-0">
        <DialogHeader className="items-center gap-1 border-b px-6 pt-7 pb-5 text-center sm:text-center">
          <p className="text-negative text-3xl font-semibold tabular-nums" aria-label="Other total">
            {formatCents(totalCents)}
          </p>
          <DialogTitle className="text-base">Other</DialogTitle>
          <DialogDescription>{formatMonth(month)} · spending outside your budgets</DialogDescription>
        </DialogHeader>
        <div className="overflow-y-auto px-6 py-2">
          {lines === null ? (
            <div className="py-3">
              <LoadingState rows={2} />
            </div>
          ) : lines.length === 0 ? (
            <p className="text-muted-foreground py-3 text-sm">Nothing spent outside your budgets this month.</p>
          ) : (
            <ul className="divide-border divide-y" aria-label="Other categories">
              {lines.map(({ slice, budgetRow }) => (
                <li key={slice.key} className="flex items-center gap-2 py-1.5">
                  <button
                    type="button"
                    onClick={() => onShow(slice)}
                    className="hover:bg-muted -mx-2 flex min-w-0 flex-1 items-center gap-3 rounded-md px-2 py-1.5 text-left text-sm"
                    aria-label={`${slice.name} transactions`}
                  >
                    <CategoryIcon icon={slice.icon} color={slice.color} className="text-base" />
                    <span className="min-w-0 flex-1 truncate">{slice.name}</span>
                    <span className="tabular-nums">{formatCents(slice.amountCents)}</span>
                    <ChevronRight className="text-muted-foreground size-4 shrink-0" aria-hidden />
                  </button>
                  {budgetRow ? (
                    <SetBudgetButton name={slice.name} onClick={() => onSetBudget(budgetRow)} />
                  ) : (
                    // Keeps amounts lined up; transfers and uncategorized can't take a budget.
                    <span className="w-[4.5rem] shrink-0" aria-hidden />
                  )}
                </li>
              ))}
            </ul>
          )}
          {idle.length > 0 && (
            <details className="py-3 text-sm">
              <summary className="text-muted-foreground cursor-pointer">
                {idle.length} more {idle.length === 1 ? 'category' : 'categories'} with no spending
              </summary>
              <ul className="mt-2 space-y-1">
                {idle.map((c) => (
                  <li key={c.category.id} className="flex items-center gap-3">
                    <CategoryIcon icon={c.category.icon} color={c.category.color} className="text-base" />
                    <span className="min-w-0 flex-1 truncate">{c.category.name}</span>
                    <SetBudgetButton name={c.category.name} onClick={() => onSetBudget(c)} />
                  </li>
                ))}
              </ul>
            </details>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}

function SetBudgetButton({ name, onClick }: { name: string; onClick: () => void }) {
  return (
    <Button
      variant="ghost"
      size="sm"
      className="h-7 w-[4.5rem] shrink-0 px-2 text-xs"
      aria-label={`Set budget for ${name}`}
      onClick={onClick}
    >
      <Plus className="size-3.5" />
      Budget
    </Button>
  )
}
