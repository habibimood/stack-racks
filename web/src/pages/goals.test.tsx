import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'

const future = new Date(Date.now() + 3600_000).toISOString()

function goal(id: number, name: string, o: Record<string, unknown> = {}) {
  return {
    id, name, target_cents: 200000, target_month: null, priority: id, completed_at: null, saved_cents: 0,
    remaining_cents: 200000, monthly_needed_cents: null, projected_month: null, on_track: null, ...o,
  }
}

const flow = (month: string, o: Record<string, number> = {}) => ({
  month, deposits_cents: 0, withdrawals_cents: 0, interest_cents: 0, contributed_cents: 0, ...o,
})

function summary(o: Record<string, unknown> = {}) {
  const months = Array.from({ length: 12 }, (_, i) => `2026-${String(i + 1).padStart(2, '0')}`).slice(0, 11)
  return {
    month: '2026-11',
    balance_cents: 845000,
    accounts: [{ id: 2, name: 'Practice Savings', balance_cents: 845000, balance_updated_at: null }],
    goals: [
      goal(2, 'Trip', {
        saved_cents: 150000, remaining_cents: 50000, target_month: '2027-04', monthly_needed_cents: 10000,
        projected_month: '2027-01', on_track: true,
      }),
      goal(3, 'New car', { target_cents: 1000000, remaining_cents: 1000000 }),
    ],
    completed: [goal(1, 'Emergency fund', { completed_at: '2026-10-02T12:00:00Z', saved_cents: 150000, remaining_cents: 50000 })],
    this_month: flow('2026-11', { deposits_cents: 60000, withdrawals_cents: 30000, contributed_cents: 30000 }),
    history: [...months.map((m) => flow(m)), flow('2026-11', { deposits_cents: 60000, withdrawals_cents: 30000, contributed_cents: 30000 })],
    average_contribution_cents: 0,
    needed_this_month_cents: 10000,
    ...o,
  }
}

interface Sent {
  method: string
  path: string
  body: unknown
}

function api(sent: Sent[] = [], data = summary()) {
  const record = (status: number) => (req: Request) => {
    void req.text().then((t) => sent.push({ method: req.method, path: new URL(req.url).pathname, body: t ? JSON.parse(t) : null }))
    return status === 204 ? new Response(null, { status }) : json(status, data)
  }
  serve({
    'GET /api/v1/goals': () => json(200, data),
    'POST /api/v1/goals': record(201),
    'PUT /api/v1/goals/order': record(200),
    'DELETE /api/v1/goals/1': record(204),
  })
}

describe('goals page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('shows the balance, a withdrawal, and each goal with its pace', async () => {
    api()
    // Old links to /goals land on the page under Budgets.
    const router = renderAt('/goals')

    expect(await screen.findByText('$8,450.00')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/budgets/goals')
    expect(screen.getByRole('alert')).toHaveTextContent('You took $300.00 out of savings this month.')
    expect(screen.getByText('Put in this month').nextSibling).toHaveTextContent('$600.00')
    // $300 net in this month covers the $100 the goals need.
    expect(screen.getByText('Goals need this month').nextSibling).toHaveClass('text-positive')

    const trip = screen.getByRole('listitem', { name: 'Trip' })
    expect(trip).toHaveTextContent('$1,500.00 of $2,000.00 · $500.00 to go')
    expect(trip).toHaveTextContent('On track for January 2027. Needs $100.00 a month to reach it by April 2027.')
    expect(within(trip).getByRole('progressbar')).toHaveAttribute('aria-valuenow', '75')
    expect(within(trip).getByRole('button', { name: 'Move Trip up' })).toBeDisabled()
    expect(screen.getByRole('listitem', { name: 'New car' })).toHaveTextContent('No recent contributions to project from.')

    const done = screen.getByRole('listitem', { name: 'Emergency fund' })
    expect(done).toHaveTextContent('Short $500.00')
    expect(done).toHaveTextContent('completed Oct 2, 2026')
  })

  it('says when no savings account is linked', async () => {
    api([], summary({ accounts: [], balance_cents: 0, goals: [], completed: [] }))
    renderAt('/budgets/goals')
    expect(await screen.findByText(/No savings account is linked/)).toBeInTheDocument()
    expect(screen.getByText('No open goals')).toBeInTheDocument()
  })

  it('adds a goal, checking the form first', async () => {
    const user = userEvent.setup()
    const sent: Sent[] = []
    api(sent)
    renderAt('/budgets/goals')

    await user.click(await screen.findByRole('button', { name: 'New goal' }))
    const dialog = screen.getByRole('dialog')
    await user.type(within(dialog).getByLabelText('Target'), '2500')
    await user.click(within(dialog).getByRole('button', { name: 'Add goal' }))
    expect(within(dialog).getByRole('alert')).toHaveTextContent('Give the goal a name.')

    await user.type(within(dialog).getByLabelText('Name'), 'Laptop')
    await user.click(within(dialog).getByRole('button', { name: 'Add goal' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(sent).toContainEqual({
      method: 'POST',
      path: '/api/v1/goals',
      body: { name: 'Laptop', target_cents: 250000, target_month: null },
    })
  })

  it('reorders and deletes', async () => {
    const user = userEvent.setup()
    const sent: Sent[] = []
    api(sent)
    renderAt('/budgets/goals')

    await user.click(await screen.findByRole('button', { name: 'Move New car up' }))
    await waitFor(() => expect(sent).toContainEqual({ method: 'PUT', path: '/api/v1/goals/order', body: { goal_ids: [3, 2] } }))

    await user.click(within(screen.getByRole('listitem', { name: 'Emergency fund' })).getByRole('button', { name: 'Delete Emergency fund' }))
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveTextContent('Its $1,500.00 stops being set aside')
    await user.click(within(dialog).getByRole('button', { name: 'Delete goal' }))
    await waitFor(() => expect(sent).toContainEqual({ method: 'DELETE', path: '/api/v1/goals/1', body: null }))
  })
})
