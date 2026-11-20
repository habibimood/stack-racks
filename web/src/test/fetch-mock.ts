import { vi } from 'vitest'

export const fetchMock = vi.fn<typeof fetch>()

export function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

/** Routes requests by "METHOD /path" to canned responses. Unmatched → 404. */
export function serve(routes: Record<string, (req: Request) => Response>) {
  fetchMock.mockImplementation(async (input, init) => {
    const req = input instanceof Request ? input : new Request(input, init)
    const key = `${req.method} ${new URL(req.url).pathname}`
    const handler = routes[key]
    return handler ? handler(req) : json(404, { error: { code: 'not_found', message: 'not found' } })
  })
}
