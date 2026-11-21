import { useId, useState } from 'react'

import { ApiError } from '@/api/client'
import {
  useClearBudget,
  useClearBudgetOverride,
  useSetBudget,
  useSetBudgetOverride,
} from '@/api/queries'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { scopesFor, SCOPE_LABELS, type BudgetScope, type CategoryBudget, type PeriodStatus } from '@/lib/budgets'
import { centsToInput, formatCents, parseDollars } from '@/lib/money'
import { formatMonth } from '@/lib/month'

const MAX_CENTS = 1_000_000_000

/** Sets or removes one category's budget, for this month, from now on, or for all months. */
export function BudgetDialog({
  row,
  month,
  status,
  onOpenChange,
}: {
  row: CategoryBudget | null
  month: string
  status: PeriodStatus
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={row !== null} onOpenChange={onOpenChange}>
      <DialogContent className="lg:w-[35vw]">
        {row && (
          // Keyed so each open starts from the row's current budget.
          <BudgetForm
            key={`${row.category.id}-${month}`}
            row={row}
            month={month}
            status={status}
            onDone={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function BudgetForm({
  row,
  month,
  status,
  onDone,
}: {
  row: CategoryBudget
  month: string
  status: PeriodStatus
  onDone: () => void
}) {
  const id = useId()
  const scopes = scopesFor(status)
  const [amount, setAmount] = useState(row.budgeted_cents === null ? '' : centsToInput(row.budgeted_cents))
  // A month that already has a one-off budget most likely gets edited as one.
  const [scope, setScope] = useState<BudgetScope>(
    row.override_cents !== null || status === 'past' ? 'this_month' : 'from_now',
  )
  const [touched, setTouched] = useState(false)

  const setDefault = useSetBudget()
  const setOverride = useSetBudgetOverride()
  const clearDefault = useClearBudget()
  const clearOverride = useClearBudgetOverride()
  const mutations = [setDefault, setOverride, clearDefault, clearOverride]
  const pending = mutations.some((m) => m.isPending)
  const failed = mutations.find((m) => m.error)?.error

  const cents = parseDollars(amount)
  const invalid = cents === null || cents > MAX_CENTS
  const categoryId = row.category.id

  const save = () => {
    setTouched(true)
    if (cents === null || invalid) return
    mutations.forEach((m) => m.reset())
    const done = { onSuccess: onDone }
    if (scope === 'this_month') setOverride.mutate({ categoryId, month, amountCents: cents }, done)
    else
      setDefault.mutate(
        { categoryId, body: { amount_cents: cents, applies_from: scope === 'all_months' ? 'all_months' : 'this_month' } },
        done,
      )
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        save()
      }}
    >
      <DialogHeader>
        <DialogTitle>Budget for {row.category.name}</DialogTitle>
        <DialogDescription>
          {formatMonth(month)} · spent {formatCents(row.spent_cents)}
        </DialogDescription>
      </DialogHeader>

      <div className="space-y-1.5">
        <Label htmlFor={`${id}-amount`}>Monthly budget</Label>
        <div className="relative">
          <span className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm">
            $
          </span>
          <Input
            id={`${id}-amount`}
            inputMode="decimal"
            autoComplete="off"
            className="pl-6 tabular-nums"
            placeholder="0.00"
            value={amount}
            disabled={pending}
            aria-invalid={touched && invalid}
            onChange={(e) => setAmount(e.target.value)}
          />
        </div>
        {touched && invalid && (
          <p className="text-destructive text-xs" role="alert">
            Enter an amount like 250 or 249.99 (up to $10,000,000).
          </p>
        )}
      </div>

      <fieldset className="space-y-2">
        <legend className="mb-1.5 text-sm font-medium">Apply to</legend>
        {scopes.map((s) => (
          <label key={s} className="flex items-center gap-2 text-sm">
            <input
              type="radio"
              name={`${id}-scope`}
              className="accent-primary size-4"
              value={s}
              checked={scope === s}
              disabled={pending}
              onChange={() => setScope(s)}
            />
            {SCOPE_LABELS[s]}
          </label>
        ))}
      </fieldset>

      {failed && (
        <p className="text-destructive text-sm" role="alert">
          {failed instanceof ApiError ? failed.message : "Couldn't save the budget."}
        </p>
      )}

      <DialogFooter className="flex-wrap gap-2 sm:justify-between">
        <div className="flex flex-wrap gap-2">
          {row.override_cents !== null && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="text-destructive"
              disabled={pending}
              onClick={() => clearOverride.mutate({ categoryId, month }, { onSuccess: onDone })}
            >
              Remove this month's budget
            </Button>
          )}
          {/* Removing the recurring budget takes effect from the current month,
              so it would change nothing on a past month. */}
          {row.default_cents !== null && status !== 'past' && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="text-destructive"
              disabled={pending}
              onClick={() => clearDefault.mutate(categoryId, { onSuccess: onDone })}
            >
              Remove recurring budget
            </Button>
          )}
        </div>
        <div className="flex gap-2">
          <Button type="button" variant="ghost" size="sm" onClick={onDone} disabled={pending}>
            Cancel
          </Button>
          <Button type="submit" size="sm" disabled={pending}>
            {pending ? 'Saving…' : 'Save'}
          </Button>
        </div>
      </DialogFooter>
    </form>
  )
}
