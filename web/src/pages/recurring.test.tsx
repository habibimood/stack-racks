import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { currentMonth, shiftMonth } from '@/lib/month'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'

const future = new Date(Date.now() + 3600_000).toISOString()
const month = currentMonth()
const next = shiftMonth(month, 1)
const day = (d: number) => `${month}-${String(d).padStart(2, '0')}`

const entertainment = {
  id: 7, name: 'Entertainment', kind: 'expense', plaid_primary: 'ENTERTAINMENT', custom: false, color: '#a855f7',
  budget_group: 'wants',
}

function bill(id: string, name: string, o: Record<string, unknown> = {}) {
  return {
    id, name, category: entertainment, cadence: 'monthly', occurrences: 6, typical_cents: 1599, varies: false,
    monthly_cents: 1599, yearly_cents: 19188, first_date: '2026-01-05', last_date: day(5), last_cents: 1599,
    next_date: `${next}-05`, ...o,
  }
}

function entry(date: string, kind: string, series: string, name: string, cents: number, status: string) {
  return { date, kind, series_id: series, name, amount_cents: cents, status }
}

function summary(o: Record<string, unknown> = {}) {
  return {
    month,
    today: day(10),
    bills: [
      bill('rent', 'Rent', {
        category: null, typical_cents: 150000, monthly_cents: 150000, yearly_cents: 1800000, next_date: day(25),
      }),
      bill('power', 'City Power', { varies: true, typical_cents: 9000, monthly_cents: 9000, yearly_cents: 108000, next_date: day(8) }),
      bill('netflix', 'Netflix'),
    ],
    calendar: [
      entry(day(5), 'bill', 'netflix', 'Netflix', 1599, 'paid'),
      entry(day(6), 'paycheck', 'acme', 'Acme Payroll', 200000, 'paid'),
      entry(day(8), 'bill', 'power', 'City Power', 9000, 'late'),
      entry(day(25), 'bill', 'rent', 'Rent', 150000, 'due'),
    ],
    dismissed: [{ id: 'coffee', name: 'Corner Coffee', dismissed_at: '2026-11-20T00:00:00Z' }],
    monthly_cents: 160599,
    yearly_cents: 1927188,
    paid_cents: 1599,
    due_cents: 159000,
    ...o,
  }
}

interface Sent {
  method: string
  path: string
}

function api(sent: Sent[] = [], data = summary(), months: string[] = []) {
  const record = (req: Request) => {
    sent.push({ method: req.method, path: new URL(req.url).pathname })
    return new Response(null, { status: 204 })
  }
  serve({
    'GET /api/v1/recurring': (req) => {
      const m = new URL(req.url).searchParams.get('month') ?? ''
      months.push(m)
      return json(200, m === month ? data : { ...data, month: m, calendar: [], paid_cents: 0, due_cents: 160599 })
    },
    'PUT /api/v1/recurring/bills/netflix/dismissal': record,
    'DELETE /api/v1/recurring/bills/coffee/dismissal': record,
  })
}

describe('recurring page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('shows the totals, the calendar with paydays, and each bill', async () => {
    api()
    renderAt('/budgets/recurring')

    expect(await screen.findByText('$1,605.99')).toBeInTheDocument()
    expect(screen.getByText('$19,271.88')).toBeInTheDocument()
    expect(screen.getByText('$15.99 paid · $1,590.00 still due this month')).toBeInTheDocument()

    const cal = screen.getByRole('group', { name: /calendar$/ })
    expect(within(cal).getByLabelText('Netflix, $15.99, paid')).toBeInTheDocument()
    expect(within(cal).getByLabelText('Acme Payroll, $2,000.00, payday, received')).toBeInTheDocument()
    expect(within(cal).getByLabelText('City Power, $90.00, late')).toBeInTheDocument()
    expect(within(cal).getByLabelText('Rent, $1,500.00, due')).toBeInTheDocument()
    expect(within(cal).getByLabelText(/, today$/)).toHaveTextContent('10')

    const power = screen.getByRole('listitem', { name: 'City Power' })
    expect(power).toHaveTextContent('Varies')
    expect(power).toHaveTextContent('Monthly · usually $90.00 · Entertainment')
    expect(power).toHaveTextContent(/not paid yet/)
    expect(screen.getByRole('listitem', { name: 'Rent' })).toHaveTextContent('$1,500.00/mo')
  })

  it('adds up the bills you tick', async () => {
    const user = userEvent.setup()
    api()
    renderAt('/budgets/recurring')

    await user.click(await screen.findByRole('checkbox', { name: 'Without Netflix' }))
    await user.click(screen.getByRole('checkbox', { name: 'Without City Power' }))
    expect(screen.getByRole('status')).toHaveTextContent(
      "Without these 2 bills, you'd keep $1,271.88 a year ($105.99 a month).",
    )
    await user.click(screen.getByRole('button', { name: 'Clear' }))
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: 'Without Netflix' })).not.toBeChecked()
  })

  it('marks a bill "not a bill" and restores another', async () => {
    const user = userEvent.setup()
    const sent: Sent[] = []
    api(sent)
    renderAt('/budgets/recurring')

    await user.click(await screen.findByRole('button', { name: 'Netflix is not a bill' }))
    await waitFor(() => expect(sent).toContainEqual({ method: 'PUT', path: '/api/v1/recurring/bills/netflix/dismissal' }))

    const notBills = screen.getByRole('list', { name: 'Not bills' })
    await user.click(within(notBills).getByRole('button', { name: 'Restore Corner Coffee' }))
    await waitFor(() => expect(sent).toContainEqual({ method: 'DELETE', path: '/api/v1/recurring/bills/coffee/dismissal' }))
  })

  it('steps to a later month', async () => {
    const user = userEvent.setup()
    const months: string[] = []
    api([], summary(), months)
    const router = renderAt('/budgets/recurring')

    expect(await screen.findByRole('button', { name: 'Previous month' })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: 'Next month' }))
    expect(await screen.findByText(/^\$1,605\.99 expected in /)).toBeInTheDocument()
    expect(months).toEqual([month, next])
    expect(router.state.location.search).toBe(`?month=${next}`)
  })

  it('says when there are no bills yet', async () => {
    api([], summary({ bills: [], calendar: [], dismissed: [], monthly_cents: 0, yearly_cents: 0, paid_cents: 0, due_cents: 0 }))
    renderAt('/budgets/recurring')
    expect(await screen.findByText('No recurring payments yet')).toBeInTheDocument()
    expect(screen.queryByRole('list', { name: 'Not bills' })).not.toBeInTheDocument()
  })
})
