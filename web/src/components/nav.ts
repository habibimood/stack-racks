import {
  ArrowLeftRight,
  ChartColumn,
  Landmark,
  LayoutDashboard,
  PiggyBank,
  Settings,
  Tags,
  type LucideIcon,
} from 'lucide-react'

export interface NavItem {
  title: string
  path: string
  icon: LucideIcon
}

export const mainNav: NavItem[] = [
  { title: 'Dashboard', path: '/', icon: LayoutDashboard },
  { title: 'Transactions', path: '/transactions', icon: ArrowLeftRight },
  { title: 'Budgets', path: '/budgets', icon: PiggyBank },
  { title: 'Reports', path: '/reports', icon: ChartColumn },
  { title: 'Accounts', path: '/accounts', icon: Landmark },
  { title: 'Categories & Rules', path: '/categories', icon: Tags },
]

export const secondaryNav: NavItem[] = [{ title: 'Settings', path: '/settings', icon: Settings }]
