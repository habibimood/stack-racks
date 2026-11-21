import { Landmark, Plus, RefreshCw, Unlink } from 'lucide-react'
import { useState } from 'react'

import { ApiError, type Schemas } from '@/api/client'
import { usePlaidItems, useSyncPlaidItem, useUnlinkPlaidItem } from '@/api/queries'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState, LoadingState } from '@/components/states'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { formatAgo } from '@/lib/relative-time'
import { cn } from '@/lib/utils'
import { LinkBankDialog } from './link-bank-dialog'

type PlaidItem = Schemas['PlaidItem']

const bankName = (i: PlaidItem) => i.institution_name ?? 'Unknown bank'

/** The banks linked through Plaid: link one, sync, log in again, unlink. */
export function LinkedBanksCard() {
  const items = usePlaidItems()
  // null item = linking a new bank.
  const [linking, setLinking] = useState<{ item: PlaidItem | null } | null>(null)
  const [unlinking, setUnlinking] = useState<PlaidItem | null>(null)
  const unlink = useUnlinkPlaidItem()
  const notConfigured = items.error instanceof ApiError && items.error.code === 'plaid_not_configured'

  return (
    <Card>
      <CardHeader>
        <CardTitle>Linked banks</CardTitle>
        <CardDescription className="col-span-2">
          Linked banks sync through Plaid once a day, or whenever you press Sync now.
        </CardDescription>
        {items.data && (
          <CardAction>
            <Button size="sm" onClick={() => setLinking({ item: null })}>
              <Plus />
              Link a bank
            </Button>
          </CardAction>
        )}
      </CardHeader>
      <CardContent>
        {items.isPending ? (
          <LoadingState rows={2} />
        ) : notConfigured ? (
          <p className="text-muted-foreground text-sm">
            Bank linking isn't set up on this server: it has no Plaid keys.
          </p>
        ) : items.error ? (
          <ErrorState error={items.error} onRetry={() => items.refetch()} />
        ) : items.data.length === 0 ? (
          <p className="text-muted-foreground text-sm">No banks linked yet.</p>
        ) : (
          <ul className="divide-border divide-y" aria-label="Linked banks">
            {items.data.map((i) => (
              <BankRow
                key={i.id}
                item={i}
                onRelink={() => setLinking({ item: i })}
                onUnlink={() => {
                  unlink.reset()
                  setUnlinking(i)
                }}
              />
            ))}
          </ul>
        )}
      </CardContent>

      <LinkBankDialog open={linking !== null} item={linking?.item ?? null} onClose={() => setLinking(null)} />
      <ConfirmDialog
        open={unlinking !== null}
        onOpenChange={(o) => !o && setUnlinking(null)}
        title={`Unlink ${unlinking ? bankName(unlinking) : ''}?`}
        confirmLabel="Unlink"
        pending={unlink.isPending}
        error={unlink.error?.message}
        onConfirm={() => unlinking && unlink.mutate(unlinking.id, { onSuccess: () => setUnlinking(null) })}
      >
        <p>
          Plaid stops billing for it and it stops syncing. Its accounts and their transaction history are kept. You
          can link it again later.
        </p>
      </ConfirmDialog>
    </Card>
  )
}

function BankRow({ item, onRelink, onUnlink }: { item: PlaidItem; onRelink: () => void; onUnlink: () => void }) {
  const sync = useSyncPlaidItem()
  const name = bankName(item)
  const needsLogin = item.status === 'login_required'
  const accounts = `${item.account_count} ${item.account_count === 1 ? 'account' : 'accounts'}`
  const synced = item.last_synced_at ? `Synced ${formatAgo(item.last_synced_at)}` : 'Not synced yet'

  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3">
      <span className="bg-muted flex size-9 shrink-0 items-center justify-center rounded-full" aria-hidden>
        <Landmark className="size-4" />
      </span>
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
          {name}
          <StatusBadge status={item.status} />
        </p>
        <p className="text-muted-foreground text-xs">
          {accounts} · {synced}
          {item.status === 'error' && item.last_error_code && ` · ${item.last_error_code}`}
        </p>
        {sync.isSuccess && (
          <p className="text-muted-foreground text-xs" role="status">
            Up to date · {sync.data.added} new {sync.data.added === 1 ? 'transaction' : 'transactions'}
          </p>
        )}
        {sync.error && (
          <p className="text-destructive text-xs" role="alert">
            {sync.error.message}
          </p>
        )}
      </div>
      <div className="flex items-center gap-1">
        {needsLogin ? (
          <Button size="sm" onClick={onRelink}>
            Log in again
          </Button>
        ) : (
          <Button
            variant="outline"
            size="sm"
            onClick={() => sync.mutate(item.id)}
            disabled={sync.isPending}
            aria-label={`Sync ${name} now`}
          >
            <RefreshCw className={cn(sync.isPending && 'animate-spin')} />
            {sync.isPending ? 'Syncing…' : 'Sync now'}
          </Button>
        )}
        <Button
          variant="ghost"
          size="icon"
          className="text-muted-foreground hover:text-destructive size-8"
          aria-label={`Unlink ${name}`}
          onClick={onUnlink}
        >
          <Unlink />
        </Button>
      </div>
    </li>
  )
}

function StatusBadge({ status }: { status: PlaidItem['status'] }) {
  switch (status) {
    case 'ok':
      return (
        <Badge variant="outline" className="gap-1.5 font-normal">
          <span className="bg-positive size-1.5 rounded-full" aria-hidden />
          Connected
        </Badge>
      )
    case 'login_required':
      return <Badge className="border-transparent bg-amber-500 text-black">Needs login</Badge>
    default:
      return <Badge variant="destructive">Sync error</Badge>
  }
}
