import {
  ArrowLeftRight,
  ChartColumn,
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
}

export const mainNav: NavItem[] = [
  { title: 'Dashboard', path: '/', icon: LayoutDashboard },
  { title: 'Transactions', path: '/transactions', icon: ArrowLeftRight },
  { title: 'Budgets', path: '/budgets', icon: PiggyBank },
  { title: 'Goals', path: '/goals', icon: Goal },
  { title: 'Reports', path: '/reports', icon: ChartColumn },
  { title: 'Accounts', path: '/accounts', icon: Landmark },
  { title: 'Categories & Rules', path: '/categories', icon: Tags },
]

export const secondaryNav: NavItem[] = [{ title: 'Profile', path: '/profile', icon: UserRound }]
