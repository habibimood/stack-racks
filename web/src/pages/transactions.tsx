import { ArrowDownUp, ReceiptText, Search, SearchX } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'

import type { Schemas } from '@/api/client'
import { useAccounts, useCategories, useMonthTransactions } from '@/api/queries'
import { MonthPicker } from '@/components/reports/month-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { TransactionRow } from '@/components/transactions/transaction-row'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { groupByKind, KIND_LABELS } from '@/lib/categories'
import { currentMonth, formatMonth, isMonth } from '@/lib/month'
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
  const accountNames = useMemo(
    () => new Map(accounts.data?.map((a) => [a.id, a.mask ? `${a.name} ••${a.mask}` : a.name])),
    [accounts.data],
  )

  const shown = useMemo(() => {
    const list = (transactions.data ?? []).filter((t) => matchesCategory(t, category) && matchesSearch(t, query))
    return sortTransactions(list, sort)
  }, [transactions.data, category, query, sort])

  const filtered = category !== null || query.trim() !== ''
  const clearFilters = () => {
    setQuery('')
    setParams(
      (p) => {
        p.delete('category')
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
          <NativeSelect
            aria-label="Account"
            className="sm:w-52"
            value={accountId === null ? '' : String(accountId)}
            onChange={(e) => setParam('account', e.target.value || null)}
          >
            <option value="">All accounts</option>
            {accounts.data?.map((a) => (
              <option key={a.id} value={a.id}>
                {a.institution ? `${accountNames.get(a.id)} · ${a.institution}` : accountNames.get(a.id)}
              </option>
            ))}
          </NativeSelect>
          <NativeSelect
            aria-label="Category"
            className="sm:w-52"
            value={category === null ? '' : String(category)}
            onChange={(e) => setParam('category', e.target.value || null)}
          >
            <option value="">All categories</option>
            <option value="none">Uncategorized</option>
            {groupByKind(categories.data ?? []).map(([kind, list]) => (
              <optgroup key={kind} label={KIND_LABELS[kind]}>
                {list.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </optgroup>
            ))}
          </NativeSelect>
          <div className="relative sm:w-52">
            <ArrowDownUp className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-3.5 -translate-y-1/2" />
            <NativeSelect
              aria-label="Sort"
              className="pl-8"
              value={sort}
              onChange={(e) => setParam('sort', e.target.value === 'newest' ? null : e.target.value)}
            >
              {SORT_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </NativeSelect>
          </div>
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
            <p aria-live="polite">
              {filtered
                ? `${shown.length} of ${transactions.data.length} transactions`
                : `${transactions.data.length} ${transactions.data.length === 1 ? 'transaction' : 'transactions'}`}
            </p>
            {filtered && (
              <Button variant="ghost" size="sm" onClick={clearFilters}>
                Clear filters
              </Button>
            )}
          </div>
          {shown.length === 0 ? (
            <EmptyState icon={SearchX} title="No matching transactions">
              {describeFilter(category, query, categories.data, accountName)}
            </EmptyState>
          ) : (
            <Card className="py-2">
              <CardContent className="px-4 sm:px-6">
                <ul className="divide-border divide-y" aria-label="Transactions">
                  {shown.map((t) => (
                    <TransactionRow key={t.id} t={t} account={accountNames.get(t.account_id)} showCategory />
                  ))}
                </ul>
              </CardContent>
            </Card>
          )}
        </>
      )}
    </div>
  )
}

function describeFilter(
  category: CategoryFilter,
  query: string,
  categories: Schemas['Category'][] | undefined,
  accountName: string | null,
): string {
  const parts: string[] = []
  if (query.trim()) parts.push(`matching “${query.trim()}”`)
  if (category === 'none') parts.push('without a category')
  else if (category !== null) parts.push(`in ${categories?.find((c) => c.id === category)?.name ?? 'this category'}`)
  if (accountName !== null) parts.push(`on ${accountName}`)
  return `Nothing ${parts.join(' ')} this month.`
}
