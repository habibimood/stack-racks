import { useId, useState } from 'react'

import type { Schemas } from '@/api/client'
import { useCategories, useUpdateTransaction } from '@/api/queries'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import type { Transaction } from '@/lib/transactions'
import { cn } from '@/lib/utils'

type Category = Schemas['Category']

const KIND_LABELS: Record<Schemas['CategoryKind'], string> = {
  expense: 'Expenses',
  income: 'Income',
  transfer: 'Transfers',
}

const NOTES_MAX = 2000

// Matches the Input component's look for the native select and textarea.
const fieldClass =
  'border-input dark:bg-input/30 focus-visible:border-ring focus-visible:ring-ring/50 w-full rounded-md border bg-transparent px-3 py-1.5 text-sm shadow-xs outline-none focus-visible:ring-[3px] disabled:opacity-50'

/**
 * Edits what the user may change on a transaction (CLAUDE.md): its category,
 * optionally as a merchant rule, and its notes. Sends only what changed.
 */
export function TransactionEditForm({ t, onDone }: { t: Transaction; onDone: () => void }) {
  const id = useId()
  const categories = useCategories()
  const update = useUpdateTransaction()

  const currentCategory = t.category?.id ?? null
  const [categoryId, setCategoryId] = useState<number | null>(currentCategory)
  const [createRule, setCreateRule] = useState(false)
  const [notes, setNotes] = useState(t.notes ?? '')

  const categoryChanged = categoryId !== null && categoryId !== currentCategory
  const newNotes = notes.trim() === '' ? null : notes.trim()
  const notesChanged = newNotes !== (t.notes ?? null)
  const merchant = t.merchant_name ?? t.description

  const body: Schemas['TransactionUpdate'] = {}
  if (categoryChanged) {
    body.category_id = categoryId
    if (createRule) body.create_rule = true
  }
  if (notesChanged) body.notes = newNotes

  const save = () => {
    if (Object.keys(body).length === 0) return onDone()
    update.mutate({ id: t.id, body }, { onSuccess: onDone })
  }

  const grouped = groupByKind(categories.data ?? [])

  return (
    <form
      className="bg-muted/50 mt-2 space-y-3 rounded-lg border p-3"
      aria-label={`Edit ${t.display_name ?? t.merchant_name ?? t.name}`}
      onSubmit={(e) => {
        e.preventDefault()
        save()
      }}
    >
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-category`}>Category</Label>
        <select
          id={`${id}-category`}
          className={cn(fieldClass, 'h-9')}
          value={categoryId ?? ''}
          disabled={categories.isPending || update.isPending}
          onChange={(e) => setCategoryId(e.target.value ? Number(e.target.value) : null)}
        >
          {currentCategory === null && <option value="">Uncategorized</option>}
          {grouped.map(([kind, list]) => (
            <optgroup key={kind} label={KIND_LABELS[kind]}>
              {list.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
        {categories.error && <p className="text-destructive text-xs">Couldn't load categories.</p>}
      </div>

      {categoryChanged && (
        <label className="flex items-start gap-2 text-sm">
          <input
            type="checkbox"
            className="accent-primary mt-0.5 size-4"
            checked={createRule}
            disabled={update.isPending}
            onChange={(e) => setCreateRule(e.target.checked)}
          />
          <span>
            Create a rule for <span className="font-medium">{merchant}</span>
            <span className="text-muted-foreground block text-xs">
              Applies this category to its past and future transactions.
            </span>
          </span>
        </label>
      )}

      <div className="space-y-1.5">
        <Label htmlFor={`${id}-notes`}>Notes</Label>
        <textarea
          id={`${id}-notes`}
          className={cn(fieldClass, 'min-h-16 resize-y')}
          value={notes}
          maxLength={NOTES_MAX}
          disabled={update.isPending}
          placeholder="Add a note"
          onChange={(e) => setNotes(e.target.value)}
        />
      </div>

      {update.error && (
        <p className="text-destructive text-xs" role="alert">
          {update.error.message || "Couldn't save the changes."}
        </p>
      )}

      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" size="sm" onClick={onDone} disabled={update.isPending}>
          Cancel
        </Button>
        <Button type="submit" size="sm" disabled={update.isPending || Object.keys(body).length === 0}>
          {update.isPending ? 'Saving…' : 'Save'}
        </Button>
      </div>
    </form>
  )
}

function groupByKind(categories: Category[]): [Schemas['CategoryKind'], Category[]][] {
  const order: Schemas['CategoryKind'][] = ['expense', 'income', 'transfer']
  return order
    .map((kind): [Schemas['CategoryKind'], Category[]] => [
      kind,
      categories.filter((c) => c.kind === kind).sort((a, b) => a.name.localeCompare(b.name)),
    ])
    .filter(([, list]) => list.length > 0)
}
