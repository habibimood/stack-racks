import { QueryClientProvider } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { createBrowserRouter, RouterProvider } from 'react-router'

import { subscribe, getSession } from '@/auth/session'
import { TooltipProvider } from '@/components/ui/tooltip'
import { newQueryClient } from '@/lib/query-client'
import { ThemeProvider } from '@/lib/theme'
import { routes } from '@/routes'

const router = createBrowserRouter(routes)

export function App() {
  const [queryClient] = useState(newQueryClient)

  // Signing out (or an expired session) drops all cached financial data.
  useEffect(
    () =>
      subscribe(() => {
        if (!getSession()) queryClient.clear()
      }),
    [queryClient],
  )

  return (
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <TooltipProvider>
          <RouterProvider router={router} />
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  )
}
