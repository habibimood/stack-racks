import { useId, useState } from 'react'

import type { Schemas } from '@/api/client'
import { useCategories, useUpdateTransaction } from '@/api/queries'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { CategoryItems } from '@/components/category-items'
import { fieldClass } from '@/components/ui/field'
import { Select, SelectContent, SelectTrigger, SelectValue } from '@/components/ui/select'
import { PaybackField } from '@/components/payback-field'
import { TagField } from '@/components/tag-field'
import { tagChange } from '@/lib/tags'
import { canBePayback, paybackChange, paybackMode, type PaybackMode, type Transaction } from '@/lib/transactions'
import { cn } from '@/lib/utils'

const NAME_MAX = 100
const NOTES_MAX = 2000

/**
 * Edits what the user may change on a transaction (CLAUDE.md): its display
 * name, its category (optionally as a merchant rule), its tag, its notes, and
 * (on money received from a person) what it pays back. Sends only what changed.
 */
export function TransactionEditForm({ t, onDone }: { t: Transaction; onDone: () => void }) {
  const id = useId()
  const categories = useCategories()
  const update = useUpdateTransaction()

  const currentCategory = t.category?.id ?? null
  const [categoryId, setCategoryId] = useState<number | null>(currentCategory)
  const [createRule, setCreateRule] = useState(false)
  const [notes, setNotes] = useState(t.notes ?? '')
  const [name, setName] = useState(t.display_name ?? '')
  const [tag, setTag] = useState(t.tag?.name ?? '')
  const [payback, setPayback] = useState<PaybackMode>(paybackMode(t))
  const [purchaseId, setPurchaseId] = useState<number | null>(t.payback?.for_transaction?.id ?? null)
  const showPayback = canBePayback(t)

  const categoryChanged = categoryId !== null && categoryId !== currentCategory
  const newNotes = notes.trim() === '' ? null : notes.trim()
  const notesChanged = newNotes !== (t.notes ?? null)
  const merchant = t.merchant_name ?? t.description
  // A blank name clears it, and the merchant or bank text shows again.
  const newName = name.trim() === '' ? null : name.trim()
  const nameChanged = newName !== (t.display_name ?? null)

  const body: Schemas['TransactionUpdate'] = {}
  if (categoryChanged) {
    body.category_id = categoryId
    if (createRule) body.create_rule = true
  }
  if (notesChanged) body.notes = newNotes
  if (nameChanged) body.display_name = newName
  Object.assign(body, tagChange(t.tag, tag))
  if (showPayback) Object.assign(body, paybackChange(t, payback, purchaseId))
  // A tag payback needs the tag; removing the tag ends it on the server.
  const blocked = showPayback && payback === 'tag' && tag.trim() === ''

  const save = () => {
    if (blocked) return
    if (Object.keys(body).length === 0) return onDone()
    update.mutate({ id: t.id, body }, { onSuccess: onDone })
  }

  return (
    <form
      className="space-y-4"
      aria-label={`Edit ${t.display_name ?? t.merchant_name ?? t.name}`}
      onSubmit={(e) => {
        e.preventDefault()
        save()
      }}
    >
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-name`}>Name</Label>
        <Input
          id={`${id}-name`}
          value={name}
          maxLength={NAME_MAX}
          placeholder={merchant}
          disabled={update.isPending}
          onChange={(e) => setName(e.target.value)}
        />
      </div>

      <div className="space-y-1.5">
        <Label htmlFor={`${id}-category`}>Category</Label>
        <Select
          value={categoryId === null ? '' : String(categoryId)}
          disabled={categories.isPending || update.isPending}
          onValueChange={(v) => setCategoryId(Number(v))}
        >
          <SelectTrigger id={`${id}-category`} className="w-full">
            <SelectValue placeholder="Uncategorized" />
          </SelectTrigger>
          <SelectContent>
            <CategoryItems categories={categories.data ?? []} />
          </SelectContent>
        </Select>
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
        <Label htmlFor={`${id}-tag`}>Tag</Label>
        <TagField id={`${id}-tag`} value={tag} onChange={setTag} disabled={update.isPending} />
      </div>

      {showPayback && (
        <PaybackField
          t={t}
          tagName={tag}
          mode={payback}
          purchaseId={purchaseId}
          disabled={update.isPending}
          onModeChange={setPayback}
          onPurchaseChange={setPurchaseId}
        />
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
        <Button type="submit" size="sm" disabled={update.isPending || blocked || Object.keys(body).length === 0}>
          {update.isPending ? 'Saving…' : 'Save'}
        </Button>
      </div>
    </form>
  )
}
