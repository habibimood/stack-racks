import { useQueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { clearSession } from '@/auth/session'

/** Ends the session on the server (best effort) and forgets it and all cached data here. */
export function useSignOut() {
  const queryClient = useQueryClient()
  return async () => {
    await api.POST('/api/v1/auth/logout').catch(() => undefined)
    clearSession()
    queryClient.clear()
  }
}
