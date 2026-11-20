import { Compass, type LucideIcon } from 'lucide-react'
import { Link } from 'react-router'

import { EmptyState } from '@/components/states'
import { Button } from '@/components/ui/button'
import { mainNav, secondaryNav } from '@/components/nav'

// Pages not built yet. Each says what it will show; they are replaced one by
// one as the owner shares design examples.

const nav = Object.fromEntries([...mainNav, ...secondaryNav].map((n) => [n.path, n.icon]))

function ComingSoon({ path, title, children }: { path: string; title: string; children: string }) {
  const icon: LucideIcon = nav[path] ?? Compass
  return (
    <EmptyState icon={icon} title={title}>
      {children}
    </EmptyState>
  )
}

export const DashboardPage = () => (
  <ComingSoon path="/" title="Dashboard coming soon">
    This month at a glance: spending vs. budget, income, net cash flow, and recent transactions.
  </ComingSoon>
)

export const TransactionsPage = () => (
  <ComingSoon path="/transactions" title="Transactions coming soon">
    Every transaction across your accounts, with search, filters, and recategorizing.
  </ComingSoon>
)

export const BudgetsPage = () => (
  <ComingSoon path="/budgets" title="Budgets coming soon">
    Monthly budgets per category: budgeted vs. spent, with one-month overrides.
  </ComingSoon>
)

export const ReportsPage = () => (
  <ComingSoon path="/reports" title="Reports coming soon">
    Monthly income, spending by category and account, top merchants, and trends.
  </ComingSoon>
)

export const CategoriesPage = () => (
  <ComingSoon path="/categories" title="Categories & rules coming soon">
    Your custom categories and the merchant rules that categorize transactions automatically.
  </ComingSoon>
)

export const SettingsPage = () => (
  <ComingSoon path="/settings" title="Settings coming soon">
    Link and re-link banks, run a sync, and manage your session.
  </ComingSoon>
)

export const NotFoundPage = () => (
  <EmptyState
    icon={Compass}
    title="Page not found"
    action={
      <Button asChild variant="outline" size="sm">
        <Link to="/">Back to dashboard</Link>
      </Button>
    }
  >
    That page doesn't exist.
  </EmptyState>
)
