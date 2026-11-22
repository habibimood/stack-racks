import {
  ArrowLeftRight,
  CalendarClock,
  ChartColumn,
  Lightbulb,
  Goal,
  Landmark,
  LayoutDashboard,
  PiggyBank,
  Tags,
  UserRound,
  type LucideIcon,
} from 'lucide-react'

export interface NavItem {
  title: string
  path: string
  icon: LucideIcon
  /** Sub-pages, shown nested under the item (hidden while the sidebar is collapsed to icons). */
  children?: NavItem[]
}

export const mainNav: NavItem[] = [
  { title: 'Dashboard', path: '/', icon: LayoutDashboard },
  { title: 'Transactions', path: '/transactions', icon: ArrowLeftRight },
  {
    title: 'Budgets',
    path: '/budgets',
    icon: PiggyBank,
    children: [
      { title: 'Goals', path: '/budgets/goals', icon: Goal },
      { title: 'Recurring', path: '/budgets/recurring', icon: CalendarClock },
      { title: 'Insights', path: '/budgets/insights', icon: Lightbulb },
    ],
  },
  { title: 'Reports', path: '/reports', icon: ChartColumn },
  { title: 'Accounts', path: '/accounts', icon: Landmark },
  { title: 'Categories & Rules', path: '/categories', icon: Tags },
]

export const secondaryNav: NavItem[] = [{ title: 'Profile', path: '/profile', icon: UserRound }]

/** Whether pathname is at path or under it ("/budgets" matches "/budgets/builder", not "/budgetsx"). */
export function isUnder(pathname: string, path: string): boolean {
  if (path === '/') return pathname === '/'
  return pathname === path || pathname.startsWith(`${path}/`)
}
