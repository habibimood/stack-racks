import { ArrowDownUp, ReceiptText, Search, SearchX } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'

import type { Schemas } from '@/api/client'
import { useAccounts, useCategories, useMonthTransactions, useTags } from '@/api/queries'
import { MonthPicker } from '@/components/reports/month-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { BulkEditBar } from '@/components/transactions/bulk-edit-bar'
import { TransactionRow } from '@/components/transactions/transaction-row'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { CategoryItems } from '@/components/category-items'
import { Select, SelectContent, SelectItem, SelectSeparator, SelectTrigger, SelectValue } from '@/components/ui/select'
import { currentMonth, formatMonth, isMonth } from '@/lib/month'
import { matchesTag, parseTagFilter, type Tag, type TagFilter } from '@/lib/tags'
import {
  isTransactionSort,
  matchesCategory,
  matchesSearch,
  parseCategoryFilter,
  SORT_OPTIONS,
  sortTransactions,
  type CategoryFilter,
  type TransactionSort,
} from '@/lib/transactions'

export function TransactionsPage() {
  // Month, category, and sort live in the URL so a view can be bookmarked;
  // the search box is local so typing doesn't rewrite history.
  const [params, setParams] = useSearchParams()
  const month = isMonth(params.get('month')) ? params.get('month')! : currentMonth()
  const category = parseCategoryFilter(params.get('category'))
  const tag = parseTagFilter(params.get('tag'))
  const sortParam = params.get('sort')
  const sort: TransactionSort = isTransactionSort(sortParam) ? sortParam : 'newest'
  const accountParam = Number(params.get('account'))
  const accountId = Number.isInteger(accountParam) && accountParam > 0 ? accountParam : null
  const [query, setQuery] = useState('')

  const setParam = (key: string, value: string | null) =>
    setParams(
      (p) => {
        if (value === null) p.delete(key)
        else p.set(key, value)
        return p
      },
      { replace: true },
    )

  // The account filter runs on the server, so totals below are per account.
  const transactions = useMonthTransactions(month, accountId)
  const categories = useCategories()
  const accounts = useAccounts()
  const tags = useTags()
  const accountNames = useMemo(
    () => new Map(accounts.data?.map((a) => [a.id, a.mask ? `${a.name} ••${a.mask}` : a.name])),
    [accounts.data],
  )

  const shown = useMemo(() => {
    const list = (transactions.data ?? []).filter(
      (t) => matchesCategory(t, category) && matchesTag(t, tag) && matchesSearch(t, query),
    )
    return sortTransactions(list, sort)
  }, [transactions.data, category, tag, query, sort])

  // Selected for a bulk edit. Only rows still shown count, so changing the
  // month or filters never edits rows you can't see.
  const [picked, setPicked] = useState<Set<number>>(() => new Set())
  const selected = shown.filter((t) => picked.has(t.id))
  const allSelected = shown.length > 0 && selected.length === shown.length
  const setSelected = (id: number, on: boolean) =>
    setPicked((prev) => {
      const next = new Set(prev)
      if (on) next.add(id)
      else next.delete(id)
      return next
    })
  const selectAll = (on: boolean) => setPicked(on ? new Set(shown.map((t) => t.id)) : new Set())

  const filtered = category !== null || tag !== null || query.trim() !== ''
  const clearFilters = () => {
    setQuery('')
    setParams(
      (p) => {
        p.delete('category')
        p.delete('tag')
        p.delete('account')
        return p
      },
      { replace: true },
    )
  }
  const accountName = accountId === null ? null : (accountNames.get(accountId) ?? 'this account')

  return (
    <div className="space-y-4">
      <div className="relative">
        <Search className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2" />
        <Input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Search transactions by name"
          aria-label="Search transactions"
          className="h-10 pl-9"
        />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <MonthPicker month={month} onChange={(m) => setParam('month', m)} />
        <div className="grid w-full min-w-0 grid-cols-1 gap-2 sm:flex sm:w-auto">
          {/* Radix Select has no empty value, so "all" stands for no filter. */}
          <Select
            value={accountId === null ? 'all' : String(accountId)}
            onValueChange={(v) => setParam('account', v === 'all' ? null : v)}
          >
            <SelectTrigger aria-label="Account" className="w-full min-w-0 sm:w-52">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All accounts</SelectItem>
              {accounts.data?.map((a) => (
                <SelectItem key={a.id} value={String(a.id)}>
                  {a.institution ? `${accountNames.get(a.id)} · ${a.institution}` : accountNames.get(a.id)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select
            value={category === null ? 'all' : String(category)}
            onValueChange={(v) => setParam('category', v === 'all' ? null : v)}
          >
            <SelectTrigger aria-label="Category" className="w-full min-w-0 sm:w-52">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All categories</SelectItem>
              <SelectItem value="none">Uncategorized</SelectItem>
              <SelectSeparator />
              <CategoryItems categories={categories.data ?? []} />
            </SelectContent>
          </Select>
          <Select value={tag === null ? 'all' : String(tag)} onValueChange={(v) => setParam('tag', v === 'all' ? null : v)}>
            <SelectTrigger aria-label="Tag" className="w-full min-w-0 sm:w-44">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All tags</SelectItem>
              <SelectItem value="none">No tag</SelectItem>
              {(tags.data?.length ?? 0) > 0 && <SelectSeparator />}
              {tags.data?.map((t) => (
                <SelectItem key={t.id} value={String(t.id)}>
                  {t.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select value={sort} onValueChange={(v) => setParam('sort', v === 'newest' ? null : v)}>
            <SelectTrigger aria-label="Sort" className="w-full min-w-0 sm:w-52">
              <ArrowDownUp className="size-3.5" />
              <SelectValue className="min-w-0 flex-1" />
            </SelectTrigger>
            <SelectContent>
              {SORT_OPTIONS.map((o) => (
                <SelectItem key={o.value} value={o.value}>
                  {o.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </div>

      {transactions.isPending ? (
        <LoadingState rows={6} />
      ) : transactions.error ? (
        <ErrorState error={transactions.error} onRetry={() => transactions.refetch()} />
      ) : transactions.data.length === 0 ? (
        <EmptyState
          icon={ReceiptText}
          title={`No transactions in ${formatMonth(month)}`}
          action={
            accountName !== null && (
              <Button variant="outline" size="sm" onClick={() => setParam('account', null)}>
                Show all accounts
              </Button>
            )
          }
        >
          {accountName === null
            ? 'Transactions show up here once your bank sync brings them in.'
            : `Nothing on ${accountName} this month.`}
        </EmptyState>
      ) : (
        <>
          <div className="text-muted-foreground flex items-center justify-between gap-3 text-sm">
            <label className="flex items-center gap-2">
              {shown.length > 0 && (
                <input
                  type="checkbox"
                  className="accent-primary size-4"
                  checked={allSelected}
                  ref={(el) => {
                    if (el) el.indeterminate = selected.length > 0 && !allSelected
                  }}
                  aria-label={allSelected ? 'Clear selection' : 'Select all shown'}
                  onChange={(e) => selectAll(e.target.checked)}
                />
              )}
            <span aria-live="polite">
              {filtered
                ? `${shown.length} of ${transactions.data.length} transactions`
                : `${transactions.data.length} ${transactions.data.length === 1 ? 'transaction' : 'transactions'}`}
            </span>
            </label>
            {filtered && (
              <Button variant="ghost" size="sm" onClick={clearFilters}>
                Clear filters
              </Button>
            )}
          </div>
          {shown.length === 0 ? (
            <EmptyState icon={SearchX} title="No matching transactions">
              {describeFilter(category, tag, query, categories.data, tags.data, accountName)}
            </EmptyState>
          ) : (
            <Card className="py-2">
              <CardContent className="px-4 sm:px-6">
                <ul className="divide-border divide-y" aria-label="Transactions">
                  {shown.map((t) => (
                    <TransactionRow
                      key={t.id}
                      t={t}
                      account={accountNames.get(t.account_id)}
                      showCategory
                      selected={picked.has(t.id)}
                      onSelectChange={(on) => setSelected(t.id, on)}
                    />
                  ))}
                </ul>
              </CardContent>
            </Card>
          )}
          <BulkEditBar selected={selected} onClear={() => setPicked(new Set())} />
        </>
      )}
    </div>
  )
}

function describeFilter(
  category: CategoryFilter,
  tag: TagFilter,
  query: string,
  categories: Schemas['Category'][] | undefined,
  tags: Tag[] | undefined,
  accountName: string | null,
): string {
  const parts: string[] = []
  if (query.trim()) parts.push(`matching “${query.trim()}”`)
  if (category === 'none') parts.push('without a category')
  else if (category !== null) parts.push(`in ${categories?.find((c) => c.id === category)?.name ?? 'this category'}`)
  if (tag === 'none') parts.push('without a tag')
  else if (tag !== null) parts.push(`tagged ${tags?.find((t) => t.id === tag)?.name ?? 'with this tag'}`)
  if (accountName !== null) parts.push(`on ${accountName}`)
  return `Nothing ${parts.join(' ')} this month.`
}
