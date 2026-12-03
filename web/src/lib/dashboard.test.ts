import type { MonthBudget } from '@/lib/budgets'
import type { Bill } from '@/lib/recurring'

import { greeting, stripAccounts, topBudgets, upcomingBills } from './dashboard'

describe('greeting', () => {
  it('uses the name when set', () => {
    expect(greeting('Sam')).toBe('Hello, Sam!')
    expect(greeting('  Sam ')).toBe('Hello, Sam!')
  })
  it('says hello without one', () => {
    expect(greeting('')).toBe('Hello!')
    expect(greeting('   ')).toBe('Hello!')
    expect(greeting(undefined)).toBe('Hello!')
  })
})

const cat = (id: number, name: string) => ({ id, name }) as MonthBudget['categories'][number]['category']
const row = (id: number, name: string, budget: number | null) =>
  ({ category: cat(id, name), budgeted_cents: budget, spent_cents: 100 }) as MonthBudget['categories'][number]

describe('topBudgets', () => {
  it('keeps the server order (largest budget first) and leaves out $0 and unset budgets', () => {
    const b = {
      categories: [row(1, 'Rent', 150000), row(2, 'Food', 60000), row(3, 'Gas', 20000), row(4, 'Travel', 10000), row(5, 'Gifts', 0), row(6, 'Bars', null)],
    } as MonthBudget
    expect(topBudgets(b).map((c) => c.category.name)).toEqual(['Rent', 'Food', 'Gas'])
    expect(topBudgets({ categories: [row(5, 'Gifts', 0), row(6, 'Bars', null)] } as MonthBudget)).toEqual([])
  })
})

const bill = (id: string, name: string, next: string) => ({ id, name, next_date: next }) as Bill

describe('upcomingBills', () => {
  it('sorts by next date, flags late ones, and keeps 5', () => {
    const bills = [
      bill('a', 'Netflix', '2026-11-25'),
      bill('b', 'Gym', '2026-11-20'),
      bill('c', 'Rent', '2026-12-01'),
      bill('d', 'Phone', '2026-11-22'),
      bill('e', 'Internet', '2026-11-28'),
      bill('f', 'Water', '2026-12-03'),
      bill('g', 'Apple', '2026-11-22'),
    ]
    const out = upcomingBills(bills, '2026-11-22')
    expect(out.map((b) => [b.name, b.late])).toEqual([
      ['Gym', true],
      ['Apple', false],
      ['Phone', false],
      ['Netflix', false],
      ['Internet', false],
    ])
  })
})

describe('stripAccounts', () => {
  it('drops archived accounts and orders by type, then name', () => {
    const acct = (id: number, name: string, type: string, archived = false) =>
      ({ id, name, type, archived }) as Parameters<typeof stripAccounts>[0][number]
    const out = stripAccounts([
      acct(1, 'Freedom', 'credit_card'),
      acct(2, 'Savings', 'savings'),
      acct(3, 'Old checking', 'checking', true),
      acct(4, 'Blue Cash', 'credit_card'),
      acct(5, 'Checking', 'checking'),
    ])
    expect(out.map((a) => a.name)).toEqual(['Checking', 'Savings', 'Blue Cash', 'Freedom'])
  })
})
