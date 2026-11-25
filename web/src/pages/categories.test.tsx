import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { clearSession, setSession } from '@/auth/session'
import { json, serve } from '@/test/fetch-mock'
import { renderAt } from '@/test/render'
import { pickOption } from '@/test/select'

const future = new Date(Date.now() + 3600_000).toISOString()
const cat = (id: number, name: string, color: string, kind = 'expense', custom = false, icon = 'category') => ({
  id, name, color, kind, plaid_primary: null, custom, icon, default_name: custom ? null : name,
})
const food = cat(8, 'Food & Drink', '#f59e0b', 'expense', false, 'restaurant')
const income = cat(1, 'Income', '#22c55e', 'income')
const coffee = cat(30, 'Coffee', '#f43f5e', 'expense', true)

type Call = { method: string; path: string; body?: unknown }

function api(calls: Call[], opts: { deleteCategory?: 'ok' | 'in-use'; rules?: unknown[] } = {}) {
  let categories = [food, income, coffee]
  let rules = opts.rules ?? [
    { id: 5, label: 'Starbucks', category: coffee, transaction_count: 12, created_at: future, updated_at: future },
  ]
  const record = async (req: Request) => {
    const path = new URL(req.url).pathname
    const text = await req.text()
    calls.push({ method: req.method, path, ...(text ? { body: JSON.parse(text) } : {}) })
  }
  serve({
    'GET /api/v1/categories': () => json(200, { categories }),
    'POST /api/v1/categories': (req) => {
      void record(req)
      const created = cat(31, 'Side gig', '#0369a1', 'income', true)
      categories = [...categories, created]
      return json(201, created)
    },
    'PATCH /api/v1/categories/30': (req) => {
      void record(req)
      categories = categories.map((c) => (c.id === 30 ? { ...c, name: 'Cafés' } : c))
      return json(200, { ...coffee, name: 'Cafés' })
    },
    'PATCH /api/v1/categories/8': ((req: Request) => {
      const body = req.clone().json() as Promise<object>
      void record(req)
      return body.then((b) => {
        categories = categories.map((c) => (c.id === 8 ? { ...c, ...b } : c))
        return json(200, categories.find((c) => c.id === 8))
      })
    }) as unknown as (req: Request) => Response,
    'DELETE /api/v1/categories/30': (req) => {
      void record(req)
      if (opts.deleteCategory === 'in-use') {
        return json(409, {
          error: { code: 'conflict', message: 'Category has 3 transactions. Re-categorize them before deleting it.' },
        })
      }
      categories = categories.filter((c) => c.id !== 30)
      return new Response(null, { status: 204 })
    },
    'GET /api/v1/rules': () => json(200, { rules }),
    'PATCH /api/v1/rules/5': (req) => {
      void record(req)
      return json(200, { ...(rules[0] as object), category: food })
    },
    'DELETE /api/v1/rules/5': (req) => {
      void record(req)
      rules = []
      return new Response(null, { status: 204 })
    },
  })
}

describe('categories page', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('creates a custom category', async () => {
    const calls: Call[] = []
    api(calls)
    renderAt('/categories')

    await userEvent.click(await screen.findByRole('button', { name: 'New category' }))
    const form = screen.getByRole('form', { name: 'New category' })
    expect(within(form).getByRole('button', { name: 'Create' })).toBeDisabled()
    await userEvent.type(within(form).getByLabelText('Name'), '  Side gig ')
    await pickOption(within(form).getByLabelText('Type'), 'Income')
    await userEvent.click(within(form).getByRole('button', { name: 'Create' }))

    await waitFor(() =>
      expect(calls).toEqual([{ method: 'POST', path: '/api/v1/categories', body: { name: 'Side gig', kind: 'income' } }]),
    )
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(await within(screen.getByRole('list', { name: 'Income' })).findByText('Side gig')).toBeInTheDocument()
  })

  it('renames a built-in category, keeps its type, and resets it', async () => {
    const calls: Call[] = []
    api(calls)
    renderAt('/categories')

    const expenses = await screen.findByRole('list', { name: 'Expenses' })
    expect(screen.queryByRole('button', { name: 'Delete Food & Drink' })).not.toBeInTheDocument()
    await userEvent.click(within(expenses).getByRole('button', { name: 'Edit Food & Drink' }))
    let form = screen.getByRole('form', { name: 'Edit Food & Drink' })
    expect(within(form).getByLabelText('Type')).toBeDisabled()
    expect(within(form).queryByRole('button', { name: /Reset to/ })).not.toBeInTheDocument()
    await userEvent.clear(within(form).getByLabelText('Name'))
    await userEvent.type(within(form).getByLabelText('Name'), 'Eating Out')
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(calls).toEqual([{ method: 'PATCH', path: '/api/v1/categories/8', body: { name: 'Eating Out' } }]),
    )
    expect(await within(expenses).findByText('Eating Out')).toBeInTheDocument()
    expect(within(expenses).getByText('Bank name: Food & Drink')).toBeInTheDocument()

    await userEvent.click(within(expenses).getByRole('button', { name: 'Edit Eating Out' }))
    form = screen.getByRole('form', { name: 'Edit Eating Out' })
    await userEvent.click(within(form).getByRole('button', { name: 'Reset to Food & Drink' }))
    expect(within(form).getByLabelText('Name')).toHaveValue('Food & Drink')
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(calls.at(-1)).toEqual({ method: 'PATCH', path: '/api/v1/categories/8', body: { name: 'Food & Drink' } }))
    await waitFor(() => expect(within(expenses).queryByText('Bank name: Food & Drink')).not.toBeInTheDocument())
  })

  it('renames a custom category', async () => {
    const calls: Call[] = []
    api(calls)
    renderAt('/categories')

    const expenses = await screen.findByRole('list', { name: 'Expenses' })
    expect(within(expenses).getByText('Coffee')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Edit Coffee' }))
    const name = within(screen.getByRole('form', { name: 'Edit Coffee' })).getByLabelText('Name')
    expect(name).toHaveValue('Coffee')
    await userEvent.clear(name)
    await userEvent.type(name, 'Cafés')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(calls).toEqual([{ method: 'PATCH', path: '/api/v1/categories/30', body: { name: 'Cafés' } }]),
    )
    expect(await within(screen.getByRole('list', { name: 'Expenses' })).findByText('Cafés')).toBeInTheDocument()
  })

  it("explains why a category in use can't be deleted", async () => {
    const calls: Call[] = []
    api(calls, { deleteCategory: 'in-use' })
    renderAt('/categories')

    await userEvent.click(await screen.findByRole('button', { name: 'Delete Coffee' }))
    expect(screen.getByRole('heading', { name: 'Delete “Coffee”?' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Delete category' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Category has 3 transactions. Re-categorize them before deleting it.',
    )
    expect(screen.getByRole('dialog')).toBeInTheDocument() // stays open
    expect(calls).toEqual([{ method: 'DELETE', path: '/api/v1/categories/30' }])
  })

  it('deletes an unused custom category', async () => {
    const calls: Call[] = []
    api(calls, { deleteCategory: 'ok' })
    renderAt('/categories')

    await userEvent.click(await screen.findByRole('button', { name: 'Delete Coffee' }))
    await userEvent.click(screen.getByRole('button', { name: 'Delete category' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await waitFor(() =>
      expect(within(screen.getByRole('list', { name: 'Expenses' })).queryByText('Coffee')).not.toBeInTheDocument(),
    )
  })

  it('re-points and deletes a merchant rule', async () => {
    const calls: Call[] = []
    api(calls)
    renderAt('/categories')

    const rules = await screen.findByRole('list', { name: 'Merchant rules' })
    expect(within(rules).getByText('Starbucks')).toBeInTheDocument()
    expect(within(rules).getByText('12 transactions')).toBeInTheDocument()
    const select = within(rules).getByRole('combobox', { name: 'Category for Starbucks' })
    expect(select).toHaveTextContent('Coffee')

    await pickOption(select, 'Food & Drink')
    await waitFor(() =>
      expect(calls).toEqual([{ method: 'PATCH', path: '/api/v1/rules/5', body: { category_id: 8 } }]),
    )

    await userEvent.click(within(rules).getByRole('button', { name: 'Delete rule for Starbucks' }))
    expect(screen.getByText(/go back to the bank’s category/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Delete rule' }))
    await waitFor(() => expect(calls.at(-1)).toEqual({ method: 'DELETE', path: '/api/v1/rules/5' }))
    expect(await screen.findByText('No rules yet')).toBeInTheDocument()
  })
})

describe('category icons', () => {
  beforeEach(() => setSession({ token: 'tok', expiresAt: future }))
  afterEach(() => clearSession())

  it('picks an icon for a built-in category from a searchable grid', async () => {
    const user = userEvent.setup()
    const calls: Call[] = []
    api(calls)
    renderAt('/categories')

    const trigger = await screen.findByRole('button', { name: 'Icon for Food & Drink' })
    expect(trigger).toHaveTextContent('restaurant')
    await user.click(trigger)
    expect(screen.getByRole('option', { name: 'Restaurant' })).toHaveAttribute('aria-selected', 'true')

    await user.type(screen.getByLabelText('Search icons'), 'pizza')
    expect(screen.getAllByRole('option').map((o) => o.getAttribute('aria-label'))).toEqual(['Local pizza'])
    await user.click(screen.getByRole('option', { name: 'Local pizza' }))

    await waitFor(() =>
      expect(calls).toEqual([{ method: 'PATCH', path: '/api/v1/categories/8', body: { icon: 'local_pizza' } }]),
    )
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Icon for Food & Drink' })).toHaveTextContent('local_pizza'),
    )
  })

  it('says when no icon matches the search', async () => {
    const user = userEvent.setup()
    api([])
    renderAt('/categories')
    await user.click(await screen.findByRole('button', { name: 'Icon for Coffee' }))
    await user.type(screen.getByLabelText('Search icons'), 'zzz')
    expect(screen.getByText('No icons match.')).toBeInTheDocument()
  })
})
