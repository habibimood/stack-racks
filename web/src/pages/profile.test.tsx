import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, getSession, setSession } from '@/auth/session'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'

const future = new Date(Date.now() + 3600_000).toISOString()
const hoursAgo = (h: number) => new Date(Date.now() - h * 3600_000).toISOString()

const item = (id: number, name: string, o: Record<string, unknown> = {}) => ({
  id, institution_id: `ins_${id}`, institution_name: name, status: 'ok', last_error_code: null,
  last_synced_at: hoursAgo(3), created_at: hoursAgo(100), account_count: 1, ...o,
})
const bofa = item(1, 'Bank of America')
const session = (o: Record<string, unknown> = {}) => ({
  id: 9, mode: 'add', status: 'pending', url: 'https://hosted.plaid.com/link/abc', expires_at: future,
  error_code: null, item: null, ...o,
})

type Call = { method: string; path: string }

function api(calls: Call[], routes: Record<string, (req: Request) => Response> = {}) {
  const log = (r: (req: Request) => Response) => (req: Request) => {
    calls.push({ method: req.method, path: new URL(req.url).pathname })
    return r(req)
  }
  const all: Record<string, (req: Request) => Response> = {
    'GET /api/v1/settings': () => json(200, { report_view: 'pie', budget_alert_percent: 80, display_name: '', updated_at: future }),
    'GET /api/v1/plaid/items': () => json(200, { items: [bofa] }),
    ...routes,
  }
  serve(Object.fromEntries(Object.entries(all).map(([k, r]) => [k, log(r)])))
}

const banks = () => screen.findByRole('list', { name: 'Linked banks' })

describe('profile page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('lists linked banks and syncs one', async () => {
    const calls: Call[] = []
    api(calls, {
      'GET /api/v1/plaid/items': () =>
        json(200, {
          items: [
            bofa,
            item(2, 'Chase', { status: 'error', last_error_code: 'INSTITUTION_DOWN', account_count: 2 }),
          ],
        }),
      'POST /api/v1/plaid/items/1/sync': () =>
        json(200, { added: 3, modified: 0, removed: 0, skipped: 0, item: { ...bofa, last_synced_at: hoursAgo(0) } }),
    })
    renderAt('/profile')

    const list = await banks()
    const [first, second] = within(list).getAllByRole('listitem')
    expect(within(first).getByText('Connected')).toBeInTheDocument()
    expect(within(first).getByText('1 account · Synced 3 hours ago')).toBeInTheDocument()
    expect(within(second).getByText('Sync error')).toBeInTheDocument()
    expect(within(second).getByText(/2 accounts · .* · INSTITUTION_DOWN/)).toBeInTheDocument()

    await userEvent.click(within(first).getByRole('button', { name: 'Sync Bank of America now' }))
    expect(await within(first).findByText('Up to date · 3 new transactions')).toBeInTheDocument()
    expect(calls).toContainEqual({ method: 'POST', path: '/api/v1/plaid/items/1/sync' })
  })

  it('links a bank through Plaid Hosted Link', async () => {
    const calls: Call[] = []
    let done = false
    api(calls, {
      'POST /api/v1/plaid/link': () => json(201, session()),
      'POST /api/v1/plaid/link/9/complete': () =>
        json(200, done ? session({ status: 'completed', item: item(3, 'Test Credit Union', { account_count: 2 }) }) : session()),
    })
    renderAt('/profile')
    await banks()

    await userEvent.click(screen.getByRole('button', { name: 'Link a bank' }))
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).getByText(/Plaid bills each linked bank/)).toBeInTheDocument()
    expect(calls.some((c) => c.path === '/api/v1/plaid/link')).toBe(false) // nothing starts until Continue

    await userEvent.click(within(dialog).getByRole('button', { name: 'Continue' }))
    const open = await within(dialog).findByRole('link', { name: 'Open Plaid' })
    expect(open).toHaveAttribute('href', 'https://hosted.plaid.com/link/abc')
    expect(open).toHaveAttribute('target', '_blank')
    expect(within(dialog).getByText('Waiting for you to finish in Plaid…')).toBeInTheDocument()

    done = true
    await userEvent.click(within(dialog).getByRole('button', { name: "I'm done" }))
    expect(await within(dialog).findByText('Linked Test Credit Union')).toBeInTheDocument()
    expect(within(dialog).getByText(/2 accounts added/)).toBeInTheDocument()
    await waitFor(() => expect(calls.filter((c) => c.path === '/api/v1/plaid/items')).toHaveLength(2)) // list refreshed
  })

  it('explains a bank that is already linked', async () => {
    api([], {
      'POST /api/v1/plaid/link': () => json(201, session()),
      'POST /api/v1/plaid/link/9/complete': () => json(200, session({ status: 'failed', error_code: 'ALREADY_LINKED' })),
    })
    renderAt('/profile')
    await banks()
    await userEvent.click(screen.getByRole('button', { name: 'Link a bank' }))
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }))
    expect(await screen.findByText('Nothing was linked')).toBeInTheDocument()
    expect(screen.getByText(/That bank is already linked/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Start again' }))
    expect(screen.getByRole('button', { name: 'Continue' })).toBeInTheDocument()
  })

  it('logs in again to a bank that needs it, without a new link', async () => {
    const calls: Call[] = []
    api(calls, {
      'GET /api/v1/plaid/items': () => json(200, { items: [{ ...bofa, status: 'login_required' }] }),
      'POST /api/v1/plaid/items/1/link': () => json(201, session({ mode: 'update', item: bofa })),
      'POST /api/v1/plaid/link/9/complete': () => json(200, session({ mode: 'update', status: 'completed', item: bofa })),
    })
    renderAt('/profile')
    const list = await banks()
    expect(within(list).getByText('Needs login')).toBeInTheDocument()
    expect(within(list).queryByRole('button', { name: /Sync/ })).not.toBeInTheDocument()

    await userEvent.click(within(list).getByRole('button', { name: 'Log in again' }))
    expect(screen.getByText(/nothing new is billed/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }))
    expect(await screen.findByText('Bank of America is connected again')).toBeInTheDocument()
    expect(calls).toContainEqual({ method: 'POST', path: '/api/v1/plaid/items/1/link' })
    expect(calls.some((c) => c.path === '/api/v1/plaid/link')).toBe(false)
  })

  it('unlinks a bank after confirming', async () => {
    const calls: Call[] = []
    let linked = true
    api(calls, {
      'GET /api/v1/plaid/items': () => json(200, { items: linked ? [bofa] : [] }),
      'DELETE /api/v1/plaid/items/1': () => {
        linked = false
        return new Response(null, { status: 204 })
      },
    })
    renderAt('/profile')
    await userEvent.click(within(await banks()).getByRole('button', { name: 'Unlink Bank of America' }))
    expect(screen.getByRole('heading', { name: 'Unlink Bank of America?' })).toBeInTheDocument()
    expect(screen.getByText(/stops billing/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Unlink' }))
    expect(await screen.findByText('No banks linked yet.')).toBeInTheDocument()
    expect(calls).toContainEqual({ method: 'DELETE', path: '/api/v1/plaid/items/1' })
  })

  it('says so when the server has no Plaid keys', async () => {
    api([], {
      'GET /api/v1/plaid/items': () =>
        json(503, { error: { code: 'plaid_not_configured', message: 'Plaid is not configured on this server' } }),
    })
    renderAt('/profile')
    expect(await screen.findByText(/Bank linking isn't set up on this server/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Link a bank' })).not.toBeInTheDocument()
  })

  it('logs out only after confirming', async () => {
    const calls: Call[] = []
    api(calls, { 'POST /api/v1/auth/logout': () => new Response(null, { status: 204 }) })
    renderAt('/profile')
    await banks()
    expect(screen.queryByRole('button', { name: 'Sign out' })).not.toBeInTheDocument() // moved off the header

    await userEvent.click(screen.getByRole('button', { name: 'Log out' }))
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).getByRole('heading', { name: 'Are you sure you want to log out?' })).toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect(getSession()).not.toBeNull()

    await userEvent.click(screen.getByRole('button', { name: 'Log out' }))
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Log out' }))
    await waitFor(() => expect(getSession()).toBeNull())
    expect(calls).toContainEqual({ method: 'POST', path: '/api/v1/auth/logout' })
  })

  it('logs out everywhere after confirming', async () => {
    const calls: Call[] = []
    api(calls, { 'POST /api/v1/auth/logout-all': () => new Response(null, { status: 204 }) })
    renderAt('/profile')
    await banks()
    await userEvent.click(screen.getByRole('button', { name: 'Log out everywhere' }))
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).getByRole('heading', { name: 'Log out on every device?' })).toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('button', { name: 'Log out everywhere' }))
    await waitFor(() => expect(getSession()).toBeNull())
    expect(calls).toContainEqual({ method: 'POST', path: '/api/v1/auth/logout-all' })
    expect(calls).not.toContainEqual({ method: 'POST', path: '/api/v1/auth/logout' })
  })

  it('sends old Settings links to Profile', async () => {
    api([])
    const router = renderAt('/settings')
    expect(await screen.findByRole('heading', { level: 1, name: 'Profile' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/profile')
  })

  it('saves the display name, trimmed', async () => {
    const user = userEvent.setup()
    const patches: unknown[] = []
    let name = ''
    api([], {
      'GET /api/v1/settings': () => json(200, { report_view: 'pie', budget_alert_percent: 80, display_name: name, updated_at: future }),
      'PATCH /api/v1/settings': (req) => {
        void req.json().then((body: { display_name: string }) => patches.push(body))
        name = 'Sam'
        return json(200, { report_view: 'pie', budget_alert_percent: 80, display_name: name, updated_at: future })
      },
    })
    renderAt('/profile')

    const input = await screen.findByLabelText('Name')
    const save = within(input.closest('form')!).getByRole('button', { name: 'Save' })
    expect(save).toBeDisabled()
    await user.type(input, 'x'.repeat(41))
    expect(screen.getByText('Use 40 characters or fewer.')).toBeInTheDocument()
    expect(save).toBeDisabled()
    await user.clear(input)
    await user.type(input, '  Sam ')
    await user.click(save)
    await waitFor(() => expect(patches).toEqual([{ display_name: 'Sam' }]))
    await waitFor(() => expect(screen.getByLabelText('Name')).toHaveValue('Sam'))
  })
})
