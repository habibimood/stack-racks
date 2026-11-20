import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'

import { clearSession, setSession } from '@/auth/session'
import { TooltipProvider } from '@/components/ui/tooltip'
import { newQueryClient } from '@/lib/query-client'
import { routes } from '@/routes'
import { json, serve } from '@/test/fetch-mock'

const future = new Date(Date.now() + 3600_000).toISOString()

function renderAt(path: string) {
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(
    <QueryClientProvider client={newQueryClient()}>
      <TooltipProvider>
        <RouterProvider router={router} />
      </TooltipProvider>
    </QueryClientProvider>,
  )
  return router
}

const accounts = {
  accounts: [
    {
      id: 1, name: 'Everyday Checking', type: 'checking', institution: 'Bank of America', mask: '1234',
      opening_balance_cents: 0, opening_balance_date: null, archived: false, archived_at: null,
      created_at: future, updated_at: future, linked: true, plaid_item_id: 1,
      balance: { current_cents: 123456, available_cents: 123456, limit_cents: null, as_of: future },
    },
    {
      id: 2, name: 'Blue Cash Preferred', type: 'credit_card', institution: 'American Express', mask: '1005',
      opening_balance_cents: 0, opening_balance_date: null, archived: false, archived_at: null,
      created_at: future, updated_at: future, linked: true, plaid_item_id: 2,
      balance: { current_cents: -50000, available_cents: 950000, limit_cents: 1000000, as_of: future },
    },
  ],
}

describe('app', () => {
  afterEach(() => clearSession())

  it('sends signed-out visitors to login, then back where they were going', async () => {
    let sentPassword = ''
    serve({
      'POST /api/v1/auth/login': (req) => {
        void req.json().then((b: { password: string }) => (sentPassword = b.password))
        return json(200, { token: 'tok', expires_at: future })
      },
      'GET /api/v1/accounts': () => json(200, accounts),
    })
    const router = renderAt('/accounts')

    expect(await screen.findByRole('button', { name: 'Sign in' })).toBeDisabled()
    expect(router.state.location.pathname).toBe('/login')

    await userEvent.type(screen.getByLabelText('Password'), 'correct horse battery')
    await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))

    // Lands on Accounts with real data, money formatted from cents.
    const table = await screen.findByRole('table')
    expect(router.state.location.pathname).toBe('/accounts')
    expect(sentPassword).toBe('correct horse battery')
    expect(within(table).getByText('Everyday Checking')).toBeInTheDocument()
    expect(within(table).getByText('$1,234.56')).toBeInTheDocument()
    expect(within(table).getByText('-$500.00')).toBeInTheDocument()
    expect(within(table).getByText('Credit card')).toBeInTheDocument()
  })

  it('shows a friendly message for a wrong password', async () => {
    serve({
      'POST /api/v1/auth/login': () => json(401, { error: { code: 'unauthorized', message: 'invalid password' } }),
    })
    renderAt('/login')
    await userEvent.type(await screen.findByLabelText('Password'), 'wrong')
    await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByText('Incorrect password.')).toBeInTheDocument()
  })

  it('returns to login when the server rejects the session', async () => {
    serve({
      'GET /api/v1/accounts': () => json(401, { error: { code: 'unauthorized', message: 'authentication required' } }),
    })
    setSession({ token: 'revoked', expiresAt: future })
    const router = renderAt('/accounts')
    expect(await screen.findByRole('button', { name: 'Sign in' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/login')
  })

  it('shows the empty state when there are no accounts', async () => {
    serve({ 'GET /api/v1/accounts': () => json(200, { accounts: [] }) })
    setSession({ token: 'tok', expiresAt: future })
    renderAt('/accounts')
    expect(await screen.findByText('No accounts yet')).toBeInTheDocument()
  })

  it('shows an error with retry when the server fails', async () => {
    serve({ 'GET /api/v1/accounts': () => json(500, { error: { code: 'internal', message: 'internal server error' } }) })
    setSession({ token: 'tok', expiresAt: future })
    renderAt('/accounts')
    expect(await screen.findByText("Couldn't load this", {}, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
  })

  it('renders the shell with navigation and the page title', async () => {
    setSession({ token: 'tok', expiresAt: future })
    renderAt('/budgets')
    expect(await screen.findByRole('heading', { level: 1, name: 'Budgets' })).toBeInTheDocument()
    for (const name of ['Dashboard', 'Transactions', 'Budgets', 'Reports', 'Accounts', 'Categories & Rules', 'Settings']) {
      expect(screen.getAllByRole('link', { name }).length).toBeGreaterThan(0)
    }
    expect(screen.getByText('Budgets coming soon')).toBeInTheDocument()
  })
})
