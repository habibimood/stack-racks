import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { TransactionRow } from '@/components/transactions/transaction-row'
import { newQueryClient } from '@/lib/query-client'
import type { Transaction } from '@/lib/transactions'
import { json, serve } from '@/test/fetch-mock'
import { pickOption } from '@/test/select'

const travel = { id: 16, name: 'Travel', kind: 'expense', plaid_primary: 'TRAVEL', custom: false, default_name: 'Travel', color: '#14b8a6', budget_group: 'wants', icon: 'flight' } as const
const transferIn = { ...travel, id: 20, name: 'Transfer In', kind: 'transfer', plaid_primary: 'TRANSFER_IN', icon: 'call_received' } as const

function txn(over: Partial<Transaction>): Transaction {
  return {
    id: 1, account_id: 1, date: '2026-12-02', authorized_date: null, amount_cents: 30000, name: 'Zelle from Sam',
    description: 'ZELLE FROM SAM', merchant_name: null, merchant_logo_url: null, display_name: null,
    category: transferIn, category_source: 'bank', category_overridden: false, rule_id: null, bank_category: null,
    plaid_category_detailed: null, notes: null, hidden: false, tag: null, pending: false, flow: 'transfer_external',
    counted_cents: 30000, paid_back_cents: 0, payback: null, cash_withdrawal: false, cash_lines_cents: 0, cash_line: null, transfer_match_id: null, removed: false,
    removed_at: null, source: 'plaid', created_at: '', updated_at: '', ...over,
  }
}

const hotel = txn({ id: 5, date: '2026-11-10', amount_cents: -90000, counted_cents: -90000, name: 'Hilton', merchant_name: 'Hilton', category: travel, flow: 'spending' })
const dinner = txn({ id: 6, date: '2026-11-11', amount_cents: -12000, counted_cents: -12000, name: "Joe's", merchant_name: "Joe's", category: travel, flow: 'spending' })

function setup(t: Transaction) {
  const patches: unknown[] = []
  serve({
    'GET /api/v1/categories': () => json(200, { categories: [travel, transferIn] }),
    'GET /api/v1/tags': () => json(200, { tags: [] }),
    'GET /api/v1/transactions/1/payback-targets': () =>
      json(200, { targets: [{ transaction: hotel, remaining_cents: 60000 }, { transaction: dinner, remaining_cents: 12000 }] }),
    'PATCH /api/v1/transactions/1': (req) => {
      void req.json().then((b) => patches.push(b))
      return json(200, t)
    },
  })
  render(
    <QueryClientProvider client={newQueryClient()}>
      <ul>
        <TransactionRow t={t} details />
      </ul>
    </QueryClientProvider>,
  )
  return patches
}

async function openForm(name: string) {
  await userEvent.click(screen.getByRole('button', { name: `Edit ${name}` }))
  return screen.findByRole('form', { name: `Edit ${name}` })
}

describe('payback', () => {
  it('marks money received as paying back a purchase picked from the list', async () => {
    const patches = setup(txn({}))
    const form = await openForm('Zelle from Sam')
    await pickOption(within(form).getByLabelText('Payback for'), 'A purchase')

    const list = await within(form).findByRole('list', { name: 'Purchases' })
    expect(within(list).getByText('Hilton')).toBeInTheDocument()
    expect(within(list).getByText('$600.00 left')).toBeInTheDocument() // others paid back $300
    expect(within(form).getByRole('button', { name: 'Save' })).toBeDisabled() // no purchase picked yet

    await userEvent.type(within(form).getByLabelText('Search purchases'), 'hil')
    expect(within(list).queryByText("Joe's")).not.toBeInTheDocument()
    await userEvent.click(within(list).getByRole('button', { name: /Hilton/ }))
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(patches).toEqual([{ payback_for_id: 5 }]))
  })

  it('ends a payback and shows what it paid back', async () => {
    const linked = txn({
      flow: 'payback', counted_cents: 5000,
      payback: { for_transaction: { id: 5, name: 'Hilton', date: '2026-11-10', amount_cents: -90000 }, tag: false, applied_cents: 25000, parts: [] },
    })
    const patches = setup(linked)
    expect(screen.getByText('$250.00 of Hilton (Tue, Nov 10) · $50.00 kept as received')).toBeInTheDocument()
    expect(screen.getByText('Payback')).toBeInTheDocument()

    const form = await openForm('Zelle from Sam')
    await pickOption(within(form).getByLabelText('Payback for'), 'Not a payback')
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(patches).toEqual([{ payback_for_id: null }]))
  })

  it('pays back its tag, which needs a tag', async () => {
    const patches = setup(txn({ tag: { id: 3, name: 'Trip' } }))
    const form = await openForm('Zelle from Sam')
    await pickOption(within(form).getByLabelText('Payback for'), 'The tag “Trip”')
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(patches).toEqual([{ payback_tag: true }]))
  })

  it('shows what was paid back on a purchase', () => {
    setup({ ...hotel, id: 1, paid_back_cents: 60000, counted_cents: -30000 })
    expect(screen.getByText('$900.00 · $600.00 paid back · your share $300.00')).toBeInTheDocument()
  })

  it('has no payback choice on a purchase', async () => {
    setup({ ...hotel, id: 1 })
    const form = await openForm('Hilton')
    expect(within(form).queryByLabelText('Payback for')).not.toBeInTheDocument()
  })
})
