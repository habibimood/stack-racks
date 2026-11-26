import { ChartPie, LayoutGrid, LogOut } from 'lucide-react'
import { useState } from 'react'

import { ApiError, type Schemas } from '@/api/client'
import { useSettings, useUpdateSettings } from '@/api/queries'
import { useSignOut } from '@/auth/use-sign-out'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { LinkedBanksCard } from '@/components/profile/linked-banks-card'
import { ErrorState, LoadingState } from '@/components/states'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'

/** Linked banks, app-wide preferences (shared with Android), and the session. */
export function ProfilePage() {
  const settings = useSettings()
  const save = useUpdateSettings()

  return (
    <div className="max-w-2xl space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Your name</CardTitle>
          <CardDescription>The dashboard greets you with it. Leave it blank for a plain hello.</CardDescription>
        </CardHeader>
        <CardContent>
          {settings.isPending ? (
            <LoadingState rows={1} />
          ) : settings.error ? (
            <ErrorState error={settings.error} onRetry={() => settings.refetch()} />
          ) : (
            <DisplayNameForm key={settings.data.display_name} current={settings.data.display_name} />
          )}
        </CardContent>
      </Card>
      <LinkedBanksCard />
      <Card>
        <CardHeader>
          <CardTitle>Reports</CardTitle>
          <CardDescription>
            The chart monthly reports open with, on the web and in the Android app. You can still switch on the
            Reports page.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {settings.isPending ? (
            <LoadingState rows={1} />
          ) : settings.error ? (
            <ErrorState error={settings.error} onRetry={() => settings.refetch()} />
          ) : (
            <div className="space-y-2">
              <ToggleGroup
                type="single"
                variant="outline"
                value={settings.data.report_view}
                disabled={save.isPending}
                onValueChange={(v) => v && save.mutate({ report_view: v as Schemas['ReportView'] })}
                aria-label="Default report view"
              >
                <ToggleGroupItem value="pie" className="gap-2 px-4">
                  <ChartPie /> Pie
                </ToggleGroupItem>
                <ToggleGroupItem value="treemap" className="gap-2 px-4">
                  <LayoutGrid /> Squares
                </ToggleGroupItem>
              </ToggleGroup>
              {save.error && (
                <p className="text-destructive text-sm">
                  {save.error instanceof ApiError ? save.error.message : "Couldn't save."}
                </p>
              )}
            </div>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Budget alerts</CardTitle>
          <CardDescription>
            A budget gets an amber flag once you've spent this share of it, in every category. It turns red at 100%.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {settings.isPending ? (
            <LoadingState rows={1} />
          ) : settings.error ? (
            <ErrorState error={settings.error} onRetry={() => settings.refetch()} />
          ) : (
            <AlertPercentForm key={settings.data.budget_alert_percent} current={settings.data.budget_alert_percent} />
          )}
        </CardContent>
      </Card>
      <SessionCard />
    </div>
  )
}

function SessionCard() {
  const signOut = useSignOut()
  const [confirming, setConfirming] = useState<'here' | 'everywhere' | null>(null)
  const [pending, setPending] = useState(false)
  const everywhere = confirming === 'everywhere'
  return (
    <Card>
      <CardHeader>
        <CardTitle>Session</CardTitle>
        <CardDescription>You stay signed in on this tab until you log out or close the browser.</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-wrap gap-2">
        <Button variant="destructive" onClick={() => setConfirming('here')}>
          <LogOut />
          Log out
        </Button>
        <Button variant="outline" className="text-destructive" onClick={() => setConfirming('everywhere')}>
          Log out everywhere
        </Button>
        <ConfirmDialog
          open={confirming !== null}
          onOpenChange={(open) => !open && setConfirming(null)}
          title={everywhere ? 'Log out on every device?' : 'Are you sure you want to log out?'}
          confirmLabel={everywhere ? 'Log out everywhere' : 'Log out'}
          pending={pending}
          onConfirm={() => {
            setPending(true)
            void signOut({ everywhere })
          }}
        >
          {everywhere ? (
            <p>
              Every browser and phone signed in to Stack Racks is signed out, this one too. Phones with fingerprint
              sign-in can sign back in with it; to stop that, change the password.
            </p>
          ) : (
            <p>You'll need your password to sign in again.</p>
          )}
        </ConfirmDialog>
      </CardContent>
    </Card>
  )
}

const MAX_DISPLAY_NAME = 40

function DisplayNameForm({ current }: { current: string }) {
  const save = useUpdateSettings()
  const [value, setValue] = useState(current)
  const name = value.trim()
  const valid = [...name].length <= MAX_DISPLAY_NAME
  return (
    <form
      className="space-y-2"
      onSubmit={(e) => {
        e.preventDefault()
        if (valid && name !== current) save.mutate({ display_name: name })
      }}
    >
      <Label htmlFor="display-name">Name</Label>
      <div className="flex items-center gap-2">
        <Input
          id="display-name"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          aria-invalid={!valid}
          autoComplete="given-name"
          className="max-w-xs"
        />
        <Button type="submit" variant="outline" disabled={!valid || name === current || save.isPending}>
          Save
        </Button>
      </div>
      {!valid && <p className="text-destructive text-sm">Use {MAX_DISPLAY_NAME} characters or fewer.</p>}
      {save.error && (
        <p className="text-destructive text-sm">
          {save.error instanceof ApiError ? save.error.message : "Couldn't save."}
        </p>
      )}
    </form>
  )
}

function AlertPercentForm({ current }: { current: number }) {
  const save = useUpdateSettings()
  const [value, setValue] = useState(String(current))
  const n = Number(value)
  const valid = /^\d{1,2}$/.test(value) && n >= 1 && n <= 99
  return (
    <form
      className="space-y-2"
      onSubmit={(e) => {
        e.preventDefault()
        if (valid && n !== current) save.mutate({ budget_alert_percent: n })
      }}
    >
      <Label htmlFor="alert-percent">Flag a budget at</Label>
      <div className="flex items-center gap-2">
        <div className="relative w-24">
          <Input
            id="alert-percent"
            inputMode="numeric"
            value={value}
            onChange={(e) => setValue(e.target.value.trim())}
            aria-invalid={!valid}
            className="pr-7 tabular-nums"
          />
          <span className="text-muted-foreground pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-sm">
            %
          </span>
        </div>
        <Button type="submit" variant="outline" disabled={!valid || n === current || save.isPending}>
          Save
        </Button>
      </div>
      {!valid && <p className="text-destructive text-sm">Enter a whole number from 1 to 99.</p>}
      {save.error && (
        <p className="text-destructive text-sm">
          {save.error instanceof ApiError ? save.error.message : "Couldn't save."}
        </p>
      )}
    </form>
  )
}
