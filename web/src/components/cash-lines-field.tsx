import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'

import { ApiError, type Schemas } from '@/api/client'
import {
  useCategories,
  useCreateCashLine,
  useDeleteCashEntry,
  useUpdateCashEntry,
  useWithdrawalCash,
} from '@/api/queries'
import { CategoryIcon } from '@/components/category-icon'
import { CategoryItems } from '@/components/category-items'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectTrigger, SelectValue } from '@/components/ui/select'
import { centsToInput, formatCents, parseDollars } from '@/lib/money'
import { formatDay } from '@/lib/month'
import type { CashEntry } from '@/lib/tags'
import { cashRoom, type Transaction } from '@/lib/transactions'

const errorText = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback)

/**
 * The cash spending on a withdrawal: what the cash went on, each line in its
 * own category. Lines count in reports in the withdrawal's month, and only
 * what they leave counts in the withdrawal's own category. Each change is
 * saved right away, apart from the transaction's Save button.
 */
export function CashLinesField({ t }: { t: Transaction }) {
  const lines = useWithdrawalCash(t.id)
  const remove = useDeleteCashEntry()
  const [editing, setEditing] = useState<CashEntry | 'new' | null>(null)
  const list = lines.data ?? []
  const room = cashRoom(
    t,
    list.map((l) => l.amount_cents),
  )

  return (
    <section className="border-border space-y-3 border-t pt-4" aria-label="Cash spending">
      <div className="space-y-1">
        <h3 className="text-sm font-medium">Cash spending</h3>
        <p className="text-muted-foreground text-xs">
          What you spent this cash on. Each line counts in its category in this withdrawal's month; the rest stays in{' '}
          {t.category?.name ?? 'its category'}. Saved right away.
        </p>
      </div>

      {lines.isPending && <p className="text-muted-foreground text-xs">Loading cash spending…</p>}
      {lines.error && <p className="text-destructive text-xs">Couldn't load the cash spending.</p>}
      {list.length > 0 && (
        <ul className="divide-border divide-y" aria-label="Cash lines">
          {list.map((l) =>
            editing !== 'new' && editing?.id === l.id ? (
              <li key={l.id} className="py-2">
                <CashLineForm t={t} entry={l} room={room + l.amount_cents} onDone={() => setEditing(null)} />
              </li>
            ) : (
              <li key={l.id} className="flex items-start gap-2 py-2">
                <CategoryIcon icon={l.category?.icon} color={l.category?.color} className="mt-0.5 text-base" />
                <div className="min-w-0 flex-1">
                  <p className="text-sm [overflow-wrap:anywhere]">{l.description}</p>
                  <p className="text-muted-foreground text-xs">
                    {l.category?.name ?? 'Uncategorized'} · {formatDay(l.date)}
                    {l.applied_cents < l.amount_cents &&
                      (l.applied_cents === 0
                        ? ' · not counted right now'
                        : ` · ${formatCents(l.applied_cents)} counted`)}
                  </p>
                </div>
                <p className="text-sm tabular-nums">{formatCents(-l.amount_cents, { plusSign: true })}</p>
                <div className="-my-1 flex">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="text-muted-foreground size-7"
                    aria-label={`Edit ${l.description}`}
                    disabled={editing !== null}
                    onClick={() => setEditing(l)}
                  >
                    <Pencil className="size-3.5" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="text-muted-foreground hover:text-destructive size-7"
                    aria-label={`Delete ${l.description}`}
                    disabled={editing !== null || remove.isPending}
                    onClick={() => remove.mutate(l.id)}
                  >
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
              </li>
            ),
          )}
        </ul>
      )}
      {remove.error && (
        <p className="text-destructive text-xs" role="alert">
          {errorText(remove.error, "Couldn't delete the cash spending.")}
        </p>
      )}

      {editing === 'new' ? (
        <CashLineForm t={t} room={room} onDone={() => setEditing(null)} />
      ) : (
        <div className="flex items-center justify-between gap-2">
          <p className="text-muted-foreground text-xs">
            {room > 0 ? `${formatCents(room)} not accounted for` : 'All of it is accounted for.'}
          </p>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={editing !== null || room <= 0 || lines.isPending}
            onClick={() => setEditing('new')}
          >
            <Plus />
            Add cash spending
          </Button>
        </div>
      )}
    </section>
  )
}

/** Adds or edits one cash line; room is the most it can be. */
function CashLineForm({
  t,
  entry,
  room,
  onDone,
}: {
  t: Transaction
  entry?: CashEntry
  room: number
  onDone: () => void
}) {
  const id = useId()
  const categories = useCategories()
  const create = useCreateCashLine()
  const update = useUpdateCashEntry()
  const mutation = entry ? update : create

  const [amount, setAmount] = useState(entry ? centsToInput(entry.amount_cents) : '')
  const [date, setDate] = useState(entry?.date ?? t.date)
  const [description, setDescription] = useState(entry?.description ?? '')
  const [categoryId, setCategoryId] = useState<number | null>(entry?.category?.id ?? null)

  const cents = parseDollars(amount)
  const amountError =
    amount.trim() !== '' && (cents === null || cents <= 0)
      ? 'Enter an amount like 12.50.'
      : cents !== null && cents > room
        ? `At most ${formatCents(room)}.`
        : null
  const valid =
    cents !== null && cents > 0 && cents <= room && date !== '' && description.trim() !== '' && categoryId !== null
  const expenses = (categories.data ?? []).filter((c) => c.kind === 'expense')

  const save = () => {
    if (!valid) return
    if (!entry) {
      create.mutate(
        {
          transactionId: t.id,
          body: {
            date,
            amount_cents: cents,
            description: description.trim(),
            category_id: categoryId,
          },
        },
        { onSuccess: onDone },
      )
      return
    }
    const body: Schemas['CashEntryUpdate'] = {}
    if (date !== entry.date) body.date = date
    if (cents !== entry.amount_cents) body.amount_cents = cents
    if (description.trim() !== entry.description) body.description = description.trim()
    if (categoryId !== (entry.category?.id ?? null)) body.category_id = categoryId
    if (Object.keys(body).length === 0) return onDone()
    update.mutate({ id: entry.id, body }, { onSuccess: onDone })
  }

  return (
    <form
      className="bg-muted/40 space-y-3 rounded-lg p-3"
      aria-label={entry ? 'Edit cash spending' : 'Add cash spending'}
      onSubmit={(e) => {
        e.preventDefault()
        e.stopPropagation()
        save()
      }}
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor={`${id}-amount`}>Amount spent</Label>
          <Input
            id={`${id}-amount`}
            inputMode="decimal"
            placeholder="0.00"
            value={amount}
            autoFocus
            aria-invalid={amountError ? true : undefined}
            disabled={mutation.isPending}
            onChange={(e) => setAmount(e.target.value)}
          />
          {amountError && <p className="text-destructive text-xs">{amountError}</p>}
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={`${id}-date`}>Date</Label>
          <Input
            id={`${id}-date`}
            type="date"
            value={date}
            disabled={mutation.isPending}
            onChange={(e) => setDate(e.target.value)}
          />
        </div>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-description`}>What for</Label>
        <Input
          id={`${id}-description`}
          value={description}
          maxLength={100}
          placeholder="e.g. Taxi"
          disabled={mutation.isPending}
          onChange={(e) => setDescription(e.target.value)}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-category`}>Category</Label>
        <Select
          value={categoryId === null ? '' : String(categoryId)}
          disabled={categories.isPending || mutation.isPending}
          onValueChange={(v) => setCategoryId(Number(v))}
        >
          <SelectTrigger id={`${id}-category`} className="w-full">
            <SelectValue placeholder="Pick a category" />
          </SelectTrigger>
          <SelectContent>
            <CategoryItems categories={expenses} />
          </SelectContent>
        </Select>
      </div>
      {mutation.error && (
        <p className="text-destructive text-xs" role="alert">
          {errorText(mutation.error, "Couldn't save the cash spending.")}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" size="sm" onClick={onDone} disabled={mutation.isPending}>
          Cancel
        </Button>
        <Button type="submit" size="sm" disabled={!valid || mutation.isPending}>
          {mutation.isPending ? 'Saving…' : entry ? 'Save' : 'Add'}
        </Button>
      </div>
    </form>
  )
}
