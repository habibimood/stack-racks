import { useId, useState } from 'react'

import { ApiError } from '@/api/client'
import { useCreateGoal, useUpdateGoal } from '@/api/queries'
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
import { draftOf, goalInput, type Goal } from '@/lib/goals'
import { currentMonth } from '@/lib/month'

/** Creates a goal, or edits an open one (name, target, target month). */
export function GoalDialog({
  open,
  goal,
  onOpenChange,
}: {
  open: boolean
  goal: Goal | null
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="lg:w-[35vw]">
        {/* The content unmounts once closed, so each open starts from the goal as it is. */}
        <GoalForm key={goal?.id ?? 'new'} goal={goal} onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  )
}

function GoalForm({ goal, onDone }: { goal: Goal | null; onDone: () => void }) {
  const id = useId()
  const [draft, setDraft] = useState(() => draftOf(goal ?? undefined))
  const [problem, setProblem] = useState<string | null>(null)
  const create = useCreateGoal()
  const update = useUpdateGoal()
  const pending = create.isPending || update.isPending
  const failed = create.error ?? update.error

  const save = () => {
    const input = goalInput(draft)
    if ('error' in input) {
      setProblem(input.error)
      return
    }
    setProblem(null)
    const done = { onSuccess: onDone }
    if (goal) update.mutate({ id: goal.id, body: input.body }, done)
    else create.mutate(input.body, done)
  }
  const field = (k: keyof typeof draft) => ({
    value: draft[k],
    disabled: pending,
    onChange: (e: React.ChangeEvent<HTMLInputElement>) => setDraft((d) => ({ ...d, [k]: e.target.value })),
  })

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        save()
      }}
    >
      <DialogHeader>
        <DialogTitle>{goal ? `Edit ${goal.name}` : 'New goal'}</DialogTitle>
        <DialogDescription>
          Progress comes from your savings balance, filling goals in order. New goals go last.
        </DialogDescription>
      </DialogHeader>

      <div className="space-y-1.5">
        <Label htmlFor={`${id}-name`}>Name</Label>
        <Input id={`${id}-name`} autoComplete="off" maxLength={100} placeholder="Emergency fund" {...field('name')} />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-amount`}>Target</Label>
        <div className="relative">
          <span className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm">
            $
          </span>
          <Input
            id={`${id}-amount`}
            inputMode="decimal"
            autoComplete="off"
            className="pl-6 tabular-nums"
            placeholder="10000"
            {...field('amount')}
          />
        </div>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-month`}>Reach it by (optional)</Label>
        <Input id={`${id}-month`} type="month" min={currentMonth()} {...field('month')} />
        <p className="text-muted-foreground text-xs">With a month, the goal shows what it needs each month.</p>
      </div>

      {(problem || failed) && (
        <p className="text-destructive text-sm" role="alert">
          {problem ?? (failed instanceof ApiError ? failed.message : "Couldn't save the goal.")}
        </p>
      )}

      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone} disabled={pending}>
          Cancel
        </Button>
        <Button type="submit" disabled={pending}>
          {pending ? 'Saving…' : goal ? 'Save' : 'Add goal'}
        </Button>
      </DialogFooter>
    </form>
  )
}
