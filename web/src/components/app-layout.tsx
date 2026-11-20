import { useQueryClient } from '@tanstack/react-query'
import { LogOut } from 'lucide-react'
import { Outlet, useMatches } from 'react-router'

import { api } from '@/api/client'
import { clearSession } from '@/auth/session'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { SidebarInset, SidebarProvider, SidebarTrigger } from '@/components/ui/sidebar'
import { AppSidebar } from './app-sidebar'
import { ThemeToggle } from './theme-toggle'

export interface RouteHandle {
  title: string
}

function usePageTitle(): string {
  const matches = useMatches()
  for (let i = matches.length - 1; i >= 0; i--) {
    const h = matches[i].handle as RouteHandle | undefined
    if (h?.title) return h.title
  }
  return ''
}

export function AppLayout() {
  const title = usePageTitle()
  const queryClient = useQueryClient()

  const signOut = async () => {
    // Best effort: the session is forgotten locally either way.
    await api.POST('/api/v1/auth/logout').catch(() => undefined)
    clearSession()
    queryClient.clear()
  }

  return (
    <SidebarProvider>
      <AppSidebar />
      <SidebarInset>
        <header className="bg-background/95 sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b px-4 backdrop-blur">
          <SidebarTrigger className="-ml-1" />
          <Separator orientation="vertical" className="mr-1 data-[orientation=vertical]:h-4" />
          <h1 className="truncate text-base font-medium">{title}</h1>
          <div className="ml-auto flex items-center gap-1">
            <ThemeToggle />
            <Button variant="ghost" size="sm" onClick={signOut}>
              <LogOut />
              <span className="hidden sm:inline">Sign out</span>
            </Button>
          </div>
        </header>
        <main className="mx-auto w-full max-w-6xl flex-1 p-4 md:p-6">
          <title>{title ? `${title} · Stack Racks` : 'Stack Racks'}</title>
          <Outlet />
        </main>
      </SidebarInset>
    </SidebarProvider>
  )
}
