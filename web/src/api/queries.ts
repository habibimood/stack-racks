import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { monthRange } from '@/lib/month'

import { api, unwrap, type Schemas } from './client'

// Query hooks, one per read endpoint as pages need them.

export const queryKeys = {
  accounts: ['accounts'] as const,
  categories: ['categories'] as const,
  reports: ['reports'] as const,
  monthlyReport: (month: string, trendMonths: number) => ['reports', 'monthly', month, 'trend', trendMonths] as const,
  categoryTransactions: (month: string, flow: string, categoryId: number | null) =>
    ['reports', 'monthly', month, 'transactions', flow, categoryId ?? 'none'] as const,
  budgets: ['budgets'] as const,
  monthBudget: (month: string) => ['budgets', month] as const,
  budgetHistory: (month: string, months: number) => ['budgets', 'history', month, months] as const,
  budgetBuilder: (template: string | null, incomeCents: number | null) =>
    ['budgets', 'builder', template ?? 'saved', incomeCents ?? 'default'] as const,
  settings: ['settings'] as const,
  goals: ['goals'] as const,
  // Under budgets: budget, transaction, and bank changes all refresh it.
  insights: (month: string) => ['budgets', 'insights', month] as const,
  recurring: ['recurring'] as const,
  recurringMonth: (month: string) => ['recurring', month] as const,
  plaidItems: ['plaid', 'items'] as const,
  linkSession: (id: number) => ['plaid', 'link', id] as const,
  rules: ['rules'] as const,
  // Tag reports sit under tags: tagging, cash, and tag changes refresh both.
  tags: ['tags'] as const,
  tagReport: (tagId: number, accountIds: number[] | null, includeCash: boolean) =>
    ['tags', 'report', tagId, accountIds?.join(',') ?? 'all', includeCash] as const,
  transactions: ['transactions'] as const,
  monthTransactions: (month: string, accountId: number | null = null) =>
    ['transactions', 'month', month, accountId ?? 'all'] as const,
}

export function useAccounts() {
  return useQuery({
    queryKey: queryKeys.accounts,
    queryFn: () => unwrap(api.GET('/api/v1/accounts')),
    select: (d) => d.accounts,
  })
}

export function useCategories() {
  return useQuery({
    queryKey: queryKeys.categories,
    queryFn: () => unwrap(api.GET('/api/v1/categories')),
    select: (d) => d.categories,
  })
}

/** The monthly report; its `trend` covers trendMonths months ending at month. */
export function useMonthlyReport(month: string, trendMonths = 6) {
  return useQuery({
    queryKey: queryKeys.monthlyReport(month, trendMonths),
    queryFn: () =>
      unwrap(api.GET('/api/v1/reports/monthly', { params: { query: { month, months: trendMonths } } })),
  })
}

/** The transactions behind one category of the monthly report (null = uncategorized). */
export function useCategoryTransactions(
  month: string,
  flow: 'spending' | 'income',
  categoryId: number | null,
  enabled = true,
) {
  return useQuery({
    queryKey: queryKeys.categoryTransactions(month, flow, categoryId),
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/reports/monthly/transactions', {
          params: { query: { month, flow, category_id: categoryId ?? 'none' } },
        }),
      ),
    enabled,
  })
}

/** Every transaction dated in month, newest first (all pages), optionally on one account. */
export function useMonthTransactions(month: string, accountId: number | null = null) {
  return useQuery({
    queryKey: queryKeys.monthTransactions(month, accountId),
    queryFn: async () => {
      const [from, to] = monthRange(month)
      const all: Schemas['Transaction'][] = []
      let cursor: string | undefined
      do {
        const page = await unwrap(
          api.GET('/api/v1/transactions', {
            params: { query: { from, to, limit: 500, cursor, account_id: accountId ?? undefined } },
          }),
        )
        all.push(...page.transactions)
        cursor = page.next_cursor ?? undefined
      } while (cursor)
      return all
    },
  })
}

export function useMonthBudget(month: string) {
  return useQuery({
    queryKey: queryKeys.monthBudget(month),
    queryFn: () => unwrap(api.GET('/api/v1/budgets', { params: { query: { month } } })),
  })
}

/** Budget vs. spent totals for `months` months ending at `month`, oldest first. */
export function useBudgetHistory(month: string, months = 12) {
  return useQuery({
    queryKey: queryKeys.budgetHistory(month, months),
    queryFn: () => unwrap(api.GET('/api/v1/budgets/history', { params: { query: { month, months } } })),
    select: (d) => d.months,
  })
}

// Budget changes show up in every month's budget, the history, and the
// reports' budget colors (all keyed under "budgets").
function useInvalidateBudgets() {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: queryKeys.budgets })
}

/** Sets a category's recurring budget, from this month on or for all months. */
export function useSetBudget() {
  const invalidate = useInvalidateBudgets()
  return useMutation({
    mutationFn: ({ categoryId, body }: { categoryId: number; body: Schemas['BudgetDefaultAmount'] }) =>
      unwrap(api.PUT('/api/v1/budgets/{categoryId}', { params: { path: { categoryId } }, body })),
    onSuccess: invalidate,
  })
}

/** Removes a category's recurring budget from the current month on. */
export function useClearBudget() {
  const invalidate = useInvalidateBudgets()
  return useMutation({
    mutationFn: (categoryId: number) =>
      unwrap(api.DELETE('/api/v1/budgets/{categoryId}', { params: { path: { categoryId } } })),
    onSuccess: invalidate,
  })
}

/** Sets a category's budget for one month only. */
export function useSetBudgetOverride() {
  const invalidate = useInvalidateBudgets()
  return useMutation({
    mutationFn: ({ categoryId, month, amountCents }: { categoryId: number; month: string; amountCents: number }) =>
      unwrap(
        api.PUT('/api/v1/budgets/{categoryId}/months/{month}', {
          params: { path: { categoryId, month } },
          body: { amount_cents: amountCents },
        }),
      ),
    onSuccess: invalidate,
  })
}

/**
 * The budget builder: income options, template targets, and each expense
 * category's history and suggestion. Null template/income = the saved plan
 * (or the server's default). Keeps the previous answer while a new one loads.
 */
export function useBudgetBuilder(template: Schemas['BudgetTemplate'] | null, incomeCents: number | null) {
  return useQuery({
    queryKey: queryKeys.budgetBuilder(template, incomeCents),
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/budgets/builder', {
          params: { query: { template: template ?? undefined, income_cents: incomeCents ?? undefined } },
        }),
      ),
    placeholderData: keepPreviousData,
  })
}

/** Saves the whole plan: budgets, planned income, and template. */
export function useSaveBudgetBuilder() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: Schemas['BudgetBuilderSave']) => unwrap(api.PUT('/api/v1/budgets/builder', { body })),
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: queryKeys.budgets }),
        // Reports color categories by budget.
        qc.invalidateQueries({ queryKey: queryKeys.reports }),
      ]),
  })
}

/** Removes a month's one-off budget; the recurring budget applies again. */
export function useClearBudgetOverride() {
  const invalidate = useInvalidateBudgets()
  return useMutation({
    mutationFn: ({ categoryId, month }: { categoryId: number; month: string }) =>
      unwrap(api.DELETE('/api/v1/budgets/{categoryId}/months/{month}', { params: { path: { categoryId, month } } })),
    onSuccess: invalidate,
  })
}

/** Savings goals with their progress, and savings contributions by month. */
export function useGoals() {
  return useQuery({
    queryKey: queryKeys.goals,
    queryFn: () => unwrap(api.GET('/api/v1/goals')),
  })
}

// Goal writes answer with the whole summary, so it replaces the cached one.
function useSetGoals() {
  const qc = useQueryClient()
  return (data: Schemas['Goals']) => qc.setQueryData(queryKeys.goals, data)
}

export function useCreateGoal() {
  const set = useSetGoals()
  return useMutation({
    mutationFn: (body: Schemas['GoalInput']) => unwrap(api.POST('/api/v1/goals', { body })),
    onSuccess: set,
  })
}

export function useUpdateGoal() {
  const set = useSetGoals()
  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: Schemas['GoalInput'] }) =>
      unwrap(api.PUT('/api/v1/goals/{goalId}', { params: { path: { goalId: id } }, body })),
    onSuccess: set,
  })
}

export function useReorderGoals() {
  const set = useSetGoals()
  return useMutation({
    mutationFn: (goalIds: number[]) => unwrap(api.PUT('/api/v1/goals/order', { body: { goal_ids: goalIds } })),
    onSuccess: set,
  })
}

/** Deletes a goal; its share of the balance moves to the others. */
export function useDeleteGoal() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/api/v1/goals/{goalId}', { params: { path: { goalId: id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKeys.goals }),
  })
}

/** Top categories, repeated overspending, and savings rate for a month. */
export function useInsights(month: string) {
  return useQuery({
    queryKey: queryKeys.insights(month),
    queryFn: () => unwrap(api.GET('/api/v1/insights', { params: { query: { month } } })),
    placeholderData: keepPreviousData,
  })
}

/** Recurring payments (bills, subscriptions) and the month's calendar, with paydays. */
export function useRecurring(month: string) {
  return useQuery({
    queryKey: queryKeys.recurringMonth(month),
    queryFn: () => unwrap(api.GET('/api/v1/recurring', { params: { query: { month } } })),
    placeholderData: keepPreviousData,
  })
}

/** Marks a bill "not a bill" (dismiss) or undoes it (restore). */
export function useBillDismissal() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, dismissed }: { id: string; dismissed: boolean }) => {
      const params = { params: { path: { billId: id } } }
      return unwrap(
        dismissed
          ? api.PUT('/api/v1/recurring/bills/{billId}/dismissal', params)
          : api.DELETE('/api/v1/recurring/bills/{billId}/dismissal', params),
      )
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKeys.recurring }),
  })
}

export function useSettings() {
  return useQuery({
    queryKey: queryKeys.settings,
    queryFn: () => unwrap(api.GET('/api/v1/settings')),
  })
}

export function useUpdateSettings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: Schemas['SettingsUpdate']) => unwrap(api.PATCH('/api/v1/settings', { body })),
    onSuccess: (data, body) => {
      qc.setQueryData(queryKeys.settings, data)
      // Budget alerts are computed with the alert percent.
      if (body.budget_alert_percent !== undefined) return qc.invalidateQueries({ queryKey: queryKeys.budgets })
    },
  })
}

/** Edits an account (e.g. its chart color); reports embed account colors. */
export function useUpdateAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: Schemas['AccountUpdate'] }) =>
      unwrap(api.PATCH('/api/v1/accounts/{accountId}', { params: { path: { accountId: id } }, body })),
    onSuccess: () =>
      Promise.all(
        [queryKeys.accounts, queryKeys.reports].map((queryKey) => qc.invalidateQueries({ queryKey })),
      ),
  })
}

/**
 * After a category or rule changes: categories and colors are embedded in
 * reports, budgets, transactions, and rules, and a rule change recategorizes
 * transactions, so refresh all of them.
 */
function useInvalidateCategorized() {
  const qc = useQueryClient()
  return () =>
    Promise.all(
      [queryKeys.categories, queryKeys.rules, queryKeys.reports, queryKeys.budgets, queryKeys.transactions].map(
        (queryKey) => qc.invalidateQueries({ queryKey }),
      ),
    )
}

export function useCreateCategory() {
  const invalidate = useInvalidateCategorized()
  return useMutation({
    mutationFn: (body: Schemas['CategoryCreate']) => unwrap(api.POST('/api/v1/categories', { body })),
    onSuccess: invalidate,
  })
}

export function useUpdateCategory() {
  const invalidate = useInvalidateCategorized()
  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: Schemas['CategoryUpdate'] }) =>
      unwrap(api.PATCH('/api/v1/categories/{categoryId}', { params: { path: { categoryId: id } }, body })),
    onSuccess: invalidate,
  })
}

export function useDeleteCategory() {
  const invalidate = useInvalidateCategorized()
  return useMutation({
    mutationFn: (id: number) =>
      unwrap(api.DELETE('/api/v1/categories/{categoryId}', { params: { path: { categoryId: id } } })),
    onSuccess: invalidate,
  })
}

export function useRules() {
  return useQuery({
    queryKey: queryKeys.rules,
    queryFn: () => unwrap(api.GET('/api/v1/rules')),
    select: (d) => d.rules,
  })
}

export function useUpdateRule() {
  const invalidate = useInvalidateCategorized()
  return useMutation({
    mutationFn: ({ id, categoryId }: { id: number; categoryId: number }) =>
      unwrap(
        api.PATCH('/api/v1/rules/{ruleId}', { params: { path: { ruleId: id } }, body: { category_id: categoryId } }),
      ),
    onSuccess: invalidate,
  })
}

export function useDeleteRule() {
  const invalidate = useInvalidateCategorized()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/api/v1/rules/{ruleId}', { params: { path: { ruleId: id } } })),
    onSuccess: invalidate,
  })
}

export function useUpdateTransaction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: Schemas['TransactionUpdate'] }) =>
      unwrap(api.PATCH('/api/v1/transactions/{transactionId}', { params: { path: { transactionId: id } }, body })),
    // A category or rule change moves money between report and budget lines,
    // and a rule can recategorize other transactions too.
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: queryKeys.reports }),
        qc.invalidateQueries({ queryKey: queryKeys.budgets }),
        qc.invalidateQueries({ queryKey: queryKeys.transactions }),
        qc.invalidateQueries({ queryKey: queryKeys.rules }),
        // Hiding a transaction or changing its category can change the bills.
        qc.invalidateQueries({ queryKey: queryKeys.recurring }),
        // A new tag name creates a tag; tag counts and reports change.
        qc.invalidateQueries({ queryKey: queryKeys.tags }),
      ]),
  })
}

/** The purchases the money received in a transaction can pay back, newest first. */
export function usePaybackTargets(transactionId: number, enabled: boolean) {
  return useQuery({
    queryKey: [...queryKeys.transactions, 'payback-targets', transactionId] as const,
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/transactions/{transactionId}/payback-targets', {
          params: { path: { transactionId } },
        }),
      ).then((r) => r.targets),
    enabled,
  })
}

/** Sets the category, tag, or hidden flag of many transactions at once (all or nothing). */
export function useBulkUpdateTransactions() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: Schemas['BulkTransactionUpdate']) =>
      unwrap(api.POST('/api/v1/transactions/bulk', { body })),
    onSuccess: () =>
      Promise.all(
        [queryKeys.reports, queryKeys.budgets, queryKeys.transactions, queryKeys.recurring, queryKeys.tags].map(
          (queryKey) => qc.invalidateQueries({ queryKey }),
        ),
      ),
  })
}

export function useTags() {
  return useQuery({
    queryKey: queryKeys.tags,
    queryFn: () => unwrap(api.GET('/api/v1/tags')),
    select: (d) => d.tags,
  })
}

/** After a tag changes: transactions show its name, and its report and counts change. */
function useInvalidateTags() {
  const qc = useQueryClient()
  return () =>
    Promise.all([queryKeys.tags, queryKeys.transactions].map((queryKey) => qc.invalidateQueries({ queryKey })))
}

export function useRenameTag() {
  const invalidate = useInvalidateTags()
  return useMutation({
    mutationFn: ({ id, name }: { id: number; name: string }) =>
      unwrap(api.PATCH('/api/v1/tags/{tagId}', { params: { path: { tagId: id } }, body: { name } })),
    onSuccess: invalidate,
  })
}

export function useDeleteTag() {
  const invalidate = useInvalidateTags()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/api/v1/tags/{tagId}', { params: { path: { tagId: id } } })),
    onSuccess: invalidate,
  })
}

/** A tag's report; accountIds null means every account. */
export function useTagReport(tagId: number | null, accountIds: number[] | null, includeCash: boolean) {
  return useQuery({
    queryKey: queryKeys.tagReport(tagId ?? 0, accountIds, includeCash),
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/reports/tags/{tagId}', {
          params: {
            path: { tagId: tagId! },
            query: { include_cash: includeCash, ...(accountIds ? { account_id: accountIds } : {}) },
          },
        }),
      ),
    enabled: tagId !== null,
    placeholderData: keepPreviousData,
  })
}

/** Cash entries live only in tag reports, so only tags need refreshing. */
// Cash entries can be cash lines on a withdrawal, which count in reports and
// budgets too, so every cash change refreshes those as well as tag reports.
function useInvalidateTagReports() {
  const qc = useQueryClient()
  return () =>
    Promise.all(
      [queryKeys.tags, queryKeys.reports, queryKeys.budgets, queryKeys.transactions].map((queryKey) =>
        qc.invalidateQueries({ queryKey }),
      ),
    )
}

/** A withdrawal's cash lines (cash spending added to it). */
export function useWithdrawalCash(transactionId: number) {
  return useQuery({
    queryKey: [...queryKeys.transactions, 'cash', transactionId] as const,
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/transactions/{transactionId}/cash-entries', { params: { path: { transactionId } } }),
      ).then((r) => r.cash_entries),
  })
}

export function useCreateCashLine() {
  const invalidate = useInvalidateTagReports()
  return useMutation({
    mutationFn: ({ transactionId, body }: { transactionId: number; body: Schemas['CashEntryCreate'] }) =>
      unwrap(
        api.POST('/api/v1/transactions/{transactionId}/cash-entries', { params: { path: { transactionId } }, body }),
      ),
    onSuccess: invalidate,
  })
}

export function useCreateCashEntry() {
  const invalidate = useInvalidateTagReports()
  return useMutation({
    mutationFn: ({ tagId, body }: { tagId: number; body: Schemas['CashEntryCreate'] }) =>
      unwrap(api.POST('/api/v1/tags/{tagId}/cash-entries', { params: { path: { tagId } }, body })),
    onSuccess: invalidate,
  })
}

export function useUpdateCashEntry() {
  const invalidate = useInvalidateTagReports()
  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: Schemas['CashEntryUpdate'] }) =>
      unwrap(api.PATCH('/api/v1/cash-entries/{cashEntryId}', { params: { path: { cashEntryId: id } }, body })),
    onSuccess: invalidate,
  })
}

export function useDeleteCashEntry() {
  const invalidate = useInvalidateTagReports()
  return useMutation({
    mutationFn: (id: number) =>
      unwrap(api.DELETE('/api/v1/cash-entries/{cashEntryId}', { params: { path: { cashEntryId: id } } })),
    onSuccess: invalidate,
  })
}

/** Linked banks (Plaid Items). Fails with plaid_not_configured when the server has no Plaid keys. */
export function usePlaidItems() {
  return useQuery({
    queryKey: queryKeys.plaidItems,
    queryFn: () => unwrap(api.GET('/api/v1/plaid/items')),
    select: (d) => d.items,
    retry: false,
  })
}

/** After a bank links, syncs, or unlinks: its accounts and transactions feed every page. */
function useInvalidateBankData() {
  const qc = useQueryClient()
  return () =>
    Promise.all(
      [
        queryKeys.plaidItems,
        queryKeys.accounts,
        queryKeys.transactions,
        queryKeys.reports,
        queryKeys.budgets,
        // Goals follow the savings balance.
        queryKeys.goals,
        queryKeys.recurring,
      ].map(
        (queryKey) => qc.invalidateQueries({ queryKey }),
      ),
    )
}

/** Pulls new transactions and balances for one bank (free; no /transactions/refresh). */
export function useSyncPlaidItem() {
  const invalidate = useInvalidateBankData()
  return useMutation({
    mutationFn: (itemId: number) =>
      unwrap(api.POST('/api/v1/plaid/items/{itemId}/sync', { params: { path: { itemId } } })),
    // A failed sync changes the bank's status, so refresh either way.
    onSettled: invalidate,
  })
}

/** Unlinks a bank: revoked at Plaid (stops billing); its accounts and history are kept. */
export function useUnlinkPlaidItem() {
  const invalidate = useInvalidateBankData()
  return useMutation({
    mutationFn: (itemId: number) =>
      unwrap(api.DELETE('/api/v1/plaid/items/{itemId}', { params: { path: { itemId } } })),
    onSuccess: invalidate,
  })
}

/** Starts a Plaid Hosted Link session: a new bank, or logging in again to a linked one (itemId). */
export function useStartLink() {
  return useMutation({
    mutationFn: (itemId: number | null) =>
      itemId === null
        ? unwrap(api.POST('/api/v1/plaid/link'))
        : unwrap(api.POST('/api/v1/plaid/items/{itemId}/link', { params: { path: { itemId } } })),
  })
}

/**
 * Checks a link session until it ends. The server can't be reached by Plaid
 * (Tailscale only), so the page asks: every few seconds while it is visible,
 * and when the user comes back from Plaid's tab. Checking is free and safe to
 * repeat; the bank is stored the first time it reports completed.
 */
export function useLinkSession(sessionId: number | null) {
  const invalidate = useInvalidateBankData()
  return useQuery({
    queryKey: queryKeys.linkSession(sessionId ?? 0),
    enabled: sessionId !== null,
    queryFn: async () => {
      const s = await unwrap(
        api.POST('/api/v1/plaid/link/{sessionId}/complete', { params: { path: { sessionId: sessionId! } } }),
      )
      if (s.status === 'completed') await invalidate()
      return s
    },
    refetchInterval: (q) => (q.state.data?.status === 'pending' ? 5000 : false),
    refetchOnWindowFocus: (q) => q.state.data?.status === 'pending',
    retry: false,
    gcTime: 0,
  })
}
