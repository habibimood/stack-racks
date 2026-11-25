import { useId, useState } from 'react'

import type { Schemas } from '@/api/client'
import { useCreateCategory, useUpdateCategory } from '@/api/queries'
import { ColorPicker } from '@/components/color-picker'
import { IconPicker } from '@/components/icon-picker'
import { DEFAULT_ICON } from '@/lib/category-icons'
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

type Category = Schemas['Category']
type Kind = Schemas['CategoryKind']

const KINDS: { value: Kind; label: string; hint: string }[] = [
  { value: 'expense', label: 'Expense', hint: 'Counts as spending and can have a budget.' },
  { value: 'income', label: 'Income', hint: 'Counts as income.' },
  { value: 'transfer', label: 'Transfer', hint: 'Moves between your linked accounts; not counted.' },
]

const NAME_MAX = 50

/**
 * Creates a custom category, or edits one (name, kind, color, icon). Built-in
 * categories can be renamed (and reset to their bank name) but keep their kind.
 */
export function CategoryDialog({
  open,
  onOpenChange,
  category,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** The category to edit; omit to create one. */
  category?: Category
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        {/* Remount per open so the fields start from the category each time. */}
        {open && <CategoryForm category={category} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function CategoryForm({ category, onDone }: { category?: Category; onDone: () => void }) {
  const id = useId()
  const create = useCreateCategory()
  const update = useUpdateCategory()
  const mutation = category ? update : create

  const [name, setName] = useState(category?.name ?? '')
  const [kind, setKind] = useState<Kind>(category?.kind ?? 'expense')
  // New categories get the server's next palette color unless one is picked.
  const [color, setColor] = useState<string | null>(category?.color ?? null)
  const [icon, setIcon] = useState(category?.icon ?? DEFAULT_ICON)

  const trimmed = name.trim()
  const builtIn = category !== undefined && !category.custom
  const defaultName = category?.default_name ?? null
  const save = () => {
    if (!trimmed) return
    if (category) {
      const body: Schemas['CategoryUpdate'] = {}
      if (trimmed !== category.name) body.name = trimmed
      if (kind !== category.kind) body.kind = kind
      if (color && color !== category.color) body.color = color
      if (icon !== category.icon) body.icon = icon
      if (Object.keys(body).length === 0) return onDone()
      update.mutate({ id: category.id, body }, { onSuccess: onDone })
    } else {
      const picked = icon !== DEFAULT_ICON ? { icon } : {}
      create.mutate({ name: trimmed, kind, ...picked, ...(color ? { color } : {}) }, { onSuccess: onDone })
    }
  }

  return (
    <form
      className="space-y-4"
      aria-label={category ? `Edit ${category.name}` : 'New category'}
      onSubmit={(e) => {
        e.preventDefault()
        save()
      }}
    >
      <DialogHeader>
        <DialogTitle>{category ? 'Edit category' : 'New category'}</DialogTitle>
        <DialogDescription>
          {category
            ? 'Transactions and rules in this category follow the change.'
            : 'Add your own category to sort transactions the way you think about them.'}
        </DialogDescription>
      </DialogHeader>

      <div className="space-y-1.5">
        <Label htmlFor={`${id}-name`}>Name</Label>
        <div className="flex items-center gap-2">
          <ColorPicker
            color={color ?? '#9ca3af'}
            label={color ? 'Category color' : 'Category color (automatic)'}
            disabled={mutation.isPending}
            onChange={setColor}
          />
          <IconPicker
            icon={icon}
            color={color ?? 'currentColor'}
            label="Category icon"
            disabled={mutation.isPending}
            onChange={setIcon}
          />
          <Input
            id={`${id}-name`}
            value={name}
            maxLength={NAME_MAX}
            autoFocus
            placeholder={defaultName ?? 'e.g. Coffee'}
            disabled={mutation.isPending}
            onChange={(e) => setName(e.target.value)}
          />
        </div>
        {builtIn && defaultName && (
          <div className="text-muted-foreground flex flex-wrap items-center gap-x-2 text-xs">
            <span>The bank calls it {defaultName}. Renaming doesn't change which transactions land here.</span>
            {trimmed !== defaultName && (
              <Button
                type="button"
                variant="link"
                size="sm"
                className="h-auto p-0 text-xs"
                disabled={mutation.isPending}
                onClick={() => setName(defaultName)}
              >
                Reset to {defaultName}
              </Button>
            )}
          </div>
        )}
      </div>

      <div className="space-y-1.5">
        <Label htmlFor={`${id}-kind`}>Type</Label>
        <Select value={kind} disabled={mutation.isPending || builtIn} onValueChange={(v) => setKind(v as Kind)}>
          <SelectTrigger id={`${id}-kind`} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {KINDS.map((k) => (
              <SelectItem key={k.value} value={k.value}>
                {k.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <p className="text-muted-foreground text-xs">
          {KINDS.find((k) => k.value === kind)?.hint}
          {builtIn && ' Built-in categories keep their type.'}
        </p>
      </div>

      {mutation.error && (
        <p className="text-destructive text-sm" role="alert">
          {mutation.error.message}
        </p>
      )}

      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone} disabled={mutation.isPending}>
          Cancel
        </Button>
        <Button type="submit" disabled={mutation.isPending || !trimmed}>
          {mutation.isPending ? 'Saving…' : category ? 'Save' : 'Create'}
        </Button>
      </DialogFooter>
    </form>
  )
}
