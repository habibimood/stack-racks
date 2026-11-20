import { useQuery } from '@tanstack/react-query'

import { api, unwrap } from './client'

// Query hooks, one per read endpoint as pages need them.

export const queryKeys = {
  accounts: ['accounts'] as const,
}

export function useAccounts() {
  return useQuery({
    queryKey: queryKeys.accounts,
    queryFn: () => unwrap(api.GET('/api/v1/accounts')),
    select: (d) => d.accounts,
  })
}
