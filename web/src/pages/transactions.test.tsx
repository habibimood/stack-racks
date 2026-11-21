import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'

const future = new Date(Date.now() + 3600_000).toISOString()
const cat = (id: number, name: string, color: string, kind = 'expense') => ({
  id, name, color, kind, plaid_primary: null, custom: false,
})
const food = cat(8, 'Food & Drink', '#f59e0b')
const rent = cat(12, 'Rent & Utilities', '#8b5cf6')
const income = cat(1, 'Income', '#22c55e', 'income')
const ccp = cat(19, 'Credit Card Payment', '#71717a', 'transfer')

function txn(id: number, date: string, amount: number, name: string, category: unknown, over: object = {}) {
  return {
    id, account_id: 3, date, authorized_date: null, amount_cents: amount, name, description: name.toUpperCase(),
    merchant_name: name, merchant_logo_url: null, display_name: null, category,
    category_source: 'bank', category_overridden: false, rule_id: null, bank_category: null,
    plaid_category_detailed: null, notes: null, hidden: false, pending: false, flow: 'spending',
    transfer_match_id: null, removed: false, removed_at: null, source: 'plaid',
    created_at: future, updated_at: future, ...over,
  }
}

// Newest first, as the server sends them, split over two pages.
const page1 = [
  txn(5, '2026-11-20', 250000, 'Payroll', income, { flow: 'income' }),
  txn(4, '2026-11-15', -125881, 'City Apartments', rent),
  txn(3, '2026-11-10', -2345, 'Chipotle', food, { notes: 'team lunch' }),
]
const page2 = [
  txn(2, '2026-11-05', -50000, 'Amex payment', ccp, {
    merchant_name: null, description: 'LIVBLE REPAYMENT DES:XXXXX44554', display_name: 'Amex payment',
  }),
  txn(1, '2026-11-03', -880, 'Sweetgreen', null, { pending: true }),
]
const cardTxn = txn(6, '2026-11-12', -1999, 'Netflix', null, { account_id: 4 })

function api(requests: string[] = [], extra: Parameters<typeof serve>[0] = {}) {
  serve({
    'GET /api/v1/accounts': () =>
      json(200, {
        accounts: [
          { id: 4, name: 'Blue Cash', mask: '1005', institution: 'American Express' },
          { id: 3, name: 'Checking', mask: '0352', institution: null },
        ],
      }),
    'GET /api/v1/categories': () => json(200, { categories: [food, rent, income, ccp] }),
    'GET /api/v1/transactions': (req) => {
      const q = new URL(req.url).searchParams
      requests.push(q.toString())
      if (q.get('from') !== '2026-11-01') return json(200, { transactions: [], next_cursor: null })
      if (q.get('account_id') === '4') return json(200, { transactions: [cardTxn], next_cursor: null })
      return q.get('cursor') === 'p2'
        ? json(200, { transactions: page2, next_cursor: null })
        : json(200, { transactions: page1, next_cursor: 'p2' })
    },
    ...extra,
  })
}

const names = () =>
  within(screen.getByRole('list', { name: 'Transactions' }))
    .getAllByRole('listitem')
    .map((li) => li.querySelector('p')?.textContent)

describe('transactions page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('lists the whole month newest first, across pages', async () => {
    const requests: string[] = []
    api(requests)
    renderAt('/transactions?month=2026-11')

    await screen.findByRole('list', { name: 'Transactions' })
    expect(requests).toEqual([
      'from=2026-11-01&to=2026-11-30&limit=500',
      'from=2026-11-01&to=2026-11-30&limit=500&cursor=p2',
    ])
    expect(screen.getByText('5 transactions')).toBeInTheDocument()
    expect(names()).toEqual(['Payroll', 'City Apartments', 'Chipotle', 'Amex payment', 'Sweetgreen'])

    const rows = within(screen.getByRole('list', { name: 'Transactions' })).getAllByRole('listitem')
    expect(within(rows[1]).getByText('-$1,258.81')).toBeInTheDocument()
    expect(within(rows[1]).getByText('Rent & Utilities')).toBeInTheDocument()
    expect(within(rows[1]).getByText('· Checking ••0352')).toBeInTheDocument()
    expect(within(rows[0]).getByText('+$2,500.00')).toBeInTheDocument()
    expect(within(rows[4]).getByText('Uncategorized')).toBeInTheDocument()
    expect(within(rows[4]).getByText('Pending')).toBeInTheDocument()
    expect(within(rows[2]).getByText('team lunch')).toBeInTheDocument()
  })

  it('searches, filters by category, sorts by cost, and clears', async () => {
    api()
    const router = renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })
    await screen.findByRole('option', { name: 'Food & Drink' }) // categories load alongside

    await userEvent.type(screen.getByRole('searchbox', { name: 'Search transactions' }), 'LUNCH')
    expect(names()).toEqual(['Chipotle']) // matched on the note
    expect(screen.getByText('1 of 5 transactions')).toBeInTheDocument()
    await userEvent.clear(screen.getByRole('searchbox', { name: 'Search transactions' }))

    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Sort' }), 'Most expensive first')
    expect(names()).toEqual(['City Apartments', 'Amex payment', 'Chipotle', 'Sweetgreen', 'Payroll'])
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Sort' }), 'Least expensive first')
    expect(names()).toEqual(['Payroll', 'Sweetgreen', 'Chipotle', 'Amex payment', 'City Apartments'])
    expect(router.state.location.search).toBe('?month=2026-11&sort=cost-asc')

    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Category' }), 'Uncategorized')
    expect(names()).toEqual(['Sweetgreen'])
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Category' }), '8') // Food & Drink
    expect(names()).toEqual(['Chipotle'])

    await userEvent.type(screen.getByRole('searchbox', { name: 'Search transactions' }), 'zzz')
    expect(screen.getByText('No matching transactions')).toBeInTheDocument()
    expect(screen.getByText('Nothing matching “zzz” in Food & Drink this month.')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
    expect(names()).toHaveLength(5)
    expect(router.state.location.search).toBe('?month=2026-11&sort=cost-asc') // sort is kept
  })

  it('filters by account on the server and shows each row’s account', async () => {
    const requests: string[] = []
    api(requests)
    const router = renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })
    const select = screen.getByRole('combobox', { name: 'Account' })
    await within(select).findByRole('option', { name: 'Blue Cash ••1005 · American Express' })
    expect(within(select).getByRole('option', { name: 'All accounts' })).toBeInTheDocument()
    expect(within(select).getByRole('option', { name: 'Checking ••0352' })).toBeInTheDocument()

    await userEvent.selectOptions(select, '4')
    await waitFor(() => expect(names()).toEqual(['Netflix']))
    expect(requests.at(-1)).toBe('from=2026-11-01&to=2026-11-30&limit=500&account_id=4')
    expect(router.state.location.search).toBe('?month=2026-11&account=4')
    expect(screen.getByText('1 transaction')).toBeInTheDocument()
    const row = within(screen.getByRole('list', { name: 'Transactions' })).getByRole('listitem')
    expect(within(row).getByText('· Blue Cash ••1005')).toBeInTheDocument()

    // Category and search filters narrow within the account; clearing drops the account too.
    await userEvent.type(screen.getByRole('searchbox', { name: 'Search transactions' }), 'zzz')
    expect(screen.getByText('Nothing matching “zzz” on Blue Cash ••1005 this month.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
    await waitFor(() => expect(names()).toHaveLength(5))
    expect(router.state.location.search).toBe('?month=2026-11')
    expect(select).toHaveValue('')
  })

  it('offers all accounts when an account has nothing that month', async () => {
    api()
    const router = renderAt('/transactions?month=2026-10&account=4')
    expect(await screen.findByText('No transactions in October 2026')).toBeInTheDocument()
    expect(await screen.findByText('Nothing on Blue Cash ••1005 this month.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Show all accounts' }))
    expect(router.state.location.search).toBe('?month=2026-10')
  })

  it('opens the edit form on a row', async () => {
    api()
    renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })
    await userEvent.click(screen.getByRole('button', { name: 'Edit Chipotle' }))
    const form = await screen.findByRole('form', { name: 'Edit Chipotle' })
    expect(within(screen.getByRole('dialog')).getByText('-$23.45 · Tue, Nov 10')).toBeInTheDocument()
    await waitFor(() => expect(within(form).getByLabelText('Category')).toHaveValue('8'))
    expect(within(form).getByLabelText('Notes')).toHaveValue('team lunch')

    await userEvent.click(within(form).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('says so when a month is empty', async () => {
    api()
    renderAt('/transactions?month=2026-10')
    expect(await screen.findByText('No transactions in October 2026')).toBeInTheDocument()
  })

  it('renames a transaction and shows the bank name beside it', async () => {
    const patches: { path: string; body: unknown }[] = []
    api([], {
      'PATCH /api/v1/transactions/3': (req) => {
        void req.json().then((b) => patches.push({ path: new URL(req.url).pathname, body: b }))
        return json(200, page1[2])
      },
      'PATCH /api/v1/transactions/2': (req) => {
        void req.json().then((b) => patches.push({ path: new URL(req.url).pathname, body: b }))
        return json(200, page2[0])
      },
    })
    renderAt('/transactions?month=2026-11')
    await screen.findByRole('list', { name: 'Transactions' })

    // A renamed transaction keeps the bank's text in view, and search finds it by either.
    const rows = within(screen.getByRole('list', { name: 'Transactions' })).getAllByRole('listitem')
    expect(within(rows[3]).getByText('Bank name')).toBeInTheDocument()
    expect(within(rows[3]).getByText('LIVBLE REPAYMENT DES:XXXXX44554')).toBeInTheDocument()
    await userEvent.type(screen.getByRole('searchbox', { name: 'Search transactions' }), 'livble')
    expect(names()).toEqual(['Amex payment'])
    await userEvent.clear(screen.getByRole('searchbox', { name: 'Search transactions' }))

    // Give Chipotle a name; the bank's name is the placeholder.
    await userEvent.click(screen.getByRole('button', { name: 'Edit Chipotle' }))
    let form = await screen.findByRole('form', { name: 'Edit Chipotle' })
    const name = within(form).getByLabelText('Name')
    expect(name).toHaveValue('')
    expect(name).toHaveAttribute('placeholder', 'Chipotle')
    await userEvent.type(name, '  Lunch spot ')
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(patches).toEqual([{ path: '/api/v1/transactions/3', body: { display_name: 'Lunch spot' } }]),
    )
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    // Clearing a name sends null, so the bank's name shows again.
    await userEvent.click(screen.getByRole('button', { name: 'Edit Amex payment' }))
    form = await screen.findByRole('form', { name: 'Edit Amex payment' })
    expect(within(form).getByLabelText('Name')).toHaveValue('Amex payment')
    await userEvent.clear(within(form).getByLabelText('Name'))
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(patches.at(-1)).toEqual({ path: '/api/v1/transactions/2', body: { display_name: null } }),
    )
  })
})
