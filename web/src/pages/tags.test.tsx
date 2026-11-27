import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'
import { pickOption } from '@/test/select'

const future = new Date(Date.now() + 3600_000).toISOString()
const cat = (id: number, name: string, kind = 'expense') => ({
  id, name, kind, color: '#f59e0b', plaid_primary: null, custom: false, budget_group: 'wants', icon: 'category',
})
const food = cat(8, 'Food & Drink')
const travel = cat(15, 'Travel')
const vegas = { id: 2, name: 'Vegas', transaction_count: 1, cash_entry_count: 1, created_at: future, updated_at: future }
const work = { id: 5, name: 'Work', transaction_count: 0, cash_entry_count: 0, created_at: future, updated_at: future }

function txn(id: number, date: string, amount: number, name: string, over: object = {}) {
  return {
    id, account_id: 3, date, authorized_date: null, amount_cents: amount, name, description: name.toUpperCase(),
    merchant_name: name, merchant_logo_url: null, display_name: null, category: food,
    category_source: 'bank', category_overridden: false, rule_id: null, bank_category: null,
    plaid_category_detailed: null, notes: null, hidden: false, tag: null, pending: false, flow: 'spending',
    transfer_match_id: null, removed: false, removed_at: null, source: 'plaid',
    created_at: future, updated_at: future, ...over,
  }
}

const list = [
  txn(3, '2026-11-12', -4200, 'Bellagio', { tag: { id: 2, name: 'Vegas' } }),
  txn(2, '2026-11-10', -1500, 'Uber', { category: travel }),
  txn(1, '2026-11-03', -880, 'Sweetgreen'),
]

const accounts = [
  { id: 3, name: 'Checking', mask: '0352', institution: null, color: '#0ea5e9' },
  { id: 4, name: 'Blue Cash', mask: '1005', institution: 'American Express', color: '#a855f7' },
]

type Call = { method: string; path: string; query: string; body: unknown }

function api(calls: Call[], extra: Parameters<typeof serve>[0] = {}) {
  const record = (status: number, body: unknown) => (req: Request) => {
    const url = new URL(req.url)
    const call: Call = { method: req.method, path: url.pathname, query: url.search, body: null }
    calls.push(call)
    void req
      .clone()
      .text()
      .then((t) => (call.body = t ? JSON.parse(t) : null))
    return json(status, body)
  }
  serve({
    'GET /api/v1/accounts': () => json(200, { accounts }),
    'GET /api/v1/categories': () => json(200, { categories: [food, travel] }),
    'GET /api/v1/rules': () => json(200, { rules: [] }),
    'GET /api/v1/tags': () => json(200, { tags: [vegas, work] }),
    'GET /api/v1/transactions': () => json(200, { transactions: list, next_cursor: null }),
    'POST /api/v1/transactions/bulk': record(200, { updated: 2 }),
    'PATCH /api/v1/transactions/1': record(200, list[2]),
    ...extra,
  })
}

const rowNames = () =>
  within(screen.getByRole('list', { name: 'Transactions' }))
    .getAllByRole('listitem')
    .map((li) => li.querySelector('p')?.textContent)

describe('tags on the transactions page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('shows tags and filters by them', async () => {
    api([])
    const router = renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })
    const bellagio = within(screen.getByRole('list', { name: 'Transactions' })).getAllByRole('listitem')[0]
    expect(within(bellagio).getByText('Vegas')).toBeInTheDocument()

    await pickOption(screen.getByRole('combobox', { name: 'Tag' }), 'Vegas')
    expect(rowNames()).toEqual(['Bellagio'])
    expect(router.state.location.search).toBe('?month=2026-11&tag=2')
    await pickOption(screen.getByRole('combobox', { name: 'Tag' }), 'No tag')
    expect(rowNames()).toEqual(['Uber', 'Sweetgreen'])
    await pickOption(screen.getByRole('combobox', { name: 'Tag' }), 'Work')
    expect(screen.getByText('Nothing tagged Work this month.')).toBeInTheDocument()
  })

  it('tags a transaction from its edit form', async () => {
    const calls: Call[] = []
    api(calls)
    renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })
    await userEvent.click(screen.getByRole('button', { name: 'Edit Sweetgreen' }))
    const form = await screen.findByRole('form', { name: 'Edit Sweetgreen' })
    await userEvent.type(within(form).getByLabelText('Tag'), '  New   York ')
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(calls.at(-1)?.body).toEqual({ tag_name: 'New York' }))
  })

  it('tags selected transactions after a confirmation', async () => {
    const calls: Call[] = []
    api(calls)
    renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })
    expect(screen.queryByRole('region', { name: 'Bulk edit' })).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('checkbox', { name: 'Select Bellagio' }))
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select Uber' }))
    const bar = screen.getByRole('region', { name: 'Bulk edit' })
    expect(within(bar).getByText('2 selected')).toBeInTheDocument()

    await userEvent.click(within(bar).getByRole('button', { name: 'Tag' }))
    const form = await screen.findByRole('form', { name: 'Change tag' })
    await userEvent.type(within(form).getByLabelText('Tag'), 'Reno')
    expect(within(form).getByText('Tag 2 transactions “Reno”? 1 transaction will lose another tag.')).toBeInTheDocument()
    await userEvent.click(within(form).getByRole('button', { name: 'Change 2 transactions' }))

    await waitFor(() =>
      expect(calls).toContainEqual(
        expect.objectContaining({ path: '/api/v1/transactions/bulk', body: { transaction_ids: [3, 2], tag_name: 'Reno' } }),
      ),
    )
    // Done: the dialog closes and the selection clears.
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Bulk edit' })).not.toBeInTheDocument())
  })

  it('moves every selected transaction to one category, and hides', async () => {
    const calls: Call[] = []
    api(calls)
    renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })

    await userEvent.click(screen.getByRole('checkbox', { name: 'Select all shown' }))
    const bar = screen.getByRole('region', { name: 'Bulk edit' })
    expect(within(bar).getByText('3 selected')).toBeInTheDocument()

    await userEvent.click(within(bar).getByRole('button', { name: 'Category' }))
    let form = await screen.findByRole('form', { name: 'Change category' })
    expect(within(form).getByRole('button', { name: 'Change 3 transactions' })).toBeDisabled()
    await pickOption(within(form).getByRole('combobox', { name: 'Category' }), 'Travel')
    expect(
      within(form).getByText('Put 3 transactions in Travel? 2 transactions will change; the rest are already there.'),
    ).toBeInTheDocument()
    await userEvent.click(within(form).getByRole('button', { name: 'Change 3 transactions' }))
    await waitFor(() => expect(calls.at(-1)?.body).toEqual({ transaction_ids: [3, 2, 1], category_id: 15 }))

    await waitFor(() => expect(screen.queryByRole('region', { name: 'Bulk edit' })).not.toBeInTheDocument())
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select Sweetgreen' }))
    await userEvent.click(screen.getByRole('button', { name: 'Hide' }))
    form = await screen.findByRole('form', { name: 'Hide transactions' })
    await userEvent.click(within(form).getByRole('button', { name: 'Hide 1 transaction' }))
    await waitFor(() => expect(calls.at(-1)?.body).toEqual({ transaction_ids: [1], hidden: true }))
  })

  it('keeps the dialog open with the server’s message when a bulk edit fails', async () => {
    api([], {
      'POST /api/v1/transactions/bulk': () =>
        json(400, { error: { code: 'invalid_request', message: 'transaction_ids: transaction 3 does not exist' } }),
    })
    renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select Bellagio' }))
    await userEvent.click(screen.getByRole('button', { name: 'Hide' }))
    const form = await screen.findByRole('form', { name: 'Hide transactions' })
    await userEvent.click(within(form).getByRole('button', { name: 'Hide 1 transaction' }))
    expect(await within(form).findByRole('alert')).toHaveTextContent('transaction 3 does not exist')
    expect(screen.getByRole('region', { name: 'Bulk edit' })).toBeInTheDocument()
  })
})

const report = (includeCash: boolean) => ({
  tag: vegas,
  include_cash: includeCash,
  spending_cents: 4200,
  cash_cents: includeCash ? 1800 : 0,
  total_cents: includeCash ? 6000 : 4200,
  categories: [{ category: null, amount_cents: 4200, transaction_count: 1 }],
  transactions: [list[0]],
  cash_entries: includeCash
    ? [{ id: 9, tag_id: 2, date: '2026-11-13', amount_cents: 1800, description: 'Taxi', notes: null, created_at: future, updated_at: future }]
    : [],
})

describe('tag report', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  function reportApi(calls: Call[]) {
    api(calls, {
      'GET /api/v1/reports/tags/2': (req) => {
        const url = new URL(req.url)
        calls.push({ method: 'GET', path: url.pathname, query: url.search, body: null })
        return json(200, report(url.searchParams.get('include_cash') === 'true'))
      },
      'POST /api/v1/tags/2/cash-entries': (req) => {
        void req.json().then((b) => calls.push({ method: 'POST', path: '/api/v1/tags/2/cash-entries', query: '', body: b }))
        return json(201, report(true).cash_entries[0])
      },
      'DELETE /api/v1/cash-entries/9': () => {
        calls.push({ method: 'DELETE', path: '/api/v1/cash-entries/9', query: '', body: null })
        return new Response(null, { status: 204 })
      },
    })
  }

  it('shows the total, each category’s share, the transactions, and cash', async () => {
    const calls: Call[] = []
    reportApi(calls)
    renderAt('/reports?report=tags&tag=2')

    const shares = await screen.findByRole('list', { name: 'Categories' })
    expect(within(shares).getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      expect.stringMatching(/Uncategorized1 transaction\$42\.0070%$/),
      expect.stringMatching(/Cash1 cash entry\$18\.0030%$/),
    ])
    expect(screen.getByText('Total').nextSibling).toHaveTextContent('$60.00')
    expect(screen.getByText('From accounts').nextSibling).toHaveTextContent('$42.00')
    expect(within(screen.getByRole('list', { name: 'Tagged transactions' })).getByText('Bellagio')).toBeInTheDocument()
    expect(within(screen.getByRole('list', { name: 'Cash entries' })).getByText('Taxi')).toBeInTheDocument()
    expect(calls.at(-1)?.query).toBe('?include_cash=true')

    // Leave an account out, then cash.
    await userEvent.click(screen.getByRole('checkbox', { name: /Blue Cash/ }))
    await waitFor(() => expect(calls.at(-1)?.query).toBe('?include_cash=true&account_id=3'))
    expect(screen.getByRole('checkbox', { name: /Checking/ })).toBeDisabled() // the last account stays in
    await userEvent.click(screen.getByRole('checkbox', { name: 'Cash' }))
    await waitFor(() => expect(calls.at(-1)?.query).toBe('?include_cash=false&account_id=3'))
    await waitFor(() => expect(screen.queryByRole('list', { name: 'Cash entries' })).not.toBeInTheDocument())
  })

  it('adds and deletes cash', async () => {
    const calls: Call[] = []
    reportApi(calls)
    renderAt('/reports?report=tags&tag=2')
    await screen.findByRole('list', { name: 'Cash entries' })

    await userEvent.click(screen.getByRole('button', { name: 'Add cash' }))
    const form = await screen.findByRole('form', { name: 'Add cash' })
    await userEvent.type(within(form).getByLabelText('Amount spent'), '12.5x')
    expect(within(form).getByText('Enter an amount like 12.50.')).toBeInTheDocument()
    expect(within(form).getByRole('button', { name: 'Add' })).toBeDisabled()
    await userEvent.type(within(form).getByLabelText('Amount spent'), '{Backspace}')
    await userEvent.clear(within(form).getByLabelText('Date'))
    await userEvent.type(within(form).getByLabelText('Date'), '2026-11-14')
    await userEvent.type(within(form).getByLabelText('What for'), ' Tips ')
    await userEvent.click(within(form).getByRole('button', { name: 'Add' }))
    await waitFor(() =>
      expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
        date: '2026-11-14', amount_cents: 1250, description: 'Tips', notes: null,
      }),
    )

    await userEvent.click(screen.getByRole('button', { name: 'Delete Taxi' }))
    const dialog = await screen.findByRole('dialog', { name: 'Delete “Taxi”?' })
    await userEvent.click(within(dialog).getByRole('button', { name: 'Delete cash entry' }))
    await waitFor(() => expect(calls.some((c) => c.method === 'DELETE')).toBe(true))
  })

  it('switches between the monthly and tag reports', async () => {
    reportApi([])
    serve({
      'GET /api/v1/tags': () => json(200, { tags: [] }),
      'GET /api/v1/accounts': () => json(200, { accounts }),
    })
    const router = renderAt('/reports?report=tags')
    expect(await screen.findByText('No tags yet')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('radio', { name: 'Monthly' }))
    expect(router.state.location.search).toBe('')
  })
})

describe('tags on the categories page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('renames and deletes tags', async () => {
    const calls: Call[] = []
    api(calls, {
      'PATCH /api/v1/tags/2': (req) => {
        void req.json().then((b) => calls.push({ method: 'PATCH', path: '/api/v1/tags/2', query: '', body: b }))
        return json(200, { ...vegas, name: 'Las Vegas' })
      },
      'DELETE /api/v1/tags/2': () => {
        calls.push({ method: 'DELETE', path: '/api/v1/tags/2', query: '', body: null })
        return new Response(null, { status: 204 })
      },
    })
    renderAt('/categories')
    const tags = await screen.findByRole('list', { name: 'Tags' })
    expect(within(tags).getByText('1 transaction · 1 cash entry')).toBeInTheDocument()
    expect(within(tags).getByRole('link', { name: 'Vegas' })).toHaveAttribute('href', '/reports?report=tags&tag=2')

    await userEvent.click(within(tags).getByRole('button', { name: 'Rename Vegas' }))
    const form = await screen.findByRole('form', { name: 'Rename Vegas' })
    await userEvent.clear(within(form).getByLabelText('Name'))
    await userEvent.type(within(form).getByLabelText('Name'), 'Las  Vegas')
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(calls.at(-1)).toMatchObject({ method: 'PATCH', body: { name: 'Las Vegas' } }))

    await userEvent.click(within(tags).getByRole('button', { name: 'Delete Vegas' }))
    const dialog = await screen.findByRole('dialog', { name: 'Delete the tag “Vegas”?' })
    expect(dialog).toHaveTextContent(
      "It comes off 1 transaction; the transactions stay. Its 1 cash entry will be deleted. This can't be undone.",
    )
    await userEvent.click(within(dialog).getByRole('button', { name: 'Delete tag' }))
    await waitFor(() => expect(calls.at(-1)).toMatchObject({ method: 'DELETE', path: '/api/v1/tags/2' }))
  })
})
