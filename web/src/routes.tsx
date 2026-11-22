import { Navigate, type RouteObject } from 'react-router'

import { RequireAuth } from '@/auth/require-auth'
import { AppLayout, type RouteHandle } from '@/components/app-layout'
import { AccountsPage } from '@/pages/accounts'
import { BudgetBuilderPage } from '@/pages/budget-builder'
import { CategoriesPage } from '@/pages/categories'
import { LoginPage } from '@/pages/login'
import { NotFoundPage } from '@/pages/placeholders'
import { ProfilePage } from '@/pages/profile'
import { TransactionsPage } from '@/pages/transactions'

const page = (title: string) => ({ handle: { title } satisfies RouteHandle })

export const routes: RouteObject[] = [
  { path: '/login', element: <LoginPage /> },
  {
    element: (
      <RequireAuth>
        <AppLayout />
      </RequireAuth>
    ),
    children: [
      // Lazy: the charts library is most of the bundle.
      {
        index: true,
        lazy: () => import('@/pages/dashboard').then((m) => ({ Component: m.DashboardPage })),
        ...page('Dashboard'),
      },
      { path: 'transactions', element: <TransactionsPage />, ...page('Transactions') },
      {
        path: 'budgets',
        lazy: () => import('@/pages/budgets').then((m) => ({ Component: m.BudgetsPage })),
        ...page('Budgets'),
      },
      { path: 'budgets/builder', element: <BudgetBuilderPage />, ...page('Budget builder') },
      {
        path: 'budgets/goals',
        lazy: () => import('@/pages/goals').then((m) => ({ Component: m.GoalsPage })),
        ...page('Goals'),
      },
      {
        path: 'budgets/recurring',
        lazy: () => import('@/pages/recurring').then((m) => ({ Component: m.RecurringPage })),
        ...page('Recurring'),
      },
      {
        path: 'budgets/insights',
        lazy: () => import('@/pages/insights').then((m) => ({ Component: m.InsightsPage })),
        ...page('Insights'),
      },
      // Goals moved under Budgets.
      { path: 'goals', element: <Navigate to="/budgets/goals" replace /> },
      {
        path: 'reports',
        lazy: () => import('@/pages/reports').then((m) => ({ Component: m.ReportsPage })),
        ...page('Reports'),
      },
      { path: 'accounts', element: <AccountsPage />, ...page('Accounts') },
      { path: 'categories', element: <CategoriesPage />, ...page('Categories & Rules') },
      { path: 'profile', element: <ProfilePage />, ...page('Profile') },
      // Old bookmarks: the page was called Settings.
      { path: 'settings', element: <Navigate to="/profile" replace /> },
      { path: '*', element: <NotFoundPage />, ...page('Not found') },
    ],
  },
]
