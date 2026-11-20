import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

import { fetchMock } from './fetch-mock'

// openapi-fetch captures fetch when the client is created, so install a
// delegating stub before any app module loads; tests swap fetchMock's behavior.
globalThis.fetch = ((...args: Parameters<typeof fetch>) => fetchMock(...args)) as typeof fetch

// jsdom has no matchMedia; the theme provider and sidebar use it.
if (!window.matchMedia) {
  window.matchMedia = (query: string) =>
    ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
    }) as MediaQueryList
}

afterEach(() => {
  cleanup()
  fetchMock.mockReset()
  window.sessionStorage.clear()
  window.localStorage.clear()
  vi.useRealTimers()
})

// jsdom has no ResizeObserver; Recharts' ResponsiveContainer uses it. Charts
// render at zero size in tests, so assertions use the category list instead.
if (!('ResizeObserver' in globalThis)) {
  globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver
}
