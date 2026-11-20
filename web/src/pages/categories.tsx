import { Tags } from 'lucide-react'

import type { Schemas } from '@/api/client'
import { useCategories, useUpdateCategoryColor } from '@/api/queries'
import { ColorPicker } from '@/components/color-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { ApiError } from '@/api/client'

type Category = Schemas['Category']

const groups: { kind: Schemas['CategoryKind']; title: string; description: string }[] = [
  { kind: 'expense', title: 'Expenses', description: 'Count as spending in reports and budgets.' },
  { kind: 'income', title: 'Income', description: 'Count as income.' },
  {
    kind: 'transfer',
    title: 'Transfers',
    description: 'Moves between your linked accounts don\'t count. Payments to unlinked cards and money sent to people count as spending.',
  },
]

export function CategoriesPage() {
  const { data, isPending, error, refetch } = useCategories()
  const recolor = useUpdateCategoryColor()

  if (isPending) return <LoadingState />
  if (error) return <ErrorState error={error} onRetry={() => refetch()} />
  if (data.length === 0) return <EmptyState icon={Tags} title="No categories" />

  return (
    <div className="space-y-6">
      <p className="text-muted-foreground text-sm">
        Pick a color for any category; charts use it everywhere. Creating categories and managing merchant rules
        are coming soon.
      </p>
      {recolor.error && (
        <Alert variant="destructive">
          <AlertDescription>
            {recolor.error instanceof ApiError ? recolor.error.message : "Couldn't save the color."}
          </AlertDescription>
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
                <ul className="divide-border divide-y">
                  {list.map((c) => (
                    <CategoryRow
                      key={c.id}
                      category={c}
                      saving={recolor.isPending && recolor.variables?.id === c.id}
                      onColor={(color) => recolor.mutate({ id: c.id, color })}
                    />
                  ))}
                </ul>
              </CardContent>
            </Card>
          )
        })}
      </div>
    </div>
  )
}

function CategoryRow({
  category: c,
  saving,
  onColor,
}: {
  category: Category
  saving: boolean
  onColor: (color: string) => void
}) {
  return (
    <li className="flex items-center gap-3 py-2">
      <ColorPicker color={c.color} label={`Color for ${c.name}`} disabled={saving} onChange={onColor} />
      <span className="flex-1 truncate text-sm">{c.name}</span>
      {c.custom && <Badge variant="secondary">Custom</Badge>}
    </li>
  )
}
