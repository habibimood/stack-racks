import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { currentMonth, shiftMonth } from '@/lib/month'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'

const future = new Date(Date.now() + 3600_000).toISOString()
const month = currentMonth()
const next = shiftMonth(month, 1)

const cat = (id: number, name: string, color: string, icon = 'category') => ({
  id, name, color, kind: 'expense', plaid_primary: null, custom: false, budget_group: 'wants', icon,
})
const food = cat(8, 'Food & Drink', '#f59e0b', 'restaurant')
const shopping = cat(9, 'General Merchandise', '#3b82f6')
const travel = cat(16, 'Travel', '#14b8a6')
const rent = cat(12, 'Rent & Utilities', '#6366f1')

function account(id: number, name: string, type: string, cents: number | null, o: Record<string, unknown> = {}) {
  return {
    id, name, type, institution: 'Bank of America', opening_balance_cents: 0, opening_balance_date: null,
    color: '#3b82f6', archived: false, archived_at: null, created_at: future, updated_at: future, linked: true,
    plaid_item_id: 1, mask: '1234',
    balance: cents === null ? null : { current_cents: cents, available_cents: null, limit_cents: null, as_of: future },
    ...o,
  }
}

function row(c: ReturnType<typeof cat>, o: Record<string, unknown>) {
  return {
    category: c, default_cents: null, override_cents: null, budgeted_cents: null, spent_cents: 0,
    remaining_cents: null, projected_cents: 0, alert: 'none', transaction_count: 0, ...o,
  }
}

const budget = {
  month,
  period: { status: 'current', days_in_month: 30, days_elapsed: 15 },
  categories: [
    // Server order: largest budget first, then $0, then none.
    row(food, { default_cents: 30000, budgeted_cents: 30000, spent_cents: 42000, remaining_cents: -12000 }),
    row(shopping, { default_cents: 10000, budgeted_cents: 10000, spent_cents: 5000, remaining_cents: 5000 }),
    row(rent, { default_cents: 0, budgeted_cents: 0, spent_cents: 0, remaining_cents: 0 }),
    row(travel, { spent_cents: 7700 }),
  ],
  totals: {
    budgeted_cents: 40000, spent_cents: 54700, spent_in_budgeted_cents: 47000, remaining_cents: -7000,
    unbudgeted_spending_cents: 7700, projected_in_budgeted_cents: 94000,
  },
  alert_percent: 80,
  top_over: [{ category: food, over_cents: 12000 }],
}

const goal = (id: number, name: string, saved: number, target: number, o: Record<string, unknown> = {}) => ({
  id, name, target_cents: target, target_month: null, priority: id, completed_at: null, saved_cents: saved,
  remaining_cents: target - saved, monthly_needed_cents: null, projected_month: null, on_track: null, ...o,
})
const flow = { month, deposits_cents: 0, withdrawals_cents: 0, interest_cents: 0, contributed_cents: 0 }
const goals = {
  month, balance_cents: 250000,
  accounts: [{ id: 2, name: 'Savings', balance_cents: 250000, balance_updated_at: null }],
  goals: [goal(1, 'Trip', 150000, 200000, { target_month: next }), goal(2, 'New car', 100000, 1000000)],
  completed: [], this_month: flow, history: [flow], average_contribution_cents: 0, needed_this_month_cents: 0,
}

const totals = { income_cents: 500000, spending_cents: 54700, net_savings_cents: 445300, received_from_people_cents: 0, sent_to_people_cents: 0, net_cash_flow_cents: 445300 }
const report = {
  month, account_id: null, totals,
  spending_by_category: [
    { category: food, amount_cents: 42000, transaction_count: 9 },
    { category: travel, amount_cents: 7700, transaction_count: 1 },
    { category: shopping, amount_cents: 5000, transaction_count: 2 },
  ],
  income_by_category: [], top_merchants: [], accounts: [], trend: [],
}

const today = `${month}-15`
const bill = (id: string, name: string, nextDate: string, o: Record<string, unknown> = {}) => ({
  id, name, category: rent, cadence: 'monthly', occurrences: 6, typical_cents: 1599, varies: false,
  monthly_cents: 1599, yearly_cents: 19188, first_date: '2026-01-05', last_date: '2026-10-05', last_cents: 1599,
  next_date: nextDate, ...o,
})
const recurring = {
  month, today,
  bills: [
    bill('n', 'Netflix', `${month}-20`),
    bill('e', 'Electric', `${month}-10`, { typical_cents: 9000, varies: true }),
    bill('r', 'Rent', `${next}-01`, { typical_cents: 150000 }),
  ],
  calendar: [], dismissed: [], monthly_cents: 160599, yearly_cents: 0, paid_cents: 0, due_cents: 10599,
}

function api(o: Record<string, unknown> = {}) {
  const routes: Record<string, unknown> = {
    settings: { report_view: 'pie', budget_alert_percent: 80, display_name: 'Sam', updated_at: future },
    accounts: {
      accounts: [
        account(1, 'Freedom Unlimited', 'credit_card', -50000, { institution: 'Chase', color: '#0ea5e9' }),
        account(2, 'Everyday Checking', 'checking', 123456),
        account(3, 'Old Savings', 'savings', 100, { archived: true }),
      ],
    },
    budget, goals, report, recurring, ...o,
  }
  serve({
    'GET /api/v1/settings': () => json(200, routes.settings),
    'GET /api/v1/accounts': () => json(200, routes.accounts),
    'GET /api/v1/budgets': () => json(200, routes.budget),
    'GET /api/v1/goals': () => json(200, routes.goals),
    'GET /api/v1/reports/monthly': () => json(200, routes.report),
    'GET /api/v1/recurring': () => json(200, routes.recurring),
  })
}

/** Text without aria-hidden parts (icons are font ligatures: their name is in the DOM). */
const shownText = (el: HTMLElement) => {
  const copy = el.cloneNode(true) as HTMLElement
  copy.querySelectorAll('[aria-hidden]').forEach((n) => n.remove())
  return copy.textContent
}

/** A dashboard card's link (the sidebar has links with the same names). */
const cellLink = (name: RegExp) =>
  screen.getAllByRole('link', { name }).find((a) => a.closest('[data-slot="sidebar"]') === null)!

describe('dashboard', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('greets the owner by name', async () => {
    api()
    renderAt('/')
    expect(await screen.findByRole('heading', { level: 2, name: 'Hello, Sam!' })).toBeInTheDocument()
  })

  it('shows every open account balance in a row', async () => {
    api()
    renderAt('/')
    const strip = await screen.findByRole('list', { name: 'Account balances' })
    const cards = within(strip).getAllByRole('listitem')
    expect(cards.map((c) => c.getAttribute('aria-label'))).toEqual(['Everyday Checking', 'Freedom Unlimited'])
    expect(cards[0]).toHaveTextContent('$1,234.56')
    expect(cards[0]).toHaveTextContent('Bank of America · Checking · ••1234')
    expect(within(cards[1]).getByText('-$500.00')).toHaveClass('text-negative')
  })

  it("tracks this month's budget with the top 3 budgets and opens Budgets", async () => {
    const user = userEvent.setup()
    api()
    const router = renderAt('/')
    const top = await screen.findByRole('list', { name: 'Top budgets' })
    const rows = within(top).getAllByRole('listitem')
    // Largest budget first; the $0 budget (Rent) and unbudgeted Travel are left out.
    expect(rows.map((r) => r.getAttribute('aria-label'))).toEqual(['Food & Drink', 'General Merchandise'])
    expect(rows[0]).toHaveTextContent('$420.00 of $300.00')
    // Each category shows its icon in its color.
    const icon = rows[0].querySelector('.material-symbols-rounded') as HTMLElement
    expect(icon).toHaveTextContent('restaurant')
    expect(icon).toHaveStyle({ color: '#f59e0b' })
    expect(rows[1]).toHaveTextContent('$50.00 of $100.00')
    expect(screen.getByText('$70.00 over budget')).toBeInTheDocument()
    expect(screen.getByRole('progressbar', { name: 'Budget used' })).toHaveAttribute('aria-valuenow', '100')

    await user.click(cellLink(/^Budget/))
    await waitFor(() => expect(router.state.location.pathname).toBe('/budgets'))
  })

  it('shows goal progress and opens Goals', async () => {
    const user = userEvent.setup()
    api()
    const router = renderAt('/')
    const list = await screen.findByRole('list', { name: 'Goals' })
    expect(within(list).getByLabelText('Trip')).toHaveTextContent('$1,500.00 of $2,000.00')
    expect(within(list).getByRole('progressbar', { name: 'Trip progress' })).toHaveAttribute('aria-valuenow', '75')
    expect(screen.getByText('$2,500.00')).toBeInTheDocument()

    await user.click(cellLink(/^Goals/))
    await waitFor(() => expect(router.state.location.pathname).toBe('/budgets/goals'))
  })

  it('shows the spending pie and opens Reports', async () => {
    const user = userEvent.setup()
    api()
    const router = renderAt('/')
    const legend = await screen.findByRole('list', { name: 'Spending by category' })
    expect(within(legend).getAllByRole('listitem').map(shownText)).toEqual([
      'Food & Drink77%', 'Travel14%', 'General Merchandise9%',
    ])
    expect(screen.getByText('$547.00')).toBeInTheDocument()

    await user.click(cellLink(/^Spending by category/))
    await waitFor(() => expect(router.state.location.pathname).toBe('/reports'))
  })

  it('lists upcoming bills soonest first and opens Recurring', async () => {
    const user = userEvent.setup()
    api()
    const router = renderAt('/')
    const list = await screen.findByRole('list', { name: 'Upcoming bills' })
    const rows = within(list).getAllByRole('listitem')
    expect(rows.map((r) => r.getAttribute('aria-label'))).toEqual(['Electric', 'Netflix', 'Rent'])
    expect(rows[0]).toHaveTextContent(/Late · expected/)
    expect(rows[0]).toHaveTextContent('~$90.00')
    expect(rows[1]).toHaveTextContent('$15.99')
    expect(screen.getByText('$105.99')).toBeInTheDocument()

    await user.click(cellLink(/^Upcoming bills/))
    await waitFor(() => expect(router.state.location.pathname).toBe('/budgets/recurring'))
  })

  it('says when there is nothing yet', async () => {
    api({
      settings: { report_view: 'pie', budget_alert_percent: 80, display_name: '', updated_at: future },
      accounts: { accounts: [] },
      goals: { ...goals, accounts: [], balance_cents: 0, goals: [] },
      report: { ...report, spending_by_category: [], totals: { ...totals, spending_cents: 0 } },
      recurring: { ...recurring, bills: [] },
    })
    renderAt('/')
    expect(await screen.findByRole('heading', { level: 2, name: 'Hello!' })).toBeInTheDocument()
    expect(await screen.findByText(/No accounts yet/)).toBeInTheDocument()
    expect(await screen.findByText('No goals yet. Set one to start saving toward it.')).toBeInTheDocument()
    expect(screen.getByText('No savings account linked')).toBeInTheDocument()
    expect(screen.getByText('No spending yet this month.')).toBeInTheDocument()
    expect(screen.getByText('No recurring bills found yet.')).toBeInTheDocument()
  })
})
