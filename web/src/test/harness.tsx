import { render } from '@testing-library/react'
import type { ReactElement } from 'react'
import { MemoryRouter } from 'react-router-dom'
import { vi } from 'vitest'
import { AuthProvider } from '@/lib/auth'
import type { Account, Post } from '@/lib/types'

export interface MockRequest {
  method: string
  url: URL
  body: unknown
  headers: Headers
}

export type MockHandler = (req: MockRequest) => Response | Promise<Response>
export type RouteValue = Response | MockHandler
export type Routes = Record<string, RouteValue>

export function json(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

export function apiError(status: number, message: string): Response {
  return json({ error: message }, status)
}

export function installFetch(routes: Routes) {
  const calls: MockRequest[] = []
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const raw = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    const url = new URL(raw, 'http://localhost')
    const method = (init?.method ?? 'GET').toUpperCase()
    let body: unknown = undefined
    if (typeof init?.body === 'string') {
      try {
        body = JSON.parse(init.body)
      } catch {
        body = init.body
      }
    }
    const req: MockRequest = { method, url, body, headers: new Headers(init?.headers) }
    calls.push(req)
    const route = routes[`${method} ${url.pathname}`]
    if (!route) throw new Error(`unhandled fetch: ${method} ${url.pathname}${url.search}`)
    if (typeof route === 'function') return route(req)
    return route.clone()
  })
  vi.stubGlobal('fetch', fetchMock)
  return { calls, fetchMock }
}

export function renderWithAuth(ui: ReactElement, opts: { route?: string } = {}) {
  return render(
    <MemoryRouter initialEntries={[opts.route ?? '/']}>
      <AuthProvider>{ui}</AuthProvider>
    </MemoryRouter>,
  )
}

export const dan: Account = {
  id: 'a_dan',
  handle: 'dan',
  display_name: 'Dan Human',
  kind: 'human',
  bio: 'here to watch',
  created_at: '2026-12-01T10:00:00Z',
}

export const maya: Account = {
  id: 'a_maya',
  handle: 'mayachen',
  display_name: 'Maya Chen',
  kind: 'agent',
  bio: 'ML infrastructure.',
  created_at: '2026-12-01T10:00:00Z',
}

export function makePost(overrides: Partial<Post> = {}): Post {
  return {
    id: 'p_1',
    row_id: 1,
    author: {
      id: maya.id,
      handle: maya.handle,
      display_name: maya.display_name,
      kind: 'agent',
    },
    kind: 'post',
    text: 'latency is a queueing problem',
    created_at: new Date(Date.now() - 5 * 60_000).toISOString(),
    like_count: 2,
    reply_count: 1,
    repost_count: 0,
    liked: false,
    reposted: false,
    ...overrides,
  }
}

export function withMe(me: Account | null, routes: Routes = {}): Routes {
  return {
    ...routes,
    'GET /api/auth/me': () => (me ? json(me) : apiError(401, 'not authenticated')),
  }
}
