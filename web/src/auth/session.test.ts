import { clearSession, getSession, setSession, subscribe } from './session'

const future = new Date(Date.now() + 3600_000).toISOString()

describe('session', () => {
  afterEach(() => clearSession())

  it('stores the session in sessionStorage, not localStorage', () => {
    setSession({ token: 'tok', expiresAt: future })
    expect(getSession()).toEqual({ token: 'tok', expiresAt: future })
    expect(window.sessionStorage.getItem('pf.session')).toContain('tok')
    expect(JSON.stringify({ ...window.localStorage })).not.toContain('tok')
  })

  it('clears and notifies subscribers', () => {
    const seen: (string | undefined)[] = []
    const unsubscribe = subscribe(() => seen.push(getSession()?.token))
    setSession({ token: 'a', expiresAt: future })
    clearSession()
    unsubscribe()
    setSession({ token: 'b', expiresAt: future })
    expect(seen).toEqual(['a', undefined])
    expect(window.sessionStorage.getItem('pf.session')).toContain('b')
  })

  it('treats an expired session as signed out', () => {
    setSession({ token: 'old', expiresAt: new Date(Date.now() - 1000).toISOString() })
    expect(getSession()).toBeNull()
    expect(window.sessionStorage.getItem('pf.session')).toBeNull()
  })

  it('ignores malformed stored data', () => {
    clearSession()
    window.sessionStorage.setItem('pf.session', '{not json')
    expect(getSession()).toBeNull()
    clearSession()
    window.sessionStorage.setItem('pf.session', JSON.stringify({ token: 42 }))
    expect(getSession()).toBeNull()
  })
})
