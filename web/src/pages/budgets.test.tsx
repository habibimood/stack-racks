import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { currentMonth, formatMonth, shiftMonth } from '@/lib/month'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'

const future = new Date(Date.now() + 3600_000).toISOString()
const cat = (id: number, name: string, color: string) => ({
  id, name, color, kind: 'expense', plaid_primary: null, custom: false,
})
const dining = cat(8, 'Food & Drink', '#f59e0b')
const groceries = cat(23, 'Groceries', '#059669')
const shopping = cat(9, 'General Merchandise', '#3b82f6')
const travel = cat(16, 'Travel', '#14b8a6')
const gifts = cat(30, 'Gifts', '#ec4899')

type Status = 'past' | 'current' | 'future'

function row(c: ReturnType<typeof cat>, o: Record<string, unknown>) {
  return {
    category: c, default_cents: null, override_cents: null, budgeted_cents: null, spent_cents: 0,
    remaining_cents: null, projected_cents: 0, alert: 'none', transaction_count: 0, ...o,
  }
}

/** November: dining and shopping over, groceries under. */
function overBudget(month: string, status: Status = 'past') {
  return {
    month,
    period: { status, days_in_month: 30, days_elapsed: status === 'current' ? 15 : status === 'past' ? 30 : 0 },
    categories: [
      // Server order: largest budget first, then $0, then none.
      row(groceries, { default_cents: 50000, override_cents: 60000, budgeted_cents: 60000, spent_cents: 50000, remaining_cents: 10000, projected_cents: 50000, alert: 'near' }),
      row(dining, { default_cents: 30000, budgeted_cents: 30000, spent_cents: 42000, remaining_cents: -12000, projected_cents: status === 'current' ? 84000 : 42000, alert: 'reached', transaction_count: 9 }),
      row(shopping, { default_cents: 10000, budgeted_cents: 10000, spent_cents: 15000, remaining_cents: -5000, projected_cents: 15000, alert: 'reached' }),
      row(gifts, { default_cents: 0, budgeted_cents: 0, remaining_cents: 0 }),
      row(travel, { spent_cents: 7700 }),
    ],
    totals: {
      budgeted_cents: 100000, spent_cents: 114700, spent_in_budgeted_cents: 107000, remaining_cents: -7000,
      unbudgeted_spending_cents: 7700, projected_in_budgeted_cents: 149000,
    },
    alert_percent: 80,
    top_over: [
      { category: dining, over_cents: 12000 },
      { category: shopping, over_cents: 5000 },
    ],
  }
}

function underBudget(month: string) {
  return {
    month,
    period: { status: 'past', days_in_month: 31, days_elapsed: 31 },
    categories: [
      row(dining, { default_cents: 30000, budgeted_cents: 30000, spent_cents: 12000, remaining_cents: 18000, projected_cents: 12000 }),
      row(travel, {}),
    ],
    totals: {
      budgeted_cents: 30000, spent_cents: 12000, spent_in_budgeted_cents: 12000, remaining_cents: 18000,
      unbudgeted_spending_cents: 0, projected_in_budgeted_cents: 12000,
    },
    alert_percent: 80,
    top_over: [],
  }
}

function noBudgets(month: string) {
  return {
    month,
    period: { status: 'current', days_in_month: 30, days_elapsed: 3 },
    categories: [row(dining, { spent_cents: 2500 }), row(travel, {})],
    totals: {
      budgeted_cents: 0, spent_cents: 2500, spent_in_budgeted_cents: 0, remaining_cents: 0,
      unbudgeted_spending_cents: 2500, projected_in_budgeted_cents: 0,
    },
    alert_percent: 80,
    top_over: [],
  }
}

const historyMonths = (end: string) =>
  Array.from({ length: 12 }, (_, i) => {
    const month = shiftMonth(end, i - 11)
    const budgeted = i >= 9 ? 100000 : 0
    const spent = i === 10 ? 107000 : i >= 9 ? 80000 : 0
    return {
      month, budgeted_cents: budgeted, spent_in_budgeted_cents: spent,
      remaining_cents: budgeted - spent, over_category_count: i === 10 ? 2 : 0,
    }
  })

const reportTotals = (income: number, spending: number) => ({
  income_cents: income, spending_cents: spending, net_savings_cents: income - spending,
  sent_to_people_cents: 0, received_from_people_cents: 0, net_cash_flow_cents: income - spending,
})
const monthlyReport = (month: string) => ({
  month, account_id: null, totals: reportTotals(800000, 300000),
  spending_by_category: [{ category: travel, amount_cents: 7700, transaction_count: 1 }],
  income_by_category: [], top_merchants: [],
  accounts: [
    { account_id: 1, name: 'Everyday Checking', type: 'checking', color: '#3b82f6', spending_cents: 120000, income_cents: 800000 },
    { account_id: 2, name: 'Rewards Card', type: 'credit_card', color: '#8b5cf6', spending_cents: 180000, income_cents: 0 },
  ],
  trend: [],
})
const trendFor = (end: string, n: number) =>
  Array.from({ length: n }, (_, i) => ({ month: shiftMonth(end, i - (n - 1)), ...reportTotals(800000, 250000 + i * 10000) }))

interface Sent {
  method: string
  path: string
  body?: unknown
}

function api(budgetFor: (month: string) => unknown, sent: Sent[] = [], historyQueries: string[] = []) {
  const record = (req: Request) => {
    const path = new URL(req.url).pathname
    if (req.method === 'DELETE') {
      sent.push({ method: req.method, path })
      return new Response(null, { status: 204 })
    }
    void req.json().then((body) => sent.push({ method: req.method, path, body }))
    return json(200, { category_id: 1, month: null, amount_cents: 0 })
  }
  serve({
    'GET /api/v1/goals': () => json(200, goalsSummary()),
    'GET /api/v1/budgets': (req) => json(200, budgetFor(new URL(req.url).searchParams.get('month')!)),
    'GET /api/v1/budgets/history': (req) => {
      const q = new URL(req.url).searchParams
      historyQueries.push(q.toString())
      return json(200, { months: historyMonths(q.get('month')!) })
    },
    'GET /api/v1/reports/monthly': (req) => {
      const q = new URL(req.url).searchParams
      return json(200, { ...monthlyReport(q.get('month')!), trend: trendFor(q.get('month')!, Number(q.get('months'))) })
    },
    'GET /api/v1/reports/monthly/transactions': (req) =>
      json(200, {
        month: new URL(req.url).searchParams.get('month'), flow: 'spending', category: null, total_cents: 7700,
        transactions: [],
      }),
    'GET /api/v1/accounts': () => json(200, { accounts: [] }),
    'PATCH /api/v1/accounts/2': record,
    'PUT /api/v1/budgets/8': record,
    'PUT /api/v1/budgets/16': record,
    'DELETE /api/v1/budgets/8': record,
    'PUT /api/v1/budgets/8/months/2026-10': record,
    'PUT /api/v1/budgets/23/months/2026-10': record,
    'DELETE /api/v1/budgets/23/months/2026-10': record,
  })
}

const summary = () => screen.findByRole('region', { name: 'Budget summary' })

/** A savings account: $200 in this month (with $50 out) against the $250 the goals need. */
function goalsSummary() {
  const month = currentMonth()
  const flow = (m: string, o: Record<string, number> = {}) => ({
    month: m, deposits_cents: 0, withdrawals_cents: 0, interest_cents: 0, contributed_cents: 0, ...o,
  })
  return {
    month, balance_cents: 500000, accounts: [{ id: 3, name: 'Savings', balance_cents: 500000, balance_updated_at: null }],
    goals: [], completed: [], average_contribution_cents: 0, needed_this_month_cents: 25000,
    this_month: flow(month, { deposits_cents: 25000, withdrawals_cents: 5000, contributed_cents: 20000 }),
    history: Array.from({ length: 12 }, (_, i) => {
      const m = shiftMonth(month, i - 11)
      return m === month ? flow(m, { deposits_cents: 25000, withdrawals_cents: 5000, contributed_cents: 20000 }) : flow(m)
    }),
  }
}

describe('budgets page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('reports a past month over budget with its top categories', async () => {
    api((m) => overBudget(m))
    renderAt('/budgets?month=2026-10')

    const banner = await summary()
    expect(within(banner).getByText('You are $70.00 over budget.')).toBeInTheDocument()
    expect(
      within(banner).getByText(
        'Your top spend categories are Food & Drink ($120.00 over) and General Merchandise ($50.00 over).',
      ),
    ).toBeInTheDocument()
    expect(within(banner).queryByText(/At this pace/)).not.toBeInTheDocument()

    const list = screen.getByRole('list', { name: 'Budgeted categories' })
    const rows = within(list)
      .getAllByRole('listitem')
      .filter((r) => r.hasAttribute('aria-label'))
    // Largest budget first; the $0 and unset budgets are tucked away.
    expect(rows.map((r) => r.getAttribute('aria-label'))).toEqual(['Groceries', 'Food & Drink', 'General Merchandise'])
    expect(within(rows[1]).getByText('Over budget · 140%')).toBeInTheDocument()
    expect(within(rows[1]).getByText('$120.00 over')).toBeInTheDocument()
    expect(within(rows[1]).queryByText(/Projected/)).not.toBeInTheDocument()
    expect(within(rows[0]).getByText('83% used')).toBeInTheDocument()
    expect(within(rows[0]).getByText('This month only')).toBeInTheDocument()
    expect(within(rows[0]).getByText('$100.00 left')).toBeInTheDocument()
    expect(screen.getByText(/Flagged at 80% used/)).toBeInTheDocument()

    // Categories without a budget are one "Other" line.
    const other = within(list).getByRole('button', { name: /Other/ })
    expect(other).toHaveTextContent('$77.00')
  })

  it('keeps $0 and unset budgets in a closed "Blank/Not Set Budgets" section', async () => {
    const user = userEvent.setup()
    api((m) => overBudget(m))
    renderAt('/budgets?month=2026-10')

    const toggle = await screen.findByRole('button', { name: /Blank\/Not Set Budgets/ })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(toggle).toHaveTextContent('2 categories with a $0 budget or none')
    expect(screen.queryByRole('list', { name: 'Blank or not set budgets' })).not.toBeInTheDocument()

    await user.click(toggle)
    const blank = await screen.findByRole('list', { name: 'Blank or not set budgets' })
    const rows = within(blank).getAllByRole('listitem')
    expect(rows.map((r) => r.getAttribute('aria-label'))).toEqual(['Gifts', 'Travel'])
    expect(rows[0]).toHaveTextContent('$0.00 of $0.00')
    expect(rows[1]).toHaveTextContent('$77.00 · not set')
    expect(within(rows[0]).getByRole('button', { name: 'Edit budget for Gifts' })).toBeInTheDocument()

    // An unset one can be given a budget from here.
    await user.click(within(rows[1]).getByRole('button', { name: 'Set budget for Travel' }))
    expect(await screen.findByRole('dialog', { name: /Travel/ })).toBeInTheDocument()
  })

  it('lists unbudgeted spending under Other and opens a category', async () => {
    const user = userEvent.setup()
    api((m) => overBudget(m))
    renderAt('/budgets?month=2026-10')

    await user.click(await screen.findByRole('button', { name: /Other/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Other' })
    expect(within(dialog).getByLabelText('Other total')).toHaveTextContent('$77.00')
    await user.click(within(dialog).getByRole('button', { name: 'Travel transactions' }))
    const travelDialog = await screen.findByRole('dialog', { name: 'Travel' })
    expect(within(travelDialog).getByRole('heading', { name: 'Travel' })).toBeInTheDocument()
    // The Other popup closed when Travel opened.
    expect(screen.queryByRole('dialog', { name: 'Other' })).not.toBeInTheDocument()
  })

  it("opens a budgeted category's transactions", async () => {
    const user = userEvent.setup()
    api((m) => overBudget(m))
    renderAt('/budgets?month=2026-10')

    await user.click(await screen.findByRole('button', { name: 'Food & Drink transactions' }))
    expect(await screen.findByRole('dialog', { name: 'Food & Drink' })).toBeInTheDocument()
  })

  it('charts spending by account and the savings rate', async () => {
    const user = userEvent.setup()
    const sent: Sent[] = []
    api((m) => overBudget(m), sent)
    renderAt('/budgets?month=2026-10')

    const accounts = await screen.findByRole('list', { name: 'Spending by account' })
    const lines = within(accounts).getAllByRole('listitem')
    expect(lines[0]).toHaveTextContent('Rewards Card$1,800.0060%')
    expect(lines[1]).toHaveTextContent('Everyday Checking$1,200.0040%')
    expect(within(lines[0]).getByRole('link')).toHaveAttribute('href', '/transactions?month=2026-10&account=2')
    expect(screen.getByText('Total spent')).toBeInTheDocument()
    // $8,000 in, $3,000 spent: 63% saved (rounded).
    expect(screen.getByLabelText('Savings rate')).toHaveTextContent('63%')

    await user.click(within(lines[0]).getByRole('button', { name: 'Color for Rewards Card' }))
    await user.click(await screen.findByRole('option', { name: '#ec4899' }))
    await waitFor(() => expect(sent).toEqual([{ method: 'PATCH', path: '/api/v1/accounts/2', body: { color: '#ec4899' } }]))
  })

  it("shows this month's savings against what the goals need", async () => {
    api((m) => overBudget(m, 'current'))
    renderAt(`/budgets?month=${currentMonth()}`)

    const goals = await screen.findByRole('region', { name: 'Savings goals' })
    expect(goals).toHaveTextContent('Moved to savings$200.00 of $250.00 your goals need')
    expect(within(goals).getByRole('alert')).toHaveTextContent('You took $50.00 out of savings this month.')
    expect(within(goals).getByRole('link', { name: 'See goals' })).toHaveAttribute('href', '/budgets/goals')
  })

  it('congratulates a past month under budget', async () => {
    api((m) => underBudget(m))
    renderAt('/budgets?month=2026-10')

    const banner = await summary()
    expect(within(banner).getByText('Congrats! You are $180.00 under budget.')).toBeInTheDocument()
  })

  it('shows the pace and projection for the current month', async () => {
    const month = currentMonth()
    api((m) => overBudget(m, 'current'))
    renderAt(`/budgets?month=${month}`)

    const banner = await summary()
    expect(within(banner).getByText('So far you are $70.00 over budget.')).toBeInTheDocument()
    expect(
      within(banner).getByText(
        "At this pace you'll spend $1,490.00 of your $1,000.00 budget by month-end, $490.00 over.",
      ),
    ).toBeInTheDocument()
    expect(screen.getByText(/Day 15 of 30/)).toBeInTheDocument()
    const dining = screen.getByRole('listitem', { name: 'Food & Drink' })
    expect(within(dining).getByText('Projected $840.00')).toBeInTheDocument()
  })

  it('prompts to set budgets when there are none', async () => {
    const user = userEvent.setup()
    api((m) => noBudgets(m))
    renderAt('/budgets?month=2026-10')

    expect(await screen.findByText('No budgets for October 2026')).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Budget summary' })).not.toBeInTheDocument()
    // Every unbudgeted category can get a budget from "Add budget".
    await user.click(screen.getByRole('button', { name: 'Add budget' }))
    const dialog = await screen.findByRole('dialog', { name: 'Other' })
    expect(within(dialog).getByRole('button', { name: 'Set budget for Food & Drink' })).toBeInTheDocument()
  })

  it('sets a recurring budget from now on, in cents', async () => {
    const user = userEvent.setup()
    const sent: Sent[] = []
    api((m) => overBudget(m, 'current'), sent)
    renderAt(`/budgets?month=${currentMonth()}`)

    await user.click(await screen.findByRole('button', { name: 'Edit budget for Food & Drink' }))
    const dialog = await screen.findByRole('dialog', { name: 'Budget for Food & Drink' })
    const amount = within(dialog).getByLabelText('Monthly budget')
    expect(amount).toHaveValue('300.00')
    expect(within(dialog).getAllByRole('radio').map((r) => r.parentElement?.textContent)).toEqual([
      'Every month from now on',
      'This month only',
      'All months, including past',
    ])
    expect(within(dialog).getByRole('radio', { name: 'Every month from now on' })).toBeChecked()

    await user.clear(amount)
    await user.type(amount, '1,234.5')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))

    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toEqual({
      method: 'PUT',
      path: '/api/v1/budgets/8',
      body: { amount_cents: 123450, applies_from: 'this_month' },
    })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('rejects an amount that is not dollars and cents', async () => {
    const user = userEvent.setup()
    const sent: Sent[] = []
    api((m) => overBudget(m, 'current'), sent)
    renderAt(`/budgets?month=${currentMonth()}`)

    await user.click(await screen.findByRole('button', { name: 'Add budget' }))
    await user.click(await screen.findByRole('button', { name: 'Set budget for Travel' }))
    const dialog = await screen.findByRole('dialog', { name: 'Budget for Travel' })
    await user.type(within(dialog).getByLabelText('Monthly budget'), '12.345')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    expect(within(dialog).getByRole('alert')).toHaveTextContent(/Enter an amount/)
    expect(sent).toEqual([])
  })

  it('edits a past month only as that month or all months', async () => {
    const user = userEvent.setup()
    const sent: Sent[] = []
    api((m) => overBudget(m), sent)
    renderAt('/budgets?month=2026-10')

    await user.click(await screen.findByRole('button', { name: 'Edit budget for Food & Drink' }))
    let dialog = await screen.findByRole('dialog', { name: 'Budget for Food & Drink' })
    expect(within(dialog).getAllByRole('radio').map((r) => r.parentElement?.textContent)).toEqual([
      'This month only',
      'All months, including past',
    ])
    // Removing the recurring budget would not change a past month.
    expect(within(dialog).queryByRole('button', { name: 'Remove recurring budget' })).not.toBeInTheDocument()

    await user.click(within(dialog).getByRole('radio', { name: 'All months, including past' }))
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toEqual({
      method: 'PUT',
      path: '/api/v1/budgets/8',
      body: { amount_cents: 30000, applies_from: 'all_months' },
    })

    // A one-off budget can be changed or removed for that month.
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: 'Edit budget for Groceries' }))
    dialog = await screen.findByRole('dialog', { name: 'Budget for Groceries' })
    expect(within(dialog).getByRole('radio', { name: 'This month only' })).toBeChecked()
    await user.clear(within(dialog).getByLabelText('Monthly budget'))
    await user.type(within(dialog).getByLabelText('Monthly budget'), '650')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(sent).toHaveLength(2))
    expect(sent[1]).toEqual({ method: 'PUT', path: '/api/v1/budgets/23/months/2026-10', body: { amount_cents: 65000 } })

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: 'Edit budget for Groceries' }))
    dialog = await screen.findByRole('dialog', { name: 'Budget for Groceries' })
    await user.click(within(dialog).getByRole('button', { name: "Remove this month's budget" }))
    await waitFor(() => expect(sent).toHaveLength(3))
    expect(sent[2]).toEqual({ method: 'DELETE', path: '/api/v1/budgets/23/months/2026-10' })
  })

  it('charts income against spending for the last 12 months', async () => {
    api((m) => overBudget(m))
    renderAt('/budgets?month=2026-10')

    const table = await screen.findByRole('table', { name: 'Income and spending by month' })
    const rows = within(table).getAllByRole('row').slice(1)
    expect(rows).toHaveLength(12)
    expect(rows[11]).toHaveTextContent(`${formatMonth(currentMonth())}$8,000.00$3,600.00`)
  })

  it('renders the last 12 months of history up to now', async () => {
    const user = userEvent.setup()
    const historyQueries: string[] = []
    api((m) => overBudget(m), [], historyQueries)
    renderAt('/budgets?month=2026-10')

    await user.click(await screen.findByRole('radio', { name: 'Budget' }))
    const table = await screen.findByRole('table', { name: 'Budget history' })
    expect(historyQueries[0]).toBe(`month=${currentMonth()}&months=12`)
    const rows = within(table).getAllByRole('row').slice(1)
    expect(rows).toHaveLength(12)
    expect(within(rows[10]).getByText('$70.00 over')).toBeInTheDocument()
    expect(within(rows[11]).getByText('$200.00 under')).toBeInTheDocument()
    expect(within(rows[0]).getByText('No budget')).toBeInTheDocument()
  })
})
