import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

import { fetchMock } from './fetch-mock'

// Lazy routes (e.g. Reports) can take over a second to transform on a cold
// first run; give findBy* queries room so that does not flake.
configure({ asyncUtilTimeout: 5000 })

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

// jsdom lacks pointer capture and scrollIntoView; Radix Select calls them.
if (!Element.prototype.hasPointerCapture) {
  Element.prototype.hasPointerCapture = () => false
  Element.prototype.setPointerCapture = () => {}
  Element.prototype.releasePointerCapture = () => {}
}
if (!Element.prototype.scrollIntoView) Element.prototype.scrollIntoView = () => {}
