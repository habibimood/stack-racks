import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { TransactionRow } from '@/components/transactions/transaction-row'
import { newQueryClient } from '@/lib/query-client'
import type { CashEntry } from '@/lib/tags'
import type { Transaction } from '@/lib/transactions'
import { json, serve } from '@/test/fetch-mock'
import { pickOption } from '@/test/select'

const transferOut = { id: 21, name: 'Transfer Out', kind: 'transfer', plaid_primary: 'TRANSFER_OUT', custom: false, default_name: 'Transfer Out', color: '#64748b', budget_group: 'wants', icon: 'call_made' } as const
const travel = { ...transferOut, id: 16, name: 'Travel', kind: 'expense', plaid_primary: 'TRAVEL', icon: 'flight' } as const
const income = { ...transferOut, id: 3, name: 'Income', kind: 'income', plaid_primary: 'INCOME', icon: 'payments' } as const

function txn(over: Partial<Transaction>): Transaction {
  return {
    id: 1, account_id: 1, date: '2026-11-28', authorized_date: null, amount_cents: -20000, name: 'ATM withdrawal',
    description: 'ATM WITHDRAWAL', merchant_name: null, merchant_logo_url: null, display_name: null,
    category: transferOut, category_source: 'bank', category_overridden: false, rule_id: null, bank_category: null,
    plaid_category_detailed: 'TRANSFER_OUT_WITHDRAWAL', notes: null, hidden: false, tag: null, pending: false, flow: 'spending',
    counted_cents: -14000, paid_back_cents: 0, payback: null, cash_withdrawal: true, cash_lines_cents: 6000, cash_line: null,
    transfer_match_id: null, removed: false, removed_at: null, source: 'plaid', created_at: '', updated_at: '', ...over,
  }
}

const taxi: CashEntry = {
  id: 9, tag_id: null, withdrawal_id: 1, category: travel, date: '2026-12-02', amount_cents: 6000, applied_cents: 6000,
  description: 'Taxi', notes: null, created_at: '', updated_at: '',
}

function setup(t: Transaction) {
  const posts: unknown[] = []
  serve({
    'GET /api/v1/categories': () => json(200, { categories: [transferOut, travel, income] }),
    'GET /api/v1/tags': () => json(200, { tags: [] }),
    'GET /api/v1/transactions/1/cash-entries': () => json(200, { cash_entries: [taxi] }),
    'POST /api/v1/transactions/1/cash-entries': (req) => {
      void req.json().then((b) => posts.push(b))
      return json(201, { ...taxi, id: 10 })
    },
  })
  render(
    <QueryClientProvider client={newQueryClient()}>
      <ul>
        <TransactionRow t={t} details />
      </ul>
    </QueryClientProvider>,
  )
  return posts
}

describe('cash lines', () => {
  it('shows what a withdrawal accounts for and adds cash spending to it', async () => {
    const posts = setup(txn({}))
    expect(screen.getByText('$200.00 · $60.00 accounted for · $140.00 left')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Edit ATM withdrawal' }))
    const section = await screen.findByRole('region', { name: 'Cash spending' })
    expect(await within(section).findByText('Taxi')).toBeInTheDocument()
    expect(within(section).getByText('$140.00 not accounted for')).toBeInTheDocument()

    await userEvent.click(within(section).getByRole('button', { name: 'Add cash spending' }))
    const form = within(section).getByRole('form', { name: 'Add cash spending' })
    await userEvent.type(within(form).getByLabelText('Amount spent'), '140.01')
    expect(within(form).getByText('At most $140.00.')).toBeInTheDocument()
    expect(within(form).getByRole('button', { name: 'Add' })).toBeDisabled()

    await userEvent.clear(within(form).getByLabelText('Amount spent'))
    await userEvent.type(within(form).getByLabelText('Amount spent'), '80')
    await userEvent.type(within(form).getByLabelText('What for'), ' Street food ')
    // Only spending categories can be picked.
    await userEvent.click(within(form).getByLabelText('Category'))
    expect(screen.queryByRole('option', { name: /Income/ })).not.toBeInTheDocument()
    await userEvent.keyboard('{Escape}')
    await pickOption(within(form).getByLabelText('Category'), 'Travel')
    await userEvent.click(within(form).getByRole('button', { name: 'Add' }))

    await vi.waitFor(() => expect(posts).toHaveLength(1))
    expect(posts[0]).toEqual({ date: '2026-11-28', amount_cents: 8000, description: 'Street food', category_id: 16 })
  })

  it('offers no cash spending on other transactions', async () => {
    setup(txn({ cash_withdrawal: false, cash_lines_cents: 0, counted_cents: -20000, name: 'Dinner' }))
    await userEvent.click(screen.getByRole('button', { name: 'Edit Dinner' }))
    await screen.findByRole('form', { name: 'Edit Dinner' })
    expect(screen.queryByRole('region', { name: 'Cash spending' })).not.toBeInTheDocument()
  })

  it("shows a report's copy for a cash line as the line, without an edit button", () => {
    setup(
      txn({
        category: travel,
        counted_cents: -6000,
        cash_line: { entry_id: 9, description: 'Taxi', date: '2026-12-02' },
      }),
    )
    expect(screen.getByText('Taxi')).toBeInTheDocument()
    expect(screen.getByText('-$60.00')).toBeInTheDocument()
    expect(screen.getByText('ATM withdrawal · $200.00 on Sat, Nov 28')).toBeInTheDocument()
    expect(screen.getByText('Cash')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Edit/ })).not.toBeInTheDocument()
  })
})
