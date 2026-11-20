import { QueryClient } from '@tanstack/react-query'

import { ApiError } from '@/api/client'

export function newQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        // Retry network blips and server errors, not 4xx (they won't change).
        retry: (count, err) => count < 2 && !(err instanceof ApiError && err.status >= 400 && err.status < 500),
      },
    },
  })
}
