import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { currentMonth, formatMonth, shiftMonth } from '@/lib/month'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'

const future = new Date(Date.now() + 3600_000).toISOString()
const month = currentMonth()
const prev = shiftMonth(month, -1)

function cat(id: number, name: string, color: string) {
  return { id, name, kind: 'expense', plaid_primary: null, custom: false, color, budget_group: 'wants' }
}
const food = cat(3, 'Food & Drink', '#f97316')
const fun = cat(7, 'Entertainment', '#a855f7')

function point(income: number, spending: number, rate: number | null) {
  return { income_cents: income, spending_cents: spending, saved_cents: income - spending, rate_bp: rate }
}

function insights(o: Record<string, unknown> = {}) {
  return {
    month,
    today: `${month}-10`,
    through_day: 10,
    top_categories: [
      { category: food, amount_cents: 45000, previous_cents: 30000, change_cents: 15000, change_percent: 50 },
      { category: fun, amount_cents: 8000, previous_cents: 10000, change_cents: -2000, change_percent: -20 },
      { category: null, amount_cents: 1200, previous_cents: 0, change_cents: 1200, change_percent: null },
    ],
    streak_through: prev,
    overspending: [
      {
        category: food, streak_months: 4, since: shiftMonth(prev, -3), over_cents: 51000, average_over_cents: 12750,
        budgeted_cents: 30000, spent_cents: 51000,
      },
    ],
    savings: {
      month: point(400000, 95000, 7625),
      trend: Array.from({ length: 12 }, (_, i) => ({ month: shiftMonth(month, i - 11), ...point(100000, 120000, -2000) })),
      year_to_date: point(700000, 255000, 6357),
      all_time: point(800000, 900000, -1250),
      since: '2025-06-01',
    },
    ...o,
  }
}

function api(data = insights(), months: string[] = []) {
  serve({
    'GET /api/v1/insights': (req) => {
      const m = new URL(req.url).searchParams.get('month') ?? ''
      months.push(m)
      return json(200, m === month ? data : { ...data, month: m, through_day: null, streak_through: m })
    },
    'GET /api/v1/accounts': () => json(200, { accounts: [] }),
    'GET /api/v1/reports/monthly/transactions': () =>
      json(200, { month, flow: 'spending', category_id: food.id, total_cents: 45000, transactions: [] }),
  })
}

describe('insights page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('shows top categories with their change from last month', async () => {
    api()
    renderAt('/budgets/insights')

    const top = await screen.findByRole('list', { name: 'Top categories' })
    const rows = within(top).getAllByRole('listitem')
    expect(rows.map((r) => r.getAttribute('aria-label'))).toEqual(['Food & Drink', 'Entertainment', 'Uncategorized'])
    expect(rows[0]).toHaveTextContent('$450.00')
    expect(rows[0]).toHaveTextContent('$300.00 last month')
    expect(within(rows[0]).getByLabelText('up $150.00, +50%')).toHaveClass('text-negative')
    expect(within(rows[1]).getByLabelText('down $20.00, -20%')).toHaveClass('text-positive')
    expect(rows[2]).toHaveTextContent('Nothing last month')
    expect(within(rows[2]).getByLabelText('new this month')).toHaveTextContent('New')
    expect(screen.getByText(/1–10 compared with .* 1–10/)).toBeInTheDocument()
  })

  it("opens a category's transactions", async () => {
    const user = userEvent.setup()
    api()
    renderAt('/budgets/insights')

    const top = await screen.findByRole('list', { name: 'Top categories' })
    await user.click(within(top).getAllByRole('button')[0])
    expect(await screen.findByRole('dialog')).toHaveTextContent('Food & Drink')
  })

  it('lists categories over budget month after month', async () => {
    api()
    renderAt('/budgets/insights')

    const over = await screen.findByRole('list', { name: 'Over budget month after month' })
    expect(within(over).getAllByRole('listitem')).toHaveLength(1)
    const food = within(over).getByRole('listitem')
    expect(food).toHaveTextContent('4 months in a row, since')
    expect(food).toHaveTextContent('$510.00 over')
    expect(food).toHaveTextContent('about $127.50 a month')
    expect(food).toHaveTextContent('$510.00 of $300.00')
    expect(screen.getByRole('link', { name: 'Edit budgets' })).toHaveAttribute('href', '/budgets/builder')
  })

  it('shows the savings rate for the month, the year, and all time', async () => {
    api()
    renderAt('/budgets/insights')

    const thisMonth = await screen.findByLabelText(`${formatMonth(month)} so far`)
    expect(thisMonth).toHaveTextContent('76.3%')
    expect(thisMonth).toHaveTextContent('$3,050.00 saved of $4,000.00')
    expect(screen.getByLabelText(`${month.slice(0, 4)} so far`)).toHaveTextContent('63.6%')
    const all = screen.getByLabelText('All time, since Jun 2025')
    expect(all).toHaveTextContent('-12.5%')
    expect(all).toHaveTextContent('$1,000.00 more spent than earned')
    expect(screen.getByRole('img', { name: 'Savings rate by month' })).toBeInTheDocument()
  })

  it('steps back to a full month', async () => {
    const user = userEvent.setup()
    const months: string[] = []
    api(insights(), months)
    const router = renderAt('/budgets/insights')

    expect(await screen.findByRole('button', { name: 'Next month' })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: 'Previous month' }))
    expect(await screen.findByText(/^Compared with /)).toBeInTheDocument()
    expect(months).toEqual([month, prev])
    expect(router.state.location.search).toBe(`?month=${prev}`)
  })

  it('says when there is nothing to show', async () => {
    api(insights({ top_categories: [], overspending: [] }))
    renderAt('/budgets/insights')
    expect(await screen.findByText('No spending yet')).toBeInTheDocument()
    expect(screen.getByText('No repeat overspending')).toBeInTheDocument()
  })
})
