import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, unwrap, type Schemas } from './client'

// Query hooks, one per read endpoint as pages need them.

export const queryKeys = {
  accounts: ['accounts'] as const,
  categories: ['categories'] as const,
  reports: ['reports'] as const,
  monthlyReport: (month: string) => ['reports', 'monthly', month] as const,
  categoryTransactions: (month: string, flow: string, categoryId: number | null) =>
    ['reports', 'monthly', month, 'transactions', flow, categoryId ?? 'none'] as const,
  budgets: ['budgets'] as const,
  monthBudget: (month: string) => ['budgets', month] as const,
  settings: ['settings'] as const,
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

export function useMonthlyReport(month: string) {
  return useQuery({
    queryKey: queryKeys.monthlyReport(month),
    queryFn: () => unwrap(api.GET('/api/v1/reports/monthly', { params: { query: { month } } })),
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

export function useMonthBudget(month: string) {
  return useQuery({
    queryKey: queryKeys.monthBudget(month),
    queryFn: () => unwrap(api.GET('/api/v1/budgets', { params: { query: { month } } })),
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
    onSuccess: (data) => qc.setQueryData(queryKeys.settings, data),
  })
}

export function useUpdateCategoryColor() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, color }: { id: number; color: string }) =>
      unwrap(api.PATCH('/api/v1/categories/{categoryId}', { params: { path: { categoryId: id } }, body: { color } })),
    // Category colors are embedded in reports and budgets too.
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: queryKeys.categories }),
        qc.invalidateQueries({ queryKey: queryKeys.reports }),
        qc.invalidateQueries({ queryKey: queryKeys.budgets }),
      ]),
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
        qc.invalidateQueries({ queryKey: ['transactions'] }),
      ]),
  })
}
