import { useQueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { clearSession } from '@/auth/session'

/**
 * Ends the session on the server (best effort) and forgets it and all cached data here.
 * With `everywhere`, every session on every device ends.
 */
export function useSignOut() {
  const queryClient = useQueryClient()
  return async ({ everywhere = false }: { everywhere?: boolean } = {}) => {
    await api.POST(everywhere ? '/api/v1/auth/logout-all' : '/api/v1/auth/logout').catch(() => undefined)
    clearSession()
    queryClient.clear()
  }
}
