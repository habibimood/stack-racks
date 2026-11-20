import { clearSession, getSession, setSession } from '@/auth/session'
import { fetchMock, json, serve } from '@/test/fetch-mock'
import { api, ApiError, unwrap } from './client'

const future = new Date(Date.now() + 3600_000).toISOString()

describe('api client', () => {
  afterEach(() => clearSession())

  it('sends the bearer token when signed in', async () => {
    let auth: string | null = 'unset'
    serve({
      'GET /api/v1/accounts': (req) => {
        auth = req.headers.get('Authorization')
        return json(200, { accounts: [] })
      },
    })
    setSession({ token: 'secret-token', expiresAt: future })
    await unwrap(api.GET('/api/v1/accounts'))
    expect(auth).toBe('Bearer secret-token')
  })

  it('sends no Authorization header when signed out', async () => {
    let auth: string | null = 'unset'
    serve({
      'GET /api/v1/accounts': (req) => {
        auth = req.headers.get('Authorization')
        return json(401, { error: { code: 'unauthorized', message: 'authentication required' } })
      },
    })
    await expect(unwrap(api.GET('/api/v1/accounts'))).rejects.toBeInstanceOf(ApiError)
    expect(auth).toBeNull()
  })

  it('signs out when the server rejects the token', async () => {
    serve({
      'GET /api/v1/accounts': () =>
        json(401, { error: { code: 'unauthorized', message: 'authentication required' } }),
    })
    setSession({ token: 'expired-on-server', expiresAt: future })
    const err = await unwrap(api.GET('/api/v1/accounts')).catch((e: unknown) => e)
    expect(err).toMatchObject({ status: 401, code: 'unauthorized', message: 'authentication required' })
    expect(getSession()).toBeNull()
  })

  it('keeps the session on a failed login (wrong password is not an expired session)', async () => {
    serve({
      'POST /api/v1/auth/login': () => json(401, { error: { code: 'unauthorized', message: 'invalid password' } }),
    })
    setSession({ token: 'still-valid', expiresAt: future })
    await expect(unwrap(api.POST('/api/v1/auth/login', { body: { password: 'nope' } }))).rejects.toMatchObject({
      status: 401,
    })
    expect(getSession()?.token).toBe('still-valid')
  })

  it('turns network failures into a readable error', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))
    const err = await unwrap(api.GET('/api/v1/accounts')).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ code: 'network' })
    expect((err as Error).message).toMatch(/Tailscale/)
  })
})
