import { CircleAlert, CircleCheck, ExternalLink, LoaderCircle } from 'lucide-react'

import { ApiError, type Schemas } from '@/api/client'
import { useLinkSession, useStartLink } from '@/api/queries'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'

type PlaidItem = Schemas['PlaidItem']

/**
 * Links a bank through Plaid Hosted Link, or logs in again to a linked one
 * (`item`). Plaid's page opens in a new tab; this dialog waits for the user
 * to finish there.
 */
export function LinkBankDialog({
  open,
  item,
  onClose,
}: {
  open: boolean
  /** The bank to log in to again; null to link a new one. */
  item: PlaidItem | null
  onClose: () => void
}) {
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="lg:w-[35vw]">{open && <LinkFlow item={item} onClose={onClose} />}</DialogContent>
    </Dialog>
  )
}

function LinkFlow({ item, onClose }: { item: PlaidItem | null; onClose: () => void }) {
  const start = useStartLink()
  const check = useLinkSession(start.data?.id ?? null)
  const session = check.data ?? start.data
  const bank = item?.institution_name ?? 'your bank'

  const title = item ? `Log in to ${bank} again` : 'Link a bank'

  if (!session) {
    return (
      <>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription asChild>
            <div className="space-y-2">
              {item ? (
                <p>
                  {bank} needs you to log in again (for example after a password change). This repairs the existing
                  link; nothing new is billed.
                </p>
              ) : (
                <>
                  <p>You'll log in to your bank on Plaid's page, in a new tab. Up to two years of history comes in.</p>
                  <p>Plaid bills each linked bank, and each bank can only be linked once.</p>
                </>
              )}
            </div>
          </DialogDescription>
        </DialogHeader>
        <ErrorText error={start.error} />
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} disabled={start.isPending}>
            Cancel
          </Button>
          <Button onClick={() => start.mutate(item?.id ?? null)} disabled={start.isPending}>
            {start.isPending ? 'Starting…' : 'Continue'}
          </Button>
        </DialogFooter>
      </>
    )
  }

  if (session.status === 'completed') {
    const linked = session.item
    const name = linked?.institution_name ?? bank
    return (
      <>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <CircleCheck className="text-positive size-5" aria-hidden />
            {item ? `${name} is connected again` : `Linked ${name}`}
          </DialogTitle>
          <DialogDescription>
            {linked && !item && `${linked.account_count} ${linked.account_count === 1 ? 'account' : 'accounts'} added. `}
            Older history can take a few minutes to arrive; it fills in on the next sync.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button onClick={onClose}>Done</Button>
        </DialogFooter>
      </>
    )
  }

  if (session.status === 'failed' || session.status === 'expired') {
    return (
      <>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <CircleAlert className="text-destructive size-5" aria-hidden />
            {item ? 'Not logged in' : 'Nothing was linked'}
          </DialogTitle>
          <DialogDescription>{failureText(session)}</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            Close
          </Button>
          <Button onClick={() => start.reset()}>Start again</Button>
        </DialogFooter>
      </>
    )
  }

  return (
    <>
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription>
          Open Plaid, log in to your bank, then come back to this tab. The link works until{' '}
          {new Date(session.expires_at).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })}.
        </DialogDescription>
      </DialogHeader>
      <Button asChild className="w-full">
        <a href={session.url} target="_blank" rel="noopener noreferrer">
          Open Plaid
          <ExternalLink />
        </a>
      </Button>
      <p className="text-muted-foreground flex items-center gap-2 text-sm" role="status">
        <LoaderCircle className="size-4 animate-spin" aria-hidden />
        Waiting for you to finish in Plaid…
      </p>
      <ErrorText error={check.error} />
      <DialogFooter>
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
        <Button variant="outline" onClick={() => check.refetch()} disabled={check.isFetching}>
          {check.isFetching ? 'Checking…' : "I'm done"}
        </Button>
      </DialogFooter>
    </>
  )
}

function failureText(s: Schemas['LinkSession']): string {
  if (s.status === 'expired') return 'The link expired before you finished. Start again to get a new one.'
  switch (s.error_code) {
    case 'USER_EXITED':
      return 'Plaid was closed before you finished.'
    case 'ALREADY_LINKED':
      return 'That bank is already linked. Each bank can be linked once; use Sync now on it instead.'
    default:
      return `Plaid couldn't finish${s.error_code ? ` (${s.error_code})` : ''}. Try again in a few minutes.`
  }
}

function ErrorText({ error }: { error: Error | null }) {
  if (!error) return null
  return (
    <p className="text-destructive text-sm" role="alert">
      {error instanceof ApiError ? error.message : 'Something went wrong.'}
    </p>
  )
}
