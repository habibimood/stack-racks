import { Pencil, Plus, Tags, Trash2, Wand2 } from 'lucide-react'
import { useState } from 'react'

import { ApiError, type Schemas } from '@/api/client'
import {
  useCategories,
  useDeleteCategory,
  useDeleteRule,
  useRules,
  useUpdateCategory,
  useUpdateRule,
} from '@/api/queries'
import { CategoryDialog } from '@/components/categories/category-dialog'
import { TagsCard } from '@/components/categories/tags-card'
import { ColorPicker } from '@/components/color-picker'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { IconPicker } from '@/components/icon-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { CategoryItems } from '@/components/category-items'
import { Select, SelectContent, SelectTrigger, SelectValue } from '@/components/ui/select'

type Category = Schemas['Category']
type Rule = Schemas['Rule']

const groups: { kind: Schemas['CategoryKind']; title: string; description: string }[] = [
  { kind: 'expense', title: 'Expenses', description: 'Count as spending in reports and budgets.' },
  { kind: 'income', title: 'Income', description: 'Count as income.' },
  {
    kind: 'transfer',
    title: 'Transfers',
    description:
      "Moves between your linked accounts don't count. Payments to unlinked cards and money sent to people count as spending.",
  },
]

const errorText = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback)

export function CategoriesPage() {
  const { data, isPending, error, refetch } = useCategories()
  const update = useUpdateCategory()
  const remove = useDeleteCategory()

  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Category | null>(null)
  const [deleting, setDeleting] = useState<Category | null>(null)

  if (isPending) return <LoadingState />
  if (error) return <ErrorState error={error} onRetry={() => refetch()} />
  if (data.length === 0) return <EmptyState icon={Tags} title="No categories" />

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <p className="text-muted-foreground max-w-prose text-sm">
          Rename any category and pick its color and icon; they're used everywhere. Categories you create can also
          change type or be deleted.
        </p>
        <Button onClick={() => setCreating(true)}>
          <Plus />
          New category
        </Button>
      </div>
      {update.error && (
        <Alert variant="destructive">
          <AlertDescription>{errorText(update.error, "Couldn't save the change.")}</AlertDescription>
        </Alert>
      )}
      <div className="grid gap-6 lg:grid-cols-2">
        {groups.map((g) => {
          const list = data.filter((c) => c.kind === g.kind)
          if (list.length === 0) return null
          return (
            <Card key={g.kind} className={g.kind === 'expense' ? 'lg:row-span-2' : undefined}>
              <CardHeader>
                <CardTitle>{g.title}</CardTitle>
                <CardDescription>{g.description}</CardDescription>
              </CardHeader>
              <CardContent>
                <ul className="divide-border divide-y" aria-label={g.title}>
                  {list.map((c) => (
                    <CategoryRow
                      key={c.id}
                      category={c}
                      saving={update.isPending && update.variables?.id === c.id}
                      onColor={(color) => update.mutate({ id: c.id, body: { color } })}
                      onIcon={(icon) => update.mutate({ id: c.id, body: { icon } })}
                      onEdit={() => setEditing(c)}
                      onDelete={() => {
                        remove.reset()
                        setDeleting(c)
                      }}
                    />
                  ))}
                </ul>
              </CardContent>
            </Card>
          )
        })}
      </div>

      <RulesCard categories={data} />
      <TagsCard />

      <CategoryDialog open={creating} onOpenChange={setCreating} />
      <CategoryDialog
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
        category={editing ?? undefined}
      />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={`Delete “${deleting?.name ?? ''}”?`}
        confirmLabel="Delete category"
        pending={remove.isPending}
        error={remove.error ? errorText(remove.error, "Couldn't delete the category.") : null}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
      >
        This can't be undone. A category can only be deleted once no transactions or rules use it.
      </ConfirmDialog>
    </div>
  )
}

function CategoryRow({
  category: c,
  saving,
  onColor,
  onIcon,
  onEdit,
  onDelete,
}: {
  category: Category
  saving: boolean
  onColor: (color: string) => void
  onIcon: (icon: string) => void
  onEdit: () => void
  onDelete: () => void
}) {
  return (
    <li className="flex items-center gap-3 py-2">
      <ColorPicker color={c.color} label={`Color for ${c.name}`} disabled={saving} onChange={onColor} />
      <IconPicker icon={c.icon} color={c.color} label={`Icon for ${c.name}`} disabled={saving} onChange={onIcon} />
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm">{c.name}</span>
        {c.default_name && c.default_name !== c.name && (
          <span className="text-muted-foreground block truncate text-xs">Bank name: {c.default_name}</span>
        )}
      </span>
      {c.custom && <Badge variant="secondary">Custom</Badge>}
      <div className="-my-1 flex">
        <Button variant="ghost" size="icon" className="text-muted-foreground size-8" aria-label={`Edit ${c.name}`} onClick={onEdit}>
          <Pencil className="size-3.5" />
        </Button>
        {c.custom && (
          <Button
            variant="ghost"
            size="icon"
            className="text-muted-foreground hover:text-destructive size-8"
            aria-label={`Delete ${c.name}`}
            onClick={onDelete}
          >
            <Trash2 className="size-3.5" />
          </Button>
        )}
      </div>
    </li>
  )
}

function RulesCard({ categories }: { categories: Category[] }) {
  const rules = useRules()
  const update = useUpdateRule()
  const remove = useDeleteRule()
  const [deleting, setDeleting] = useState<Rule | null>(null)

  return (
    <Card>
      <CardHeader>
        <CardTitle>Merchant rules</CardTitle>
        <CardDescription>
          A rule puts every transaction from a merchant, past and future, in one category. A category you pick by
          hand on a transaction still wins.
        </CardDescription>
      </CardHeader>
      <CardContent>
        {rules.isPending ? (
          <LoadingState rows={2} />
        ) : rules.error ? (
          <ErrorState error={rules.error} onRetry={() => rules.refetch()} />
        ) : rules.data.length === 0 ? (
          <EmptyState icon={Wand2} title="No rules yet">
            Create one by ticking “Create a rule” when you change a transaction’s category.
          </EmptyState>
        ) : (
          <>
            {update.error && (
              <p className="text-destructive mb-2 text-sm" role="alert">
                {errorText(update.error, "Couldn't change the rule.")}
              </p>
            )}
            <ul className="divide-border divide-y" aria-label="Merchant rules">
              {rules.data.map((r) => (
                <li key={r.id} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-2.5">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">{r.label}</p>
                    <p className="text-muted-foreground text-xs">
                      {r.transaction_count} {r.transaction_count === 1 ? 'transaction' : 'transactions'}
                    </p>
                  </div>
                  <div className="flex w-full items-center gap-1 sm:w-auto">
                    <Select
                      value={String(r.category.id)}
                      disabled={update.isPending && update.variables?.id === r.id}
                      onValueChange={(v) => update.mutate({ id: r.id, categoryId: Number(v) })}
                    >
                      <SelectTrigger aria-label={`Category for ${r.label}`} className="w-full min-w-0 sm:w-56">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <CategoryItems categories={categories} />
                      </SelectContent>
                    </Select>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="text-muted-foreground hover:text-destructive size-8"
                      aria-label={`Delete rule for ${r.label}`}
                      onClick={() => {
                        remove.reset()
                        setDeleting(r)
                      }}
                    >
                      <Trash2 className="size-3.5" />
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          </>
        )}
      </CardContent>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={`Delete the rule for “${deleting?.label ?? ''}”?`}
        confirmLabel="Delete rule"
        pending={remove.isPending}
        error={remove.error ? errorText(remove.error, "Couldn't delete the rule.") : null}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
      >
        Its transactions go back to the bank’s category. Transactions you categorized by hand keep their category.
      </ConfirmDialog>
    </Card>
  )
}
