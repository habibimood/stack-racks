import createClient, { type Middleware } from 'openapi-fetch'

import { clearSession, getSession } from '@/auth/session'
import type { components, paths } from './schema'

// Typed client generated from docs/openapi.yaml (`npm run generate:api`).
// Every request goes through it; no hand-written fetch calls (SKILLS.md).

export type Schemas = components['schemas']
type ErrorCode = Schemas['Error']['error']['code']

/** An API error response, safe to show: the server never puts internal
 * details or financial data in messages. */
export class ApiError extends Error {
  readonly status: number
  readonly code: ErrorCode | 'network'

  constructor(status: number, code: ErrorCode | 'network', message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

const LOGIN_PATH = '/api/v1/auth/login'

/** Adds the bearer token, and signs out when the server rejects it. */
export const authMiddleware: Middleware = {
  onRequest({ request }) {
    const s = getSession()
    if (s) request.headers.set('Authorization', `Bearer ${s.token}`)
    return request
  },
  onResponse({ request, response }) {
    // A 401 on login is a wrong password, not an expired session.
    if (response.status === 401 && !new URL(request.url).pathname.startsWith(LOGIN_PATH)) {
      clearSession()
    }
    return response
  },
}

export function createApiClient(fetchImpl?: typeof fetch) {
  const client = createClient<paths>({
    baseUrl: typeof window === 'undefined' ? 'http://localhost' : window.location.origin,
    ...(fetchImpl ? { fetch: fetchImpl } : {}),
  })
  client.use(authMiddleware)
  return client
}

export const api = createApiClient()

interface Result<T> {
  data?: T
  error?: unknown
  response: Response
}

/** Returns the data or throws an ApiError; for TanStack Query. */
export async function unwrap<T>(call: Promise<Result<T>>): Promise<T> {
  let res: Result<T>
  try {
    res = await call
  } catch {
    throw new ApiError(0, 'network', "Can't reach the server. Check that you're connected to Tailscale.")
  }
  if (res.error !== undefined || !res.response.ok) {
    const body = res.error as Partial<Schemas['Error']> | undefined
    throw new ApiError(
      res.response.status,
      body?.error?.code ?? 'internal',
      body?.error?.message ?? `Request failed (${res.response.status})`,
    )
  }
  return res.data as T
}
