import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { currentMonth, shiftMonth } from '@/lib/month'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'
import { pickOption } from '@/test/select'

const future = new Date(Date.now() + 3600_000).toISOString()
const cat = (id: number, name: string, color: string, kind = 'expense', custom = false) => ({
  id, name, color, kind, plaid_primary: null, custom,
})
const food = cat(8, 'Food & Drink', '#f59e0b')
const travel = cat(16, 'Travel', '#14b8a6')
const income = cat(1, 'Income', '#22c55e', 'income')

const totals = {
  income_cents: 500000, spending_cents: 145000, net_savings_cents: 355000,
  sent_to_people_cents: 0, received_from_people_cents: 0, net_cash_flow_cents: 355000,
}
const report = (month: string) => ({
  month, account_id: null, totals,
  spending_by_category: [
    { category: food, amount_cents: 72500, transaction_count: 16 },
    { category: travel, amount_cents: 72500, transaction_count: 2 },
  ],
  income_by_category: [{ category: income, amount_cents: 500000, transaction_count: 2 }],
  accounts: [], top_merchants: [], trend: [],
})
const budget = (month: string) => ({
  month,
  categories: [
    { category: food, default_cents: 50000, override_cents: null, budgeted_cents: 50000, spent_cents: 72500, remaining_cents: -22500, transaction_count: 16 },
    { category: travel, default_cents: null, override_cents: null, budgeted_cents: null, spent_cents: 72500, remaining_cents: null, transaction_count: 2 },
  ],
  totals: { budgeted_cents: 50000, spent_cents: 145000, spent_in_budgeted_cents: 72500, remaining_cents: -22500, unbudgeted_spending_cents: 72500 },
})

function api(
  reportView: 'pie' | 'treemap',
  patches: unknown[] = [],
  months: string[] = [],
  extra: Parameters<typeof serve>[0] = {},
) {
  let view = reportView
  serve({
    'GET /api/v1/settings': () => json(200, { report_view: view, budget_alert_percent: 80, display_name: '', updated_at: future }),
    'PATCH /api/v1/settings': (req) => {
      void req.json().then((b: { report_view: 'pie' | 'treemap' }) => patches.push(b))
      view = view === 'pie' ? 'treemap' : 'pie'
      return json(200, { report_view: view, budget_alert_percent: 80, display_name: '', updated_at: future })
    },
    'GET /api/v1/reports/monthly': (req) => {
      const m = new URL(req.url).searchParams.get('month')!
      months.push(m)
      return json(200, report(m))
    },
    'GET /api/v1/budgets': (req) => json(200, budget(new URL(req.url).searchParams.get('month')!)),
    ...extra,
  })
}

describe('reports page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('opens on the saved default view and lists categories with budget status', async () => {
    api('treemap')
    renderAt('/reports?month=2026-11')

    const list = await screen.findByRole('list', { name: 'Categories' })
    expect(screen.getByText('November 2026')).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: 'Squares' })).toHaveAttribute('aria-checked', 'true')
    expect(screen.queryByRole('button', { name: /set as default/i })).not.toBeInTheDocument()
    expect(within(list).getByText('Food & Drink')).toBeInTheDocument()
    expect(within(list).getByText('16 transactions · 145% of budget')).toBeInTheDocument()
    expect(within(list).getByText('2 transactions · No budget')).toBeInTheDocument()
    expect(within(list).getAllByText('$725.00')).toHaveLength(2)
    expect(screen.getByText('Under budget')).toBeInTheDocument() // treemap legend
    // Totals, money formatted from cents.
    expect(screen.getByText('$5,000.00')).toBeInTheDocument()
    expect(screen.getByText('$1,450.00')).toBeInTheDocument()
  })

  it('switches views and saves the new default on request', async () => {
    const patches: unknown[] = []
    api('pie', patches)
    renderAt('/reports?month=2026-11')

    await screen.findByText('Total expenses') // the donut's center label
    await userEvent.click(screen.getByRole('radio', { name: 'Squares' }))
    expect(screen.queryByText('Total expenses')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: /set as default/i }))

    await waitFor(() => expect(patches).toEqual([{ report_view: 'treemap' }]))
    await waitFor(() => expect(screen.queryByRole('button', { name: /set as default/i })).not.toBeInTheDocument())
  })

  it('shows income and moves between months', async () => {
    const months: string[] = []
    api('pie', [], months)
    const router = renderAt('/reports')

    await screen.findByRole('list', { name: 'Categories' })
    expect(months).toEqual([currentMonth()])
    expect(screen.getByRole('button', { name: 'Next month' })).toBeDisabled()

    await userEvent.click(screen.getByRole('radio', { name: 'Income' }))
    const list = screen.getByRole('list', { name: 'Categories' })
    expect(within(list).getByText('Income')).toBeInTheDocument()
    expect(within(list).queryByText('Food & Drink')).not.toBeInTheDocument()
    expect(screen.getByText('Total income')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Previous month' }))
    const prev = shiftMonth(currentMonth(), -1)
    await waitFor(() => expect(months).toContain(prev))
    expect(router.state.location.search).toBe(`?month=${prev}`)
  })

  it("opens a category's transactions in a popup with its total on top", async () => {
    const requests: string[] = []
    const txn = (over: Record<string, unknown>) => ({
      id: 1, account_id: 3, date: '2026-11-03', authorized_date: null, amount_cents: -4000,
      name: 'Starbucks', description: 'SQ *STARBUCKS 0423', merchant_name: 'Starbucks',
      merchant_logo_url: null, display_name: null, category: { ...food, plaid_primary: 'FOOD_AND_DRINK' },
      category_source: 'bank', category_overridden: false, rule_id: null, bank_category: null,
      plaid_category_detailed: 'FOOD_AND_DRINK_COFFEE', notes: null, hidden: false, pending: false,
      flow: 'spending', transfer_match_id: null, removed: false, removed_at: null, source: 'plaid',
      created_at: future, updated_at: future, ...over,
    })
    api('pie', [], [], {
      'GET /api/v1/accounts': () =>
        json(200, { accounts: [{ id: 3, name: 'Blue Cash', mask: '1008' }] }),
      'GET /api/v1/reports/monthly/transactions': (req) => {
        requests.push(new URL(req.url).search)
        return json(200, {
          month: '2026-11', flow: 'spending', total_cents: 72500,
          transactions: [
            txn({ id: 2, date: '2026-11-20', amount_cents: 1000, notes: 'Wrong order' }),
            txn({ id: 1, pending: true }),
          ],
        })
      },
    })
    renderAt('/reports?month=2026-11')

    const list = await screen.findByRole('list', { name: 'Categories' })
    await userEvent.click(within(list).getByText('Food & Drink'))

    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('heading', { name: 'Food & Drink' })).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Category total')).toHaveTextContent('$725.00')
    const rows = await within(dialog).findByRole('list', { name: 'Transactions' })
    expect(requests).toEqual(['?month=2026-11&flow=spending&category_id=8'])
    const items = within(rows).getAllByRole('listitem')
    expect(items).toHaveLength(2)
    // Newest first, as the server sends them: the refund, then the pending purchase.
    expect(within(items[0]).getByText('+$10.00')).toBeInTheDocument()
    expect(within(items[0]).getByText('Refund')).toBeInTheDocument()
    expect(within(items[0]).getByText('Fri, Nov 20')).toBeInTheDocument()
    expect(within(items[0]).getByText('Wrong order')).toBeInTheDocument()
    expect(within(items[1]).getByText('-$40.00')).toBeInTheDocument()
    expect(within(items[1]).getByText('Pending')).toBeInTheDocument()
    expect(within(items[1]).getByText('Starbucks')).toBeInTheDocument()
    expect(within(items[1]).getByText('SQ *STARBUCKS 0423')).toBeInTheDocument()
    expect(within(items[1]).getByText('Coffee')).toBeInTheDocument()
    expect(within(items[1]).getByText('Bank')).toBeInTheDocument()
    expect(within(items[1]).getByText('· Blue Cash ••1008')).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it("edits a transaction's category, as a merchant rule, and its notes", async () => {
    const patches: { path: string; body: unknown }[] = []
    let detailRequests = 0
    const starbucks = {
      id: 7, account_id: 3, date: '2026-11-03', authorized_date: null, amount_cents: -4000,
      name: 'Starbucks', description: 'SQ *STARBUCKS 0423', merchant_name: 'Starbucks',
      merchant_logo_url: null, display_name: null, category: food, category_source: 'bank',
      category_overridden: false, rule_id: null, bank_category: food, plaid_category_detailed: null,
      notes: null, hidden: false, pending: false, flow: 'spending', transfer_match_id: null,
      removed: false, removed_at: null, source: 'plaid', created_at: future, updated_at: future,
    }
    api('pie', [], [], {
      'GET /api/v1/accounts': () => json(200, { accounts: [] }),
      'GET /api/v1/categories': () => json(200, { categories: [food, travel, income] }),
      'GET /api/v1/reports/monthly/transactions': () => {
        detailRequests++
        return json(200, { month: '2026-11', flow: 'spending', total_cents: 4000, transactions: [starbucks] })
      },
      'PATCH /api/v1/transactions/7': (req) => {
        void req.json().then((b) => patches.push({ path: new URL(req.url).pathname, body: b }))
        return json(200, { ...starbucks, category: travel })
      },
    })
    renderAt('/reports?month=2026-11')
    const list = await screen.findByRole('list', { name: 'Categories' })
    await userEvent.click(within(list).getByText('Food & Drink'))
    const dialog = await screen.findByRole('dialog')

    await userEvent.click(await within(dialog).findByRole('button', { name: 'Edit Starbucks' }))
    // The form opens in its own popup on top of the category popup.
    const form = await screen.findByRole('form', { name: 'Edit Starbucks' })
    expect(screen.getByRole('heading', { name: 'Edit transaction' })).toBeInTheDocument()
    const category = within(form).getByLabelText('Category')
    await waitFor(() => expect(category).toHaveTextContent('Food & Drink'))
    expect(within(form).getByRole('button', { name: 'Save' })).toBeDisabled() // nothing changed yet
    expect(within(form).queryByRole('checkbox')).not.toBeInTheDocument() // rule only once the category changes

    await pickOption(category, 'Travel')
    await userEvent.click(within(form).getByRole('checkbox', { name: /create a rule for starbucks/i }))
    await userEvent.type(within(form).getByLabelText('Notes'), '  Airport coffee  ')
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(patches).toEqual([
        { path: '/api/v1/transactions/7', body: { category_id: 16, create_rule: true, notes: 'Airport coffee' } },
      ]),
    )
    // The form closes and the popup refetches.
    await waitFor(() => expect(screen.queryByRole('form')).not.toBeInTheDocument())
    expect(within(dialog).getByRole('list', { name: 'Transactions' })).toBeInTheDocument() // the category popup stays open
    await waitFor(() => expect(detailRequests).toBeGreaterThan(1))
  })

  it('asks for uncategorized transactions by "none"', async () => {
    const requests: string[] = []
    serve({
      'GET /api/v1/settings': () => json(200, { report_view: 'pie', updated_at: future }),
      'GET /api/v1/reports/monthly': () =>
        json(200, { ...report('2026-11'), spending_by_category: [{ category: null, amount_cents: 1200, transaction_count: 1 }] }),
      'GET /api/v1/budgets': () => json(200, budget('2026-11')),
      'GET /api/v1/accounts': () => json(200, { accounts: [] }),
      'GET /api/v1/reports/monthly/transactions': (req) => {
        requests.push(new URL(req.url).search)
        return json(200, { month: '2026-11', flow: 'spending', total_cents: 0, transactions: [] })
      },
    })
    renderAt('/reports?month=2026-11')
    await userEvent.click(await screen.findByText('Uncategorized'))
    expect(await screen.findByText('No transactions')).toBeInTheDocument()
    expect(requests).toEqual(['?month=2026-11&flow=spending&category_id=none'])
  })

  it('says so when a month has no spending', async () => {
    serve({
      'GET /api/v1/settings': () => json(200, { report_view: 'pie', updated_at: future }),
      'GET /api/v1/reports/monthly': () => json(200, { ...report('2026-01'), spending_by_category: [] }),
      'GET /api/v1/budgets': () => json(200, budget('2026-01')),
    })
    renderAt('/reports?month=2026-01')
    expect(await screen.findByText('No spending in January 2026')).toBeInTheDocument()
  })
})

describe('categories page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('recolors a category from the presets', async () => {
    const patches: { path: string; body: unknown }[] = []
    let foodColor = food.color
    serve({
      'GET /api/v1/categories': () =>
        json(200, { categories: [{ ...food, color: foodColor }, income, cat(30, 'Coffee', '#f43f5e', 'expense', true)] }),
      'PATCH /api/v1/categories/8': (req) => {
        void req.json().then((b: { color: string }) => {
          patches.push({ path: new URL(req.url).pathname, body: b })
        })
        foodColor = '#3b82f6'
        return json(200, { ...food, color: foodColor })
      },
    })
    renderAt('/categories')

    await userEvent.click(await screen.findByRole('button', { name: 'Color for Food & Drink' }))
    await userEvent.click(screen.getByRole('option', { name: '#3b82f6' }))

    await waitFor(() => expect(patches).toEqual([{ path: '/api/v1/categories/8', body: { color: '#3b82f6' } }]))
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Color for Food & Drink' })).toHaveStyle({ background: '#3b82f6' }),
    )
    expect(screen.getByText('Custom')).toBeInTheDocument()
    expect(screen.getByText('Count as income.')).toBeInTheDocument() // grouped by kind
  })
})

describe('profile settings', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('saves the default report view', async () => {
    const patches: unknown[] = []
    api('pie', patches)
    renderAt('/profile')

    const squares = await screen.findByRole('radio', { name: 'Squares' })
    expect(screen.getByRole('radio', { name: 'Pie' })).toHaveAttribute('aria-checked', 'true')
    await userEvent.click(squares)
    await waitFor(() => expect(patches).toEqual([{ report_view: 'treemap' }]))
    await waitFor(() => expect(screen.getByRole('radio', { name: 'Squares' })).toHaveAttribute('aria-checked', 'true'))
  })

  it('saves the budget alert percent, whole numbers 1 to 99 only', async () => {
    const user = userEvent.setup()
    const patches: unknown[] = []
    serve({
      'GET /api/v1/settings': () => json(200, { report_view: 'pie', budget_alert_percent: 80, display_name: '', updated_at: future }),
      'PATCH /api/v1/settings': (req) => {
        void req.json().then((body) => patches.push(body))
        return json(200, { report_view: 'pie', budget_alert_percent: 65, display_name: '', updated_at: future })
      },
    })
    renderAt('/profile')

    const input = await screen.findByLabelText('Flag a budget at')
    expect(input).toHaveValue('80')
    const save = within(input.closest('form')!).getByRole('button', { name: 'Save' })
    expect(save).toBeDisabled()
    await user.clear(input)
    await user.type(input, '100')
    expect(screen.getByText('Enter a whole number from 1 to 99.')).toBeInTheDocument()
    expect(save).toBeDisabled()
    await user.clear(input)
    await user.type(input, '65')
    await user.click(save)
    await waitFor(() => expect(patches).toEqual([{ budget_alert_percent: 65 }]))
    await waitFor(() => expect(screen.getByLabelText('Flag a budget at')).toHaveValue('65'))
  })
})
