import { ChartPie, LayoutGrid } from 'lucide-react'

import { ApiError, type Schemas } from '@/api/client'
import { useSettings, useUpdateSettings } from '@/api/queries'
import { ErrorState, LoadingState } from '@/components/states'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'

export function SettingsPage() {
  const settings = useSettings()
  const save = useUpdateSettings()

  return (
    <div className="max-w-2xl space-y-6">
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
      <p className="text-muted-foreground text-sm">
        Linking banks, running a sync, and managing your session are coming soon.
      </p>
    </div>
  )
}
