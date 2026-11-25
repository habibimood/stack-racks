import { EyeOff, FolderInput, Tag, X } from 'lucide-react'
import { useId, useState } from 'react'

import { ApiError, type Schemas } from '@/api/client'
import { useBulkUpdateTransactions, useCategories } from '@/api/queries'
import { CategoryItems } from '@/components/category-items'
import { TagField } from '@/components/tag-field'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectTrigger, SelectValue } from '@/components/ui/select'
import { bulkSummary, cleanTagName, countLabel } from '@/lib/tags'
import type { Transaction } from '@/lib/transactions'

type Action = 'category' | 'tag' | 'hide'

/**
 * Shown while transactions are selected: set their category or tag, or hide
 * them. Every change is confirmed in a dialog that says what will happen.
 */
export function BulkEditBar({ selected, onClear }: { selected: Transaction[]; onClear: () => void }) {
  const [action, setAction] = useState<Action | null>(null)
  if (selected.length === 0) return null
  return (
    <>
      <div
        role="region"
        aria-label="Bulk edit"
        className="bg-popover text-popover-foreground sticky bottom-4 z-20 flex flex-wrap items-center gap-2 rounded-xl border p-2 pl-4 shadow-lg"
      >
        <p className="mr-auto text-sm font-medium" aria-live="polite">
          {selected.length} selected
        </p>
        <Button variant="outline" size="sm" onClick={() => setAction('category')}>
          <FolderInput />
          Category
        </Button>
        <Button variant="outline" size="sm" onClick={() => setAction('tag')}>
          <Tag />
          Tag
        </Button>
        <Button variant="outline" size="sm" onClick={() => setAction('hide')}>
          <EyeOff />
          Hide
        </Button>
        <Button variant="ghost" size="icon" className="size-8" aria-label="Clear selection" onClick={onClear}>
          <X />
        </Button>
      </div>
      <Dialog open={action !== null} onOpenChange={(open) => !open && setAction(null)}>
        <DialogContent>
          {/* Remount per action so the fields start empty each time. */}
          {action && (
            <BulkForm
              key={action}
              action={action}
              selected={selected}
              onDone={() => {
                setAction(null)
                onClear()
              }}
              onCancel={() => setAction(null)}
            />
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}

const TITLES: Record<Action, string> = {
  category: 'Change category',
  tag: 'Change tag',
  hide: 'Hide transactions',
}

function BulkForm({
  action,
  selected,
  onDone,
  onCancel,
}: {
  action: Action
  selected: Transaction[]
  onDone: () => void
  onCancel: () => void
}) {
  const id = useId()
  const categories = useCategories()
  const bulk = useBulkUpdateTransactions()
  const [categoryId, setCategoryId] = useState<number | null>(null)
  const [tag, setTag] = useState('')

  const ids = selected.map((t) => t.id)
  let body: Schemas['BulkTransactionUpdate'] | null = null
  let summary = ''
  if (action === 'category' && categoryId !== null) {
    const name = categories.data?.find((c) => c.id === categoryId)?.name ?? 'this category'
    body = { transaction_ids: ids, category_id: categoryId }
    summary = bulkSummary(selected, { kind: 'category', categoryId, name })
  } else if (action === 'tag') {
    const name = cleanTagName(tag)
    body = name ? { transaction_ids: ids, tag_name: name } : { transaction_ids: ids, tag_id: null }
    summary = bulkSummary(selected, { kind: 'tag', name })
  } else if (action === 'hide') {
    body = { transaction_ids: ids, hidden: true }
    summary = bulkSummary(selected, { kind: 'hide' })
  }

  return (
    <form
      className="space-y-4"
      aria-label={TITLES[action]}
      onSubmit={(e) => {
        e.preventDefault()
        if (body) bulk.mutate(body, { onSuccess: onDone })
      }}
    >
      <DialogHeader>
        <DialogTitle>{TITLES[action]}</DialogTitle>
        <DialogDescription>
          {countLabel(selected.length)} selected.
          {action === 'category' && ' This doesn’t create merchant rules.'}
        </DialogDescription>
      </DialogHeader>

      {action === 'category' && (
        <div className="space-y-1.5">
          <Label htmlFor={`${id}-category`}>Category</Label>
          <Select
            value={categoryId === null ? '' : String(categoryId)}
            disabled={categories.isPending || bulk.isPending}
            onValueChange={(v) => setCategoryId(Number(v))}
          >
            <SelectTrigger id={`${id}-category`} className="w-full">
              <SelectValue placeholder="Pick a category" />
            </SelectTrigger>
            <SelectContent>
              <CategoryItems categories={categories.data ?? []} />
            </SelectContent>
          </Select>
        </div>
      )}
      {action === 'tag' && (
        <div className="space-y-1.5">
          <Label htmlFor={`${id}-tag`}>Tag</Label>
          <TagField id={`${id}-tag`} value={tag} onChange={setTag} disabled={bulk.isPending} />
          <p className="text-muted-foreground text-xs">Leave it blank to remove their tags.</p>
        </div>
      )}

      {summary && (
        <p className="bg-muted/60 rounded-lg px-3 py-2 text-sm" aria-live="polite">
          {summary}
        </p>
      )}
      {bulk.error && (
        <p className="text-destructive text-sm" role="alert">
          {bulk.error instanceof ApiError ? bulk.error.message : "Couldn't change the transactions."}
        </p>
      )}

      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onCancel} disabled={bulk.isPending}>
          Cancel
        </Button>
        <Button type="submit" disabled={!body || bulk.isPending}>
          {bulk.isPending ? 'Saving…' : `${action === 'hide' ? 'Hide' : 'Change'} ${countLabel(selected.length)}`}
        </Button>
      </DialogFooter>
    </form>
  )
}
