import { ArrowLeft, ChevronDown, TriangleAlert } from 'lucide-react'
import { useId, useState } from 'react'
import { Link, useNavigate } from 'react-router'

import { ApiError } from '@/api/client'
import { useBudgetBuilder, useGoals, useSaveBudgetBuilder, useUpdateCategory } from '@/api/queries'
import { ErrorState, LoadingState } from '@/components/states'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { CategoryIcon } from '@/components/category-icon'
import {
  amountCents,
  budgetsToSave,
  currentAmounts,
  GROUP_LABELS,
  GROUPS,
  hasBudgets,
  incomeCents,
  initialIncome,
  isUnused,
  planTotals,
  suggestedAmounts,
  TEMPLATES,
  type Amounts,
  type Builder,
  type BuilderCategory,
  type BuilderSave,
  type BudgetGroup,
  type BudgetTemplate,
  type IncomeChoice,
  type IncomeSource,
  type PlanTotals,
} from '@/lib/budget-builder'
import { formatCents } from '@/lib/money'
import { cn } from '@/lib/utils'

const CADENCE: Record<string, string> = { weekly: 'Weekly', biweekly: 'Every 2 weeks', monthly: 'Monthly' }

/**
 * Which server answer the amounts were last filled from. Percent templates
 * depend on the income; zero-based and none don't, so changing the income
 * under them keeps what's typed.
 */
const suggestionKey = (b: Builder) =>
  b.template === '50_30_20' || b.template === '70_20_10' ? `${b.template}:${b.income_cents}` : b.template

export function BudgetBuilderPage() {
  const [template, setTemplate] = useState<BudgetTemplate | null>(null)
  const [requestIncome, setRequestIncome] = useState<number | null>(null)
  const builder = useBudgetBuilder(template, requestIncome)

  const [income, setIncome] = useState<IncomeChoice | null>(null)
  const [amounts, setAmounts] = useState<Amounts>({})
  const [appliedKey, setAppliedKey] = useState<string | null>(null)
  // True while the amounts are the budgets as they stand (editing an existing
  // plan) rather than a template's suggestions.
  const [editing, setEditing] = useState(false)

  // Fill the amounts when the server first answers and whenever the template
  // or income changes the suggestions (adjusting state while rendering, so
  // there's no flash of stale amounts). With budgets already set, the page
  // opens on them; only picking a template replaces them.
  const data = builder.data
  if (data && suggestionKey(data) !== appliedKey) {
    const first = income === null
    const sameTemplate = appliedKey?.split(':')[0] === data.template
    setAppliedKey(suggestionKey(data))
    if (first && hasBudgets(data)) {
      setAmounts(currentAmounts(data))
      setEditing(true)
    } else if (!(editing && sameTemplate)) {
      setAmounts(suggestedAmounts(data))
      setEditing(false)
    }
    if (first) {
      setIncome(initialIncome(data))
      setTemplate(data.template)
      setRequestIncome(data.income_cents)
    }
  }

  if (builder.isPending) return <LoadingState rows={8} />
  if (builder.error || !data) return <ErrorState error={builder.error} onRetry={() => builder.refetch()} />
  if (income === null) return <LoadingState rows={8} />

  const changeIncome = (next: IncomeChoice, commit = true) => {
    setIncome(next)
    const cents = incomeCents(data, next)
    if (commit && cents !== null) setRequestIncome(cents)
  }

  return (
    <BuilderForm
      data={data}
      loading={builder.isPlaceholderData}
      income={income}
      onIncome={changeIncome}
      template={template ?? data.template}
      onTemplate={setTemplate}
      editing={editing}
      onRefill={() => {
        setAmounts(suggestedAmounts(data))
        setEditing(false)
      }}
      amounts={amounts}
      onAmount={(id, v) => setAmounts((a) => ({ ...a, [id]: v }))}
    />
  )
}

function BuilderForm({
  data,
  loading,
  income,
  onIncome,
  template,
  onTemplate,
  editing,
  onRefill,
  amounts,
  onAmount,
}: {
  data: Builder
  loading: boolean
  income: IncomeChoice
  onIncome: (c: IncomeChoice, commit?: boolean) => void
  template: BudgetTemplate
  onTemplate: (t: BudgetTemplate) => void
  editing: boolean
  onRefill: () => void
  amounts: Amounts
  onAmount: (categoryId: number, value: string) => void
}) {
  const totals = planTotals(data.categories, amounts)
  const incomeNow = incomeCents(data, income)
  return (
    <div className="space-y-6 pb-4">
      <div className="space-y-1">
        <Link
          to="/budgets"
          className="text-muted-foreground hover:text-foreground inline-flex items-center gap-1 text-sm"
        >
          <ArrowLeft className="size-3.5" aria-hidden />
          Budgets
        </Link>
        <p className="text-muted-foreground text-sm">
          {editing
            ? 'Change any budget below, or pick a template to start over.'
            : 'Pick your monthly income and a template, then adjust each category.'}{' '}
           Leave a category blank to give it no budget; its spending counts under "Other".
        </p>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <IncomeCard data={data} income={income} onChange={onIncome} />
        <TemplateCard
          template={template}
          onChange={onTemplate}
          editing={editing}
          onRefill={onRefill}
          data={data}
          loading={loading}
        />
      </div>

      {GROUPS.map((g) => (
        <GroupCard
          key={g}
          group={g}
          data={data}
          amounts={amounts}
          totals={totals}
          invalid={totals.invalid}
          incomeCents={incomeNow}
          onAmount={onAmount}
        />
      ))}

      <SummaryBar
        data={data}
        totals={totals}
        incomeCents={incomeNow}
        template={template}
        amounts={amounts}
      />
    </div>
  )
}

function IncomeCard({
  data,
  income,
  onChange,
}: {
  data: Builder
  income: IncomeChoice
  onChange: (c: IncomeChoice, commit?: boolean) => void
}) {
  const id = useId()
  const i = data.income
  const months = data.history_months
  const options: { source: IncomeSource; label: string; cents: number | null }[] = [
    ...(i.planned_cents !== null ? [{ source: 'planned' as const, label: 'Your saved income', cents: i.planned_cents }] : []),
    ...(i.recurring_deposits.length > 0
      ? [{ source: 'recurring' as const, label: 'Recurring deposits', cents: i.recurring_monthly_cents }]
      : []),
    { source: 'average_3', label: '3-month average', cents: i.average_3_cents },
    { source: 'average_6', label: '6-month average', cents: i.average_6_cents },
    { source: 'last_month', label: 'Last month', cents: i.last_month_cents },
  ]
  const set = (patch: Partial<IncomeChoice>, commit = true) => onChange({ ...income, ...patch }, commit)
  const customInvalid = income.source === 'custom' && incomeCents(data, income) === null
  return (
    <Card>
      <CardHeader>
        <CardTitle>Monthly income</CardTitle>
        <CardDescription>
          {months === 0
            ? 'No full month of history yet, so type your income.'
            : months < 6
              ? `Averages cover the ${months} full month${months === 1 ? '' : 's'} of history so far.`
              : 'Averages cover full months, not this one.'}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <fieldset className="space-y-1" aria-label="Income">
          {options.map((o) => (
            <div key={o.source}>
              <label className="hover:bg-muted/60 -mx-2 flex items-center gap-3 rounded-md px-2 py-2 text-sm">
                <input
                  type="radio"
                  name={`${id}-income`}
                  className="accent-primary size-4"
                  checked={income.source === o.source}
                  onChange={() => set({ source: o.source })}
                />
                <span className="flex-1">{o.label}</span>
                <span className="font-medium tabular-nums">
                  {formatCents(o.source === 'recurring' ? (incomeCents(data, { ...income, source: 'recurring' }) ?? 0) : (o.cents ?? 0))}
                </span>
              </label>
              {o.source === 'recurring' && income.source === 'recurring' && (
                <ul className="mb-2 ml-7 space-y-1" aria-label="Recurring deposits">
                  {i.recurring_deposits.map((d, k) => (
                    <li key={`${d.name}-${k}`}>
                      <label className="flex items-start gap-2 text-sm">
                        <input
                          type="checkbox"
                          className="accent-primary mt-0.5 size-4"
                          checked={income.deposits[k] ?? false}
                          onChange={(e) =>
                            set({ deposits: income.deposits.map((v, j) => (j === k ? e.target.checked : v)) })
                          }
                        />
                        <span className="min-w-0 flex-1">
                          <span className="block [overflow-wrap:anywhere]">{d.name}</span>
                          <span className="text-muted-foreground block text-xs">
                            {CADENCE[d.cadence] ?? d.cadence}, about {formatCents(d.typical_cents)} · {d.occurrences}{' '}
                            deposits
                          </span>
                        </span>
                        <span className="text-muted-foreground text-xs tabular-nums">
                          {formatCents(d.monthly_cents)}/mo
                        </span>
                      </label>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ))}
          <label className="hover:bg-muted/60 -mx-2 flex items-center gap-3 rounded-md px-2 py-2 text-sm">
            <input
              type="radio"
              name={`${id}-income`}
              className="accent-primary size-4"
              checked={income.source === 'custom'}
              onChange={() => set({ source: 'custom' })}
            />
            <span className="flex-1">Type an amount</span>
            <span className="relative w-36">
              <span className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm">
                $
              </span>
              <Input
                aria-label="Typed monthly income"
                inputMode="decimal"
                autoComplete="off"
                className="h-8 pl-6 text-right tabular-nums"
                placeholder="0.00"
                value={income.custom}
                aria-invalid={customInvalid}
                onFocus={() => income.source !== 'custom' && set({ source: 'custom' }, false)}
                onChange={(e) => set({ source: 'custom', custom: e.target.value }, false)}
                onBlur={() => set({}, true)}
                onKeyDown={(e) => e.key === 'Enter' && set({}, true)}
              />
            </span>
          </label>
          {customInvalid && (
            <p className="text-destructive text-xs" role="alert">
              Enter an amount like 5000 or 4999.99.
            </p>
          )}
        </fieldset>
      </CardContent>
    </Card>
  )
}

function TemplateCard({
  template,
  onChange,
  editing,
  onRefill,
  data,
  loading,
}: {
  template: BudgetTemplate
  onChange: (t: BudgetTemplate) => void
  editing: boolean
  onRefill: () => void
  data: Builder
  loading: boolean
}) {
  const id = useId()
  return (
    <Card>
      <CardHeader>
        <CardTitle>Template</CardTitle>
        <CardDescription>
          {editing
            ? 'Showing your current budgets. Picking a template replaces them with its amounts.'
            : 'Changing the template or income refills the amounts below.'}
        </CardDescription>
        {editing && template !== 'none' && (
          <CardAction>
            <Button variant="outline" size="sm" onClick={onRefill}>
              Use {TEMPLATES.find((t) => t.value === template)?.label} amounts
            </Button>
          </CardAction>
        )}
      </CardHeader>
      <CardContent className="space-y-3">
        <fieldset className="grid gap-2 sm:grid-cols-2" aria-label="Template">
          {TEMPLATES.map((t) => (
            <label
              key={t.value}
              className={cn(
                'flex cursor-pointer gap-2 rounded-lg border p-3 text-sm',
                template === t.value ? 'border-primary bg-primary/5' : 'hover:bg-muted/60',
              )}
            >
              <input
                type="radio"
                name={`${id}-template`}
                className="accent-primary mt-0.5 size-4"
                checked={template === t.value}
                onChange={() => onChange(t.value)}
              />
              <span>
                <span className="block font-medium">{t.label}</span>
                <span className="text-muted-foreground block text-xs">{t.description}</span>
              </span>
            </label>
          ))}
        </fieldset>
        {data.targets && (
          <p className={cn('text-muted-foreground text-xs tabular-nums', loading && 'opacity-60')}>
            Targets: needs {formatCents(data.targets.needs_cents)} · wants {formatCents(data.targets.wants_cents)} ·
            savings {formatCents(data.targets.savings_cents)}
          </p>
        )}
      </CardContent>
    </Card>
  )
}

const targetFor = (data: Builder, g: BudgetGroup) => (data.targets ? data.targets[`${g}_cents`] : null)

function GroupCard({
  group,
  data,
  amounts,
  totals,
  invalid,
  incomeCents,
  onAmount,
}: {
  group: BudgetGroup
  data: Builder
  amounts: Amounts
  totals: PlanTotals
  invalid: number[]
  incomeCents: number | null
  onAmount: (categoryId: number, value: string) => void
}) {
  const [showUnused, setShowUnused] = useState(false)
  const goalsNeed = useGoals().data?.needed_this_month_cents ?? 0
  const rows = data.categories.filter((c) => c.category.budget_group === group)
  const used = rows.filter((c) => !isUnused(c, amounts[c.category.id]))
  const unused = rows.filter((c) => isUnused(c, amounts[c.category.id]))
  const planned = totals.groups[group]
  const target = targetFor(data, group)
  // Money moved to a linked savings account is a transfer, not spending, so
  // with no categories here the savings are whatever the budgets leave over.
  const leftOver =
    group === 'savings' && rows.length === 0 && incomeCents !== null
      ? Math.max(incomeCents - totals.budgetedCents, 0)
      : null
  const diff = target === null ? 0 : (leftOver ?? planned) - target
  const targetNote =
    leftOver !== null
      ? diff >= 0
        ? ` · left over ${formatCents(leftOver)} covers it`
        : ` · left over ${formatCents(leftOver)}, ${formatCents(-diff)} short`
      : diff > 0
        ? ` · ${formatCents(diff)} over`
        : diff < 0
          ? ` · ${formatCents(-diff)} under`
          : ''
  const targetBad = leftOver !== null ? diff < 0 : diff > 0
  return (
    <Card aria-label={GROUP_LABELS[group]} role="region">
      <CardHeader>
        <CardTitle>{GROUP_LABELS[group]}</CardTitle>
        <CardAction className="font-semibold tabular-nums">{formatCents(planned)}</CardAction>
        <CardDescription className="col-span-2 flex flex-wrap justify-between gap-x-3 tabular-nums">
          <span>
            {rows.length} categor{rows.length === 1 ? 'y' : 'ies'}
          </span>
          {target !== null && (
            <span className={cn(targetBad && 'text-destructive')}>
              Target {formatCents(target)}
              {targetNote}
            </span>
          )}
          {group === 'savings' && goalsNeed > 0 && (
            <span className="basis-full">
              Your{' '}
              <Link to="/budgets/goals" className="underline underline-offset-2">
                goals
              </Link>{' '}
              need {formatCents(goalsNeed)} this month.
            </span>
          )}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <ul className="divide-border divide-y" aria-label={`${GROUP_LABELS[group]} categories`}>
          {rows.length === 0 && (
            <li className="text-muted-foreground py-3 text-sm">
              {group === 'savings'
                ? "Money you move to your linked savings account is a transfer, not spending, so it doesn't get a budget. What's left of your income after these budgets is what you can save."
                : 'No categories here. Move one in with the group menu on any row.'}
            </li>
          )}
          {(showUnused ? [...used, ...unused] : used).map((c) => (
            <CategoryRow
              key={c.category.id}
              c={c}
              amount={amounts[c.category.id] ?? ''}
              invalid={invalid.includes(c.category.id)}
              onAmount={(v) => onAmount(c.category.id, v)}
            />
          ))}
        </ul>
        {unused.length > 0 && (
          <Button
            variant="ghost"
            size="sm"
            className="text-muted-foreground mt-1 -ml-2"
            aria-expanded={showUnused}
            onClick={() => setShowUnused((s) => !s)}
          >
            <ChevronDown className={cn('size-3.5 transition-transform', showUnused && 'rotate-180')} aria-hidden />
            {showUnused
              ? 'Hide categories with no spending'
              : `${unused.length} more with no spending in ${data.history_months > 0 ? 'your history' : 'the data'}`}
          </Button>
        )}
      </CardContent>
    </Card>
  )
}

function CategoryRow({
  c,
  amount,
  invalid,
  onAmount,
}: {
  c: BuilderCategory
  amount: string
  invalid: boolean
  onAmount: (v: string) => void
}) {
  const update = useUpdateCategory()
  const name = c.category.name
  const cents = amountCents(amount)
  const changed = cents !== undefined && cents !== c.current_budget_cents
  const blankWithSpending = cents === null && c.transaction_count > 0
  return (
    <li className="flex flex-col gap-2 py-3 sm:flex-row sm:items-center" aria-label={name}>
      <div className="min-w-0 flex-1 space-y-0.5">
        <div className="flex flex-wrap items-center gap-2">
          <CategoryIcon icon={c.category.icon} color={c.category.color} className="text-base" />
          <span className="text-sm font-medium [overflow-wrap:anywhere]">{name}</span>
          {changed && (
            <Badge variant="outline" className="px-1.5 py-0 text-[10px]">
              {c.current_budget_cents === null ? 'New' : `Was ${formatCents(c.current_budget_cents)}`}
            </Badge>
          )}
        </div>
        <p className="text-muted-foreground text-xs tabular-nums">
          Last month {formatCents(c.last_month_cents)} · 3-mo avg {formatCents(c.average_3_cents)} · 6-mo avg{' '}
          {formatCents(c.average_6_cents)}
          {!changed && c.current_budget_cents !== null && <> · budget {formatCents(c.current_budget_cents)}</>}
        </p>
        {blankWithSpending && <p className="text-muted-foreground text-xs">No budget: its spending counts under Other.</p>}
      </div>
      <div className="flex items-center gap-2">
        <Select
          value={c.category.budget_group}
          disabled={update.isPending}
          onValueChange={(v) => update.mutate({ id: c.category.id, body: { budget_group: v as BudgetGroup } })}
        >
          <SelectTrigger size="sm" aria-label={`Group for ${name}`} className="w-28">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {GROUPS.map((g) => (
              <SelectItem key={g} value={g}>
                {GROUP_LABELS[g]}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <span className="relative w-32">
          <span className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm">
            $
          </span>
          <Input
            aria-label={`Budget for ${name}`}
            inputMode="decimal"
            autoComplete="off"
            className="h-8 pl-6 text-right tabular-nums"
            placeholder="No budget"
            value={amount}
            aria-invalid={invalid}
            onChange={(e) => onAmount(e.target.value)}
          />
        </span>
      </div>
      {update.error && (
        <p className="text-destructive text-xs sm:basis-full" role="alert">
          Couldn't move {name}.
        </p>
      )}
    </li>
  )
}

function SummaryBar({
  data,
  totals,
  incomeCents,
  template,
  amounts,
}: {
  data: Builder
  totals: PlanTotals
  incomeCents: number | null
  template: BudgetTemplate
  amounts: Amounts
}) {
  const navigate = useNavigate()
  const save = useSaveBudgetBuilder()
  const [appliesFrom, setAppliesFrom] = useState<BuilderSave['applies_from']>('this_month')
  const left = incomeCents === null ? null : incomeCents - totals.budgetedCents
  const over = left !== null && left < 0
  const blocked = totals.invalid.length > 0 || incomeCents === null

  const submit = () => {
    if (blocked) return
    save.mutate(
      {
        applies_from: appliesFrom,
        template,
        planned_income_cents: incomeCents,
        budgets: budgetsToSave(data.categories, amounts, appliesFrom),
      },
      { onSuccess: () => navigate('/budgets') },
    )
  }

  return (
    <section
      aria-label="Plan summary"
      // Sticky only where there's room; on a phone it would cover half the screen.
      className="bg-card z-10 space-y-3 rounded-xl border p-4 shadow-lg sm:sticky sm:bottom-4"
    >
      {over && (
        <p
          className="border-destructive/40 bg-destructive/10 flex items-start gap-2 rounded-lg border p-2 text-sm"
          role="alert"
        >
          <TriangleAlert className="text-destructive mt-0.5 size-4 shrink-0" aria-hidden />
          Your budgets are {formatCents(-left)} more than your income. You can still save.
        </p>
      )}
      <dl className="grid grid-cols-3 gap-x-4 gap-y-2 text-sm sm:grid-cols-5">
        <SummaryItem label="Income" value={incomeCents === null ? '—' : formatCents(incomeCents)} />
        {GROUPS.map((g) => (
          <SummaryItem key={g} label={GROUP_LABELS[g]} value={formatCents(totals.groups[g])} />
        ))}
        <SummaryItem
          label={over ? 'Over' : 'Left'}
          value={left === null ? '—' : formatCents(Math.abs(left))}
          className={cn(over ? 'text-destructive' : left !== null && left > 0 && 'text-positive')}
        />
      </dl>
      <div className="flex flex-wrap items-center justify-end gap-2">
        {save.error && (
          <p className="text-destructive mr-auto text-sm" role="alert">
            {save.error instanceof ApiError ? save.error.message : "Couldn't save the budget."}
          </p>
        )}
        {totals.invalid.length > 0 && (
          <p className="text-destructive mr-auto text-sm" role="alert">
            Fix the highlighted amounts (like 250 or 249.99, up to $10,000,000).
          </p>
        )}
        <Select value={appliesFrom} onValueChange={(v) => setAppliesFrom(v as BuilderSave['applies_from'])}>
          <SelectTrigger size="sm" aria-label="Apply to" className="w-56">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="this_month">Every month from now on</SelectItem>
            <SelectItem value="all_months">All months, including past</SelectItem>
          </SelectContent>
        </Select>
        <Button variant="ghost" size="sm" onClick={() => navigate('/budgets')} disabled={save.isPending}>
          Cancel
        </Button>
        <Button size="sm" onClick={submit} disabled={blocked || save.isPending}>
          {save.isPending ? 'Saving…' : 'Save budget'}
        </Button>
      </div>
    </section>
  )
}

function SummaryItem({ label, value, className }: { label: string; value: string; className?: string }) {
  return (
    <div>
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className={cn('font-semibold tabular-nums', className)}>{value}</dd>
    </div>
  )
}
