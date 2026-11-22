import { ArrowDown, ArrowUp, Goal as GoalIcon, Pencil, Plus, Trash2, TriangleAlert } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'

import { ApiError } from '@/api/client'
import { useDeleteGoal, useGoals, useReorderGoals } from '@/api/queries'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { ContributionsChart } from '@/components/goals/contributions-chart'
import { GoalDialog } from '@/components/goals/goal-dialog'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { goalPercent, moved, paceOf, type Goal, type Goals } from '@/lib/goals'
import { formatCents } from '@/lib/money'
import { formatAgo } from '@/lib/relative-time'
import { cn } from '@/lib/utils'

const completedOn = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' })

export function GoalsPage() {
  const { data, isPending, error, refetch } = useGoals()
  // The goal stays set while the dialog animates closed, so its text doesn't flip.
  const [form, setForm] = useState<{ open: boolean; goal: Goal | null }>({ open: false, goal: null })
  const [deleting, setDeleting] = useState<Goal | null>(null)
  const remove = useDeleteGoal()

  if (isPending) return <LoadingState rows={6} />
  if (error) return <ErrorState error={error} onRetry={() => refetch()} />

  const closeDelete = () => {
    setDeleting(null)
    remove.reset()
  }

  return (
    <div className="space-y-6">
      <BalanceCard data={data} />
      <GoalsCard
        data={data}
        onNew={() => setForm({ open: true, goal: null })}
        onEdit={(goal) => setForm({ open: true, goal })}
        onDelete={setDeleting}
      />
      <Card>
        <CardHeader>
          <CardTitle>Contributions</CardTitle>
          <CardDescription>
            Money into savings minus money out, by month. Interest isn't counted. Averaging{' '}
            {formatCents(data.average_contribution_cents)} a month over the last 3 full months.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ContributionsChart history={data.history} />
        </CardContent>
      </Card>
      {data.completed.length > 0 && <CompletedCard goals={data.completed} onDelete={setDeleting} />}

      <GoalDialog
        open={form.open}
        goal={form.goal}
        onOpenChange={(open) => setForm((f) => ({ ...f, open }))}
      />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && closeDelete()}
        title={`Delete ${deleting?.name ?? 'goal'}?`}
        confirmLabel="Delete goal"
        pending={remove.isPending}
        error={remove.error ? (remove.error instanceof ApiError ? remove.error.message : "Couldn't delete the goal.") : null}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: closeDelete })}
      >
        {deleting?.completed_at
          ? `Its ${formatCents(deleting.saved_cents)} stops being set aside and goes to your other goals.`
          : "This can't be undone. Its share of your savings goes to the goals after it."}
      </ConfirmDialog>
    </div>
  )
}

function BalanceCard({ data }: { data: Goals }) {
  const m = data.this_month
  const updated = data.accounts
    .map((a) => a.balance_updated_at)
    .filter((u): u is string => u !== null)
    .sort()[0]
  return (
    <Card>
      <CardHeader>
        <CardTitle>Savings</CardTitle>
        <CardDescription>
          {data.accounts.length === 0 ? (
            <>
              No savings account is linked. Link one on{' '}
              <Link to="/profile" className="underline underline-offset-2">
                Profile
              </Link>{' '}
              to fund your goals.
            </>
          ) : (
            <>
              {data.accounts.map((a) => a.name).join(', ')}
              {updated && ` · balance updated ${formatAgo(updated)}`}
            </>
          )}
        </CardDescription>
        <CardAction className="text-2xl font-semibold tabular-nums">{formatCents(data.balance_cents)}</CardAction>
      </CardHeader>
      <CardContent className="space-y-4">
        {m.withdrawals_cents > 0 && (
          <Alert variant="destructive">
            <TriangleAlert />
            <AlertDescription>
              You took {formatCents(m.withdrawals_cents)} out of savings this month. Your goals lost that progress,
              starting with the lowest priority.
            </AlertDescription>
          </Alert>
        )}
        <dl className="grid grid-cols-2 gap-3 text-sm sm:grid-cols-4" aria-label="This month">
          <Stat label="Put in this month" value={formatCents(m.deposits_cents)} />
          <Stat
            label="Taken out"
            value={formatCents(m.withdrawals_cents)}
            className={cn(m.withdrawals_cents > 0 && 'text-destructive')}
          />
          <Stat label="Interest" value={formatCents(m.interest_cents)} />
          <Stat
            label="Goals need this month"
            value={formatCents(data.needed_this_month_cents)}
            className={cn(
              data.needed_this_month_cents > 0 &&
                (m.contributed_cents >= data.needed_this_month_cents ? 'text-positive' : 'text-destructive'),
            )}
          />
        </dl>
      </CardContent>
    </Card>
  )
}

function Stat({ label, value, className }: { label: string; value: string; className?: string }) {
  return (
    <div>
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className={cn('font-medium tabular-nums', className)}>{value}</dd>
    </div>
  )
}

function GoalsCard({
  data,
  onNew,
  onEdit,
  onDelete,
}: {
  data: Goals
  onNew: () => void
  onEdit: (g: Goal) => void
  onDelete: (g: Goal) => void
}) {
  const reorder = useReorderGoals()
  const goals = data.goals
  return (
    <Card>
      <CardHeader>
        <CardTitle>Goals</CardTitle>
        <CardDescription>Your savings balance fills them from the top. Use the arrows to change the order.</CardDescription>
        <CardAction>
          <Button size="sm" onClick={onNew}>
            <Plus className="size-3.5" />
            New goal
          </Button>
        </CardAction>
      </CardHeader>
      <CardContent>
        {goals.length === 0 ? (
          <EmptyState icon={GoalIcon} title="No open goals">
            Add a goal, like an emergency fund or a trip, to see how your savings get you there.
          </EmptyState>
        ) : (
          <ol className="divide-border divide-y" aria-label="Open goals">
            {goals.map((g, i) => (
              <GoalRow
                key={g.id}
                g={g}
                first={i === 0}
                last={i === goals.length - 1}
                busy={reorder.isPending}
                onMove={(delta) => reorder.mutate(moved(goals, i, delta))}
                onEdit={() => onEdit(g)}
                onDelete={() => onDelete(g)}
              />
            ))}
          </ol>
        )}
        {reorder.error && (
          <p className="text-destructive mt-2 text-sm" role="alert">
            Couldn't change the order.
          </p>
        )}
      </CardContent>
    </Card>
  )
}

function GoalRow({
  g,
  first,
  last,
  busy,
  onMove,
  onEdit,
  onDelete,
}: {
  g: Goal
  first: boolean
  last: boolean
  busy: boolean
  onMove: (delta: number) => void
  onEdit: () => void
  onDelete: () => void
}) {
  const pace = paceOf(g)
  const pct = goalPercent(g)
  return (
    <li className="space-y-2 py-3" aria-label={g.name}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-sm font-medium [overflow-wrap:anywhere]">{g.name}</p>
          <p className="text-muted-foreground text-xs tabular-nums">
            {formatCents(g.saved_cents)} of {formatCents(g.target_cents)} · {formatCents(g.remaining_cents)} to go
          </p>
        </div>
        <div className="flex shrink-0 items-center">
          <IconButton label={`Move ${g.name} up`} disabled={first || busy} onClick={() => onMove(-1)}>
            <ArrowUp />
          </IconButton>
          <IconButton label={`Move ${g.name} down`} disabled={last || busy} onClick={() => onMove(1)}>
            <ArrowDown />
          </IconButton>
          <IconButton label={`Edit ${g.name}`} onClick={onEdit}>
            <Pencil />
          </IconButton>
          <IconButton label={`Delete ${g.name}`} onClick={onDelete}>
            <Trash2 />
          </IconButton>
        </div>
      </div>
      <div
        className="bg-muted h-2 rounded-full"
        role="progressbar"
        aria-label={`${g.name} progress`}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={pct}
      >
        <div className="bg-positive h-full rounded-full" style={{ width: `${pct}%` }} />
      </div>
      <p
        className={cn(
          'text-xs',
          pace.tone === 'good' ? 'text-positive' : pace.tone === 'bad' ? 'text-destructive' : 'text-muted-foreground',
        )}
      >
        {pace.text}
      </p>
    </li>
  )
}

function IconButton({
  label,
  children,
  ...props
}: { label: string; children: React.ReactNode } & Omit<React.ComponentProps<typeof Button>, 'children'>) {
  return (
    <Button variant="ghost" size="icon" className="text-muted-foreground size-8 [&_svg]:size-3.5" aria-label={label} {...props}>
      {children}
    </Button>
  )
}

function CompletedCard({ goals, onDelete }: { goals: Goal[]; onDelete: (g: Goal) => void }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Completed</CardTitle>
        <CardDescription>
          Their money stays set aside. Once you've spent it, delete the goal so your savings count toward the others.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <ul className="divide-border divide-y" aria-label="Completed goals">
          {goals.map((g) => (
            <li key={g.id} className="flex items-center justify-between gap-3 py-2" aria-label={g.name}>
              <div className="min-w-0">
                <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
                  <span className="[overflow-wrap:anywhere]">{g.name}</span>
                  {g.remaining_cents > 0 && (
                    <Badge variant="destructive" className="px-1.5 py-0 text-[10px]">
                      Short {formatCents(g.remaining_cents)}
                    </Badge>
                  )}
                </p>
                <p className="text-muted-foreground text-xs tabular-nums">
                  {formatCents(g.target_cents)}
                  {g.completed_at && ` · completed ${completedOn.format(new Date(g.completed_at))}`}
                </p>
              </div>
              <IconButton label={`Delete ${g.name}`} onClick={() => onDelete(g)}>
                <Trash2 />
              </IconButton>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}
