import { Pencil, Tag as TagIcon, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { Link } from 'react-router'

import { ApiError } from '@/api/client'
import { useDeleteTag, useRenameTag, useTags } from '@/api/queries'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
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
import { cleanTagName, countLabel, TAG_NAME_MAX, type Tag } from '@/lib/tags'

const errorText = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback)

/** Tags on the Categories page: rename or delete. New tags come from tagging transactions. */
export function TagsCard() {
  const tags = useTags()
  const remove = useDeleteTag()
  const [renaming, setRenaming] = useState<Tag | null>(null)
  const [deleting, setDeleting] = useState<Tag | null>(null)

  return (
    <Card>
      <CardHeader>
        <CardTitle>Tags</CardTitle>
        <CardDescription>
          Tags group transactions across categories and months, like a trip. Add one by typing a new tag on a
          transaction.
        </CardDescription>
      </CardHeader>
      <CardContent>
        {tags.isPending ? (
          <LoadingState rows={2} />
        ) : tags.error ? (
          <ErrorState error={tags.error} onRetry={() => tags.refetch()} />
        ) : tags.data.length === 0 ? (
          <EmptyState icon={TagIcon} title="No tags yet">
            Edit a transaction and type a tag, or select several on Transactions and tag them together.
          </EmptyState>
        ) : (
          <ul className="divide-border divide-y" aria-label="Tags">
            {tags.data.map((t) => (
              <li key={t.id} className="flex items-center gap-3 py-2">
                <TagIcon className="text-muted-foreground size-4 shrink-0" aria-hidden />
                <div className="min-w-0 flex-1">
                  <Link
                    to={`/reports?report=tags&tag=${t.id}`}
                    className="block truncate text-sm font-medium hover:underline"
                  >
                    {t.name}
                  </Link>
                  <p className="text-muted-foreground text-xs">
                    {countLabel(t.transaction_count)}
                    {t.cash_entry_count > 0 && ` · ${countLabel(t.cash_entry_count, 'cash entry', 'cash entries')}`}
                  </p>
                </div>
                <div className="-my-1 flex">
                  <Button
                    variant="ghost"
                    size="icon"
                    className="text-muted-foreground size-8"
                    aria-label={`Rename ${t.name}`}
                    onClick={() => setRenaming(t)}
                  >
                    <Pencil className="size-3.5" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="text-muted-foreground hover:text-destructive size-8"
                    aria-label={`Delete ${t.name}`}
                    onClick={() => {
                      remove.reset()
                      setDeleting(t)
                    }}
                  >
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </CardContent>

      <Dialog open={renaming !== null} onOpenChange={(open) => !open && setRenaming(null)}>
        <DialogContent>{renaming && <RenameForm tag={renaming} onDone={() => setRenaming(null)} />}</DialogContent>
      </Dialog>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={`Delete the tag “${deleting?.name ?? ''}”?`}
        confirmLabel="Delete tag"
        pending={remove.isPending}
        error={remove.error ? errorText(remove.error, "Couldn't delete the tag.") : null}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
      >
        {deleting && deleteMessage(deleting)}
      </ConfirmDialog>
    </Card>
  )
}

function deleteMessage(t: Tag): string {
  const parts = [`It comes off ${countLabel(t.transaction_count)}; the transactions stay.`]
  if (t.cash_entry_count > 0) {
    parts.push(`Its ${countLabel(t.cash_entry_count, 'cash entry', 'cash entries')} will be deleted.`)
  }
  parts.push("This can't be undone.")
  return parts.join(' ')
}

function RenameForm({ tag, onDone }: { tag: Tag; onDone: () => void }) {
  const id = useId()
  const rename = useRenameTag()
  const [name, setName] = useState(tag.name)
  const cleaned = cleanTagName(name)
  return (
    <form
      className="space-y-4"
      aria-label={`Rename ${tag.name}`}
      onSubmit={(e) => {
        e.preventDefault()
        if (!cleaned) return
        if (cleaned === tag.name) return onDone()
        rename.mutate({ id: tag.id, name: cleaned }, { onSuccess: onDone })
      }}
    >
      <DialogHeader>
        <DialogTitle>Rename tag</DialogTitle>
        <DialogDescription>Its transactions and cash keep the tag under the new name.</DialogDescription>
      </DialogHeader>
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-name`}>Name</Label>
        <Input
          id={`${id}-name`}
          value={name}
          maxLength={TAG_NAME_MAX}
          autoFocus
          disabled={rename.isPending}
          onChange={(e) => setName(e.target.value)}
        />
      </div>
      {rename.error && (
        <p className="text-destructive text-sm" role="alert">
          {errorText(rename.error, "Couldn't rename the tag.")}
        </p>
      )}
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone} disabled={rename.isPending}>
          Cancel
        </Button>
        <Button type="submit" disabled={!cleaned || rename.isPending}>
          {rename.isPending ? 'Saving…' : 'Save'}
        </Button>
      </DialogFooter>
    </form>
  )
}
