import { Landmark } from 'lucide-react'

import type { Schemas } from '@/api/client'
import { useAccounts, useUpdateAccount } from '@/api/queries'
import { ColorPicker } from '@/components/color-picker'
import { EmptyState, ErrorState, LoadingState } from '@/components/states'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatCents } from '@/lib/money'

const typeLabel: Record<Schemas['AccountType'], string> = {
  checking: 'Checking',
  savings: 'Savings',
  credit_card: 'Credit card',
  cash: 'Cash',
  investment: 'Investment',
  loan: 'Loan',
  other: 'Other',
}

function balance(a: Schemas['Account']): string {
  // Linked accounts show the bank-reported balance. Balances for manual
  // accounts are not computed yet.
  const cents = a.balance?.current_cents
  return cents == null ? '—' : formatCents(cents)
}

export function AccountsPage() {
  const { data, isPending, error, refetch } = useAccounts()
  const save = useUpdateAccount()

  if (isPending) return <LoadingState />
  if (error) return <ErrorState error={error} onRetry={() => refetch()} />
  if (data.length === 0) {
    return (
      <EmptyState icon={Landmark} title="No accounts yet">
        Link a bank in Settings to bring in your accounts and transactions.
      </EmptyState>
    )
  }

  return (
    <Card className="py-0">
      <CardContent className="px-0">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="pl-4">Account</TableHead>
              <TableHead>Type</TableHead>
              <TableHead className="hidden md:table-cell">Institution</TableHead>
              <TableHead className="pr-4 text-right">Balance</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data.map((a) => (
              <TableRow key={a.id}>
                <TableCell className="pl-4 font-medium">
                  <span className="inline-flex items-center gap-3 align-middle">
                    <ColorPicker
                      color={a.color}
                      label={`Color for ${a.name}`}
                      disabled={save.isPending}
                      onChange={(color) => save.mutate({ id: a.id, body: { color } })}
                    />
                    {a.name}
                  </span>
                  {a.mask && <span className="text-muted-foreground ml-2 text-xs">••{a.mask}</span>}
                </TableCell>
                <TableCell>
                  <Badge variant="secondary">{typeLabel[a.type]}</Badge>
                </TableCell>
                <TableCell className="text-muted-foreground hidden md:table-cell">{a.institution ?? '—'}</TableCell>
                <TableCell className="pr-4 text-right tabular-nums">{balance(a)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}
