import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'
import { pickOption } from '@/test/select'

const future = new Date(Date.now() + 3600_000).toISOString()
const cat = (id: number, name: string, group: string) => ({
  id, name, color: '#3b82f6', kind: 'expense', plaid_primary: null, custom: false, budget_group: group,
})
const rent = cat(1, 'Rent & Utilities', 'needs')
const dining = cat(2, 'Food & Drink', 'wants')
const travel = cat(3, 'Travel', 'wants')
const gifts = cat(4, 'Gifts', 'wants')

function row(c: ReturnType<typeof cat>, o: Record<string, unknown> = {}) {
  return {
    category: c, current_budget_cents: null, last_month_cents: 0, average_3_cents: 0, average_6_cents: 0,
    transaction_count: 0, suggested_cents: null, ...o,
  }
}

/** Answers like the server: none = current budgets, 50/30/20 = targets split from the income. */
function builder(template: string, income: number, saved: string | null = null) {
  const percent = template === '50_30_20'
  return {
    month: '2026-11', history_months: 6, template, saved_template: saved, income_cents: income,
    targets: percent ? { needs_cents: Math.round(income / 2), wants_cents: Math.round((income * 3) / 10), savings_cents: Math.round(income / 5) } : null,
    income: {
      planned_cents: null, last_month_cents: 500000, average_3_cents: 450000, average_6_cents: 420000,
      recurring_monthly_cents: 433333,
      recurring_deposits: [
        { name: 'Acme Payroll', cadence: 'biweekly', occurrences: 12, typical_cents: 200000, monthly_cents: 433333, last_date: '2026-11-14' },
      ],
    },
    categories: [
      row(dining, { current_budget_cents: 30000, average_6_cents: 32000, transaction_count: 20, suggested_cents: percent ? Math.round((income * 3) / 10) : 30000 }),
      row(gifts),
      row(rent, { current_budget_cents: 150000, average_6_cents: 150000, transaction_count: 6, suggested_cents: percent ? Math.round(income / 2) : 150000 }),
      row(travel, { average_6_cents: 9000, transaction_count: 2 }),
    ],
  }
}

interface Sent {
  method: string
  path: string
  body: unknown
}

function api(sent: Sent[] = [], queries: string[] = [], saved: string | null = null) {
  const record = (reply: unknown) => (req: Request) => {
    void req.json().then((body) => sent.push({ method: req.method, path: new URL(req.url).pathname, body }))
    return json(200, reply)
  }
  serve({
    'GET /api/v1/budgets/builder': (req) => {
      const q = new URL(req.url).searchParams
      queries.push(q.toString())
      return json(200, builder(q.get('template') ?? saved ?? 'none', Number(q.get('income_cents') ?? 433333), saved))
    },
    'PUT /api/v1/budgets/builder': record({
      budgeted_cents: 0, groups: { needs_cents: 0, wants_cents: 0, savings_cents: 0 }, planned_income_cents: 0, left_cents: 0,
    }),
    'PATCH /api/v1/categories/3': record({ ...travel, budget_group: 'savings' }),
  })
}

const summary = () => screen.findByRole('region', { name: 'Plan summary' })
const budgetInput = (name: string) => screen.getByLabelText(`Budget for ${name}`)

describe('budget builder', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('opens with recurring income and current budgets, grouped', async () => {
    api()
    renderAt('/budgets/builder')

    const bar = await summary()
    expect(within(bar).getByText('Income').nextSibling).toHaveTextContent('$4,333.33')
    expect(within(bar).getByText('Needs').nextSibling).toHaveTextContent('$1,500.00')
    expect(within(bar).getByText('Wants').nextSibling).toHaveTextContent('$300.00')
    expect(within(bar).getByText('Left').nextSibling).toHaveTextContent('$2,533.33')
    expect(screen.getByRole('radio', { name: /Recurring deposits/ })).toBeChecked()
    expect(screen.getByRole('checkbox', { name: /Acme Payroll/ })).toBeChecked()

    const wants = screen.getByRole('region', { name: 'Wants' })
    // Gifts has never been used: tucked away until asked for.
    expect(within(wants).queryByLabelText('Budget for Gifts')).not.toBeInTheDocument()
    expect(within(wants).getByRole('listitem', { name: 'Travel' })).toHaveTextContent(
      'No budget: its spending counts under Other.',
    )
    await userEvent.click(within(wants).getByRole('button', { name: /1 more with no spending/ }))
    expect(within(wants).getByLabelText('Budget for Gifts')).toHaveValue('')
    expect(budgetInput('Rent & Utilities')).toHaveValue('1500.00')
  })

  it('refills from a template and warns when over income', async () => {
    const user = userEvent.setup()
    const queries: string[] = []
    api([], queries)
    renderAt('/budgets/builder')
    await summary()

    await user.click(screen.getByRole('radio', { name: /^6-month average/ }))
    await user.click(screen.getByRole('radio', { name: /50\/30\/20/ }))
    await waitFor(() => expect(budgetInput('Rent & Utilities')).toHaveValue('2100.00'))
    expect(queries).toContain('template=50_30_20&income_cents=420000')
    expect(budgetInput('Food & Drink')).toHaveValue('1260.00')
    expect(screen.getByText(/Targets: needs \$2,100\.00/)).toBeInTheDocument()
    // No savings categories: the target is measured against what's left over.
    const savings = screen.getByRole('region', { name: 'Savings' })
    expect(within(savings).getByText(/Target \$840\.00/)).toHaveTextContent('left over $840.00 covers it')

    await user.clear(budgetInput('Travel'))
    await user.type(budgetInput('Travel'), '1500')
    const bar = await summary()
    expect(within(bar).getByRole('alert')).toHaveTextContent('Your budgets are $660.00 more than your income.')
    expect(within(bar).getByText('Over').nextSibling).toHaveTextContent('$660.00')
    expect(within(savings).getByText(/Target \$840\.00/)).toHaveTextContent('left over $0.00, $840.00 short')
    expect(within(bar).getByRole('button', { name: 'Save budget' })).toBeEnabled()

    await user.type(budgetInput('Travel'), 'x')
    expect(within(bar).getByText(/Fix the highlighted amounts/)).toBeInTheDocument()
    expect(within(bar).getByRole('button', { name: 'Save budget' })).toBeDisabled()
  })

  it('opens a plan saved with a template on its current budgets', async () => {
    const user = userEvent.setup()
    api([], [], '50_30_20')
    renderAt('/budgets/builder')
    await summary()

    expect(screen.getByRole('radio', { name: /50\/30\/20/ })).toBeChecked()
    expect(screen.getByText(/Showing your current budgets/)).toBeInTheDocument()
    expect(budgetInput('Rent & Utilities')).toHaveValue('1500.00')
    expect(budgetInput('Food & Drink')).toHaveValue('300.00')

    // A new income doesn't throw away the budgets being edited...
    await user.click(screen.getByRole('radio', { name: /^6-month average/ }))
    await waitFor(() => expect(screen.getByText(/Targets: needs \$2,100\.00/)).toBeInTheDocument())
    expect(budgetInput('Rent & Utilities')).toHaveValue('1500.00')

    // ...until asked for the template's amounts.
    await user.click(screen.getByRole('button', { name: 'Use 50/30/20 amounts' }))
    expect(budgetInput('Rent & Utilities')).toHaveValue('2100.00')
    expect(screen.getByText(/Changing the template or income refills/)).toBeInTheDocument()
  })

  it('moves a category between groups', async () => {
    const sent: Sent[] = []
    api(sent)
    renderAt('/budgets/builder')
    await summary()

    await pickOption(screen.getByRole('combobox', { name: 'Group for Travel' }), 'Savings')
    await waitFor(() =>
      expect(sent).toContainEqual({ method: 'PATCH', path: '/api/v1/categories/3', body: { budget_group: 'savings' } }),
    )
  })

  it('saves the changed budgets with income and template, then returns to Budgets', async () => {
    const user = userEvent.setup()
    const sent: Sent[] = []
    api(sent)
    const router = renderAt('/budgets/builder')
    await summary()

    await user.clear(budgetInput('Food & Drink'))
    await user.type(budgetInput('Travel'), '90')
    expect(within(screen.getByRole('listitem', { name: 'Travel' })).getByText('New')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Save budget' }))

    await waitFor(() => expect(router.state.location.pathname).toBe('/budgets'))
    expect(sent).toContainEqual({
      method: 'PUT',
      path: '/api/v1/budgets/builder',
      body: {
        applies_from: 'this_month',
        template: 'none',
        planned_income_cents: 433333,
        budgets: [
          { category_id: 2, amount_cents: null },
          { category_id: 3, amount_cents: 9000 },
        ],
      },
    })
  })
})
