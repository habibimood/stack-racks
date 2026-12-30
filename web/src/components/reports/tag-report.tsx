import { Banknote, Pencil, Plus, Tag as TagIcon, Trash2 } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import { Link } from 'react-router'

import { ApiError, type Schemas } from '@/api/client'
import {
  useAccounts,
  useCategories,
  useCreateCashEntry,
  useDeleteCashEntry,
  useTagReport,
  useTags,
  useUpdateCashEntry,
} from '@/api/queries'
import { CategoryItems } from '@/components/category-items'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { CategoryList } from '@/components/reports/category-list'
import { CategoryPie } from '@/components/reports/category-pie'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { TransactionRow } from '@/components/transactions/transaction-row'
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
import { fieldClass } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { centsToInput, formatCents, parseDollars } from '@/lib/money'
import { formatDay } from '@/lib/month'
import { countLabel, tagReportSlices, type CashEntry, type TagReport } from '@/lib/tags'
import { cn } from '@/lib/utils'

const errorText = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback)

/**
 * One tag's report: pick the tag and the accounts, optionally add cash. Lists
 * every transaction with the tag (all dates), the total, and each category's
 * share. Cash entries are added and edited here and count nowhere else.
 */
export function TagReportView({ tagId, onTagChange }: { tagId: number | null; onTagChange: (id: number) => void }) {
  const tags = useTags()
  const accounts = useAccounts()
  // Accounts left out of the report; the rest are in.
  const [excluded, setExcluded] = useState<Set<number>>(() => new Set())
  const [includeCash, setIncludeCash] = useState(true)

  const tagList = tags.data ?? []
  const tag = tagList.find((t) => t.id === tagId) ?? tagList[0] ?? null
  const accountList = accounts.data ?? []
  const included = accountList.filter((a) => !excluded.has(a.id)).map((a) => a.id)
  const report = useTagReport(tag?.id ?? null, excluded.size === 0 ? null : included, includeCash)

  if (tags.isPending) return <LoadingState />
  if (tags.error) return <ErrorState error={tags.error} onRetry={() => tags.refetch()} />
  if (!tag) {
    return (
      <EmptyState icon={TagIcon} title="No tags yet">
        Tag transactions on the{' '}
        <Link to="/transactions" className="underline">
          Transactions
        </Link>{' '}
        page, like “New York Trip”, then see everything with that tag here.
      </EmptyState>
    )
  }

  const toggleAccount = (id: number, on: boolean) =>
    setExcluded((prev) => {
      const next = new Set(prev)
      if (on) next.delete(id)
      else next.add(id)
      return next
    })

  return (
    <div className="space-y-6">
      <Card>
        <CardContent className="grid gap-4 sm:grid-cols-[minmax(0,16rem)_minmax(0,1fr)]">
          <div className="space-y-1.5">
            <Label htmlFor="tag-report-tag">Tag</Label>
            <Select value={String(tag.id)} onValueChange={(v) => onTagChange(Number(v))}>
              <SelectTrigger id="tag-report-tag" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {tagList.map((t) => (
                  <SelectItem key={t.id} value={String(t.id)}>
                    {t.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <fieldset className="min-w-0 space-y-1.5">
            <legend className="mb-1.5 text-sm font-medium">Include</legend>
            <div className="flex flex-wrap gap-x-4 gap-y-2 text-sm">
              {accountList.map((a) => {
                const on = !excluded.has(a.id)
                return (
                  <label key={a.id} className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      className="accent-primary size-4"
                      checked={on}
                      // Keep at least one account in the report.
                      disabled={on && included.length === 1}
                      onChange={(e) => toggleAccount(a.id, e.target.checked)}
                    />
                    <span className="size-2.5 rounded-full" style={{ background: a.color }} aria-hidden />
                    {a.mask ? `${a.name} ••${a.mask}` : a.name}
                  </label>
                )
              })}
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  className="accent-primary size-4"
                  checked={includeCash}
                  onChange={(e) => setIncludeCash(e.target.checked)}
                />
                <Banknote className="size-4" aria-hidden />
                Cash
              </label>
            </div>
          </fieldset>
        </CardContent>
      </Card>

      {report.isPending ? (
        <LoadingState />
      ) : report.error ? (
        <ErrorState error={report.error} onRetry={() => report.refetch()} />
      ) : (
        <TagReportBody report={report.data} accounts={accountList} />
      )}
    </div>
  )
}

function TagReportBody({ report, accounts }: { report: TagReport; accounts: Schemas['Account'][] }) {
  const slices = useMemo(() => tagReportSlices(report), [report])
  const accountNames = useMemo(
    () => new Map(accounts.map((a) => [a.id, a.mask ? `${a.name} ••${a.mask}` : a.name])),
    [accounts],
  )
  const totals = [
    { label: 'Total', cents: report.total_cents, tone: 'text-negative' },
    { label: 'From accounts', cents: report.spending_cents, tone: '' },
    ...(report.include_cash ? [{ label: 'Cash', cents: report.cash_cents, tone: '' }] : []),
  ]

  return (
    <>
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
        {totals.map((i) => (
          <Card key={i.label} className="gap-1 py-4">
            <CardContent className="px-4">
              <p className="text-muted-foreground text-xs">{i.label}</p>
              <p className={cn('text-lg font-semibold tabular-nums sm:text-xl', i.tone)}>{formatCents(i.cents)}</p>
            </CardContent>
          </Card>
        ))}
      </div>

      {slices.some((s) => s.share > 0) && (
        <Card>
          <CardHeader>
            <CardTitle>Spending by category</CardTitle>
            <CardDescription>Where “{report.tag.name}” went, counted like your monthly report.</CardDescription>
          </CardHeader>
          <CardContent className="grid items-center gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
            <CategoryPie slices={slices} totalCents={report.total_cents} label="Total spent" />
            <CategoryList slices={slices} />
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle>Transactions</CardTitle>
          <CardDescription>
            {countLabel(report.transactions.length)} tagged “{report.tag.name}”, oldest first. Income and transfers
            between your accounts are listed but don't count.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {report.transactions.length === 0 ? (
            <p className="text-muted-foreground text-sm">No transactions with this tag in the accounts you picked.</p>
          ) : (
            <ul className="divide-border divide-y" aria-label="Tagged transactions">
              {report.transactions.map((t) => (
                <TransactionRow key={t.id} t={t} account={accountNames.get(t.account_id)} showCategory />
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      {report.include_cash && <CashCard tagId={report.tag.id} tagName={report.tag.name} entries={report.cash_entries} />}
    </>
  )
}

function CashCard({ tagId, tagName, entries }: { tagId: number; tagName: string; entries: CashEntry[] }) {
  const [editing, setEditing] = useState<CashEntry | 'new' | null>(null)
  const [deleting, setDeleting] = useState<CashEntry | null>(null)
  const remove = useDeleteCashEntry()

  return (
    <Card>
      <CardHeader className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1.5">
          <CardTitle>Cash</CardTitle>
          <CardDescription>
            Cash you spent for “{tagName}”. It only counts in this report, never in budgets or monthly reports.
          </CardDescription>
        </div>
        <Button variant="outline" size="sm" onClick={() => setEditing('new')}>
          <Plus />
          Add cash
        </Button>
      </CardHeader>
      <CardContent>
        {entries.length === 0 ? (
          <p className="text-muted-foreground text-sm">No cash added yet.</p>
        ) : (
          <ul className="divide-border divide-y" aria-label="Cash entries">
            {entries.map((e) => (
              <li key={e.id} className="flex items-start gap-3 py-3">
                <span
                  className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-lime-500/15 text-lime-600 dark:text-lime-400"
                  aria-hidden
                >
                  <Banknote className="size-4" />
                </span>
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium [overflow-wrap:anywhere]">{e.description}</p>
                  <p className="text-muted-foreground text-xs">
                    {formatDay(e.date)} · Cash{e.category ? ` · ${e.category.name}` : ''}
                  </p>
                  {e.notes && <p className="mt-1 text-xs whitespace-pre-wrap">{e.notes}</p>}
                </div>
                <p className="text-sm font-medium tabular-nums">{formatCents(-e.amount_cents, { plusSign: true })}</p>
                <div className="-my-1 flex">
                  <Button
                    variant="ghost"
                    size="icon"
                    className="text-muted-foreground size-7"
                    aria-label={`Edit ${e.description}`}
                    onClick={() => setEditing(e)}
                  >
                    <Pencil className="size-3.5" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="text-muted-foreground hover:text-destructive size-7"
                    aria-label={`Delete ${e.description}`}
                    onClick={() => {
                      remove.reset()
                      setDeleting(e)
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

      <Dialog open={editing !== null} onOpenChange={(open) => !open && setEditing(null)}>
        <DialogContent>
          {editing !== null && (
            <CashEntryForm
              tagId={tagId}
              entry={editing === 'new' ? undefined : editing}
              onDone={() => setEditing(null)}
            />
          )}
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={`Delete “${deleting?.description ?? ''}”?`}
        confirmLabel="Delete cash entry"
        pending={remove.isPending}
        error={remove.error ? errorText(remove.error, "Couldn't delete the cash entry.") : null}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
      >
        {deleting && `${formatCents(deleting.amount_cents)} on ${formatDay(deleting.date)}. This can't be undone.`}
      </ConfirmDialog>
    </Card>
  )
}

function today(): string {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

function CashEntryForm({ tagId, entry, onDone }: { tagId: number; entry?: CashEntry; onDone: () => void }) {
  const id = useId()
  const create = useCreateCashEntry()
  const update = useUpdateCashEntry()
  const mutation = entry ? update : create

  const [date, setDate] = useState(entry?.date ?? today())
  const [amount, setAmount] = useState(entry ? centsToInput(entry.amount_cents) : '')
  const [description, setDescription] = useState(entry?.description ?? '')
  const [notes, setNotes] = useState(entry?.notes ?? '')
  const [categoryId, setCategoryId] = useState<number | null>(entry?.category?.id ?? null)
  const categories = useCategories()
  const expenses = (categories.data ?? []).filter((c) => c.kind === 'expense')

  const cents = parseDollars(amount)
  const amountError = amount.trim() !== '' && (cents === null || cents <= 0)
  const valid = date !== '' && cents !== null && cents > 0 && description.trim() !== ''
  const newNotes = notes.trim() === '' ? null : notes

  const save = () => {
    if (!valid) return
    if (!entry) {
      create.mutate(
        {
          tagId,
          body: {
            date,
            amount_cents: cents,
            description: description.trim(),
            notes: newNotes,
            ...(categoryId !== null && { category_id: categoryId }),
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
    if (newNotes !== (entry.notes ?? null)) body.notes = newNotes
    if (categoryId !== (entry.category?.id ?? null)) body.category_id = categoryId
    if (Object.keys(body).length === 0) return onDone()
    update.mutate({ id: entry.id, body }, { onSuccess: onDone })
  }

  return (
    <form
      className="space-y-4"
      aria-label={entry ? 'Edit cash' : 'Add cash'}
      onSubmit={(e) => {
        e.preventDefault()
        save()
      }}
    >
      <DialogHeader>
        <DialogTitle>{entry ? 'Edit cash' : 'Add cash'}</DialogTitle>
        <DialogDescription>
          Cash spending counts only in this tag's report. To count cash in budgets and reports, add it to the withdrawal
          it came from.
        </DialogDescription>
      </DialogHeader>
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor={`${id}-amount`}>Amount spent</Label>
          <Input
            id={`${id}-amount`}
            inputMode="decimal"
            placeholder="0.00"
            value={amount}
            autoFocus
            aria-invalid={amountError || undefined}
            disabled={mutation.isPending}
            onChange={(e) => setAmount(e.target.value)}
          />
          {amountError && <p className="text-destructive text-xs">Enter an amount like 12.50.</p>}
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
        <Label htmlFor={`${id}-category`}>Category (optional)</Label>
        <Select
          value={categoryId === null ? 'none' : String(categoryId)}
          disabled={categories.isPending || mutation.isPending}
          onValueChange={(v) => setCategoryId(v === 'none' ? null : Number(v))}
        >
          <SelectTrigger id={`${id}-category`} className="w-full">
            <SelectValue placeholder="No category" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="none">No category</SelectItem>
            <CategoryItems categories={expenses} />
          </SelectContent>
        </Select>
        <p className="text-muted-foreground text-xs">For your records; it still counts in the Cash slice.</p>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-notes`}>Notes</Label>
        <textarea
          id={`${id}-notes`}
          className={cn(fieldClass, 'min-h-16 resize-y')}
          value={notes}
          maxLength={2000}
          disabled={mutation.isPending}
          onChange={(e) => setNotes(e.target.value)}
        />
      </div>
      {mutation.error && (
        <p className="text-destructive text-sm" role="alert">
          {errorText(mutation.error, "Couldn't save the cash entry.")}
        </p>
      )}
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone} disabled={mutation.isPending}>
          Cancel
        </Button>
        <Button type="submit" disabled={!valid || mutation.isPending}>
          {mutation.isPending ? 'Saving…' : entry ? 'Save' : 'Add'}
        </Button>
      </DialogFooter>
    </form>
  )
}
