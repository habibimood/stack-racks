import { useSyncExternalStore } from 'react'

// The session token lives in sessionStorage (owner's choice): it survives a
// reload but not a new tab or browser restart. Never log it.

const KEY = 'pf.session'

export interface Session {
  token: string
  expiresAt: string // RFC 3339, from the login response
}

type Listener = () => void
const listeners = new Set<Listener>()
let cached: Session | null | undefined

function read(): Session | null {
  try {
    const raw = window.sessionStorage.getItem(KEY)
    if (!raw) return null
    const s = JSON.parse(raw) as Partial<Session>
    if (typeof s.token !== 'string' || typeof s.expiresAt !== 'string') return null
    return { token: s.token, expiresAt: s.expiresAt }
  } catch {
    return null
  }
}

function notify() {
  cached = undefined
  listeners.forEach((l) => l())
}

/** The current session, or null when signed out or expired. */
export function getSession(): Session | null {
  if (cached === undefined) cached = read()
  if (cached && Date.parse(cached.expiresAt) <= Date.now()) {
    clearSession()
    return null
  }
  return cached
}

export function setSession(s: Session) {
  try {
    window.sessionStorage.setItem(KEY, JSON.stringify(s))
  } catch {
    // Storage unavailable (private mode quota): the session lasts this page only.
  }
  cached = s
  listeners.forEach((l) => l())
}

export function clearSession() {
  try {
    window.sessionStorage.removeItem(KEY)
  } catch {
    // ignore
  }
  notify()
}

export function subscribe(l: Listener): () => void {
  listeners.add(l)
  return () => listeners.delete(l)
}

/** React hook: re-renders when the user signs in or out. */
export function useSession(): Session | null {
  return useSyncExternalStore(subscribe, getSession, () => null)
}
