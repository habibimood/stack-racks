import type { RouteObject } from 'react-router'

import { RequireAuth } from '@/auth/require-auth'
import { AppLayout, type RouteHandle } from '@/components/app-layout'
import { AccountsPage } from '@/pages/accounts'
import { LoginPage } from '@/pages/login'
import {
  BudgetsPage,
  CategoriesPage,
  DashboardPage,
  NotFoundPage,
  ReportsPage,
  SettingsPage,
  TransactionsPage,
} from '@/pages/placeholders'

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
      { index: true, element: <DashboardPage />, ...page('Dashboard') },
      { path: 'transactions', element: <TransactionsPage />, ...page('Transactions') },
      { path: 'budgets', element: <BudgetsPage />, ...page('Budgets') },
      { path: 'reports', element: <ReportsPage />, ...page('Reports') },
      { path: 'accounts', element: <AccountsPage />, ...page('Accounts') },
      { path: 'categories', element: <CategoriesPage />, ...page('Categories & Rules') },
      { path: 'settings', element: <SettingsPage />, ...page('Settings') },
      { path: '*', element: <NotFoundPage />, ...page('Not found') },
    ],
  },
]
