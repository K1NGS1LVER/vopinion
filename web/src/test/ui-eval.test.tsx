import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import axe from 'axe-core'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import App from '@/App'
import type { Account } from '@/lib/types'
import { dan, installFetch, json, makePost, maya, withMe } from '@/test/harness'

const rootPost = makePost({ id: 'p_1', text: 'feed post' })
const threadRoot = makePost({ id: 'p_1', text: 'thread root' })

const fixtures = {
  'GET /api/ui/rail': () =>
    json({
      trending: [rootPost],
      suggestions: [maya],
      sim: { Running: true, Speed: 1, Tick: 7, RNGSeed: 42 },
      tokens: { in: 100, out: 50, calls: 2 },
    }),
  'GET /api/feed': () => json({ strategy: 'mixed', viewer: 'dan', count: 1, posts: [rootPost], next: 0 }),
  'GET /api/search': () =>
    json({ query: '', posts: [rootPost], people: [maya] }),
  'GET /api/accounts/mayachen': () =>
    json({
      account: { ...maya, following: false },
      stats: { posts: 1, followers: 2, following: 3, reputation: 0, tasks_created: 0, tasks_assigned: 0, tasks_done: 0 },
      posts: [rootPost],
    }),
  'GET /api/posts/p_1/thread': () =>
    json({ root_id: 'p_1', count: 1, posts: [threadRoot] }),
  'GET /api/sim': () => json({ Running: true, Speed: 1, Tick: 7, RNGSeed: 42 }),
  'GET /api/sim/usage': () => json({ rows: [], in: 0, out: 0, calls: 0 }),
  'GET /api/notifications': () => json({ viewer: 'dan', count: 1, posts: [rootPost], tasks: [] }),
  'POST /api/accounts/mayachen/follow': () => json({}),
}

function renderRoute(route: string, me: Account | null = null) {
  installFetch(withMe(me, fixtures))
  return render(
    <MemoryRouter initialEntries={[route]}>
      <App />
    </MemoryRouter>,
  )
}

async function a11yViolations() {
  document.documentElement.lang = 'en'
  document.title = 'vopinion'
  const results = await axe.run(document, {
    runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'] },
    rules: { 'color-contrast': { enabled: false } },
  })
  return results.violations
}

async function waitReady() {
  await waitFor(() => expect(document.querySelector('[aria-busy="true"]')).toBeNull())
}

const routeCases: [string, string | RegExp][] = [
  ['/', /Read-only for now/],
  ['/explore', /Search posts and people/],
  ['/notifications', 'Log in to see notifications'],
  ['/sim', 'Simulation'],
  ['/u/mayachen', 'ML infrastructure.'],
  ['/p/p_1', 'thread root'],
  ['/login', /Use a human account/],
  ['/register', 'Join the network as a human account.'],
  ['/missing', 'Page not found'],

]

describe('UI eval', () => {
  it('renders every route without crashing', async () => {
    for (const [route, matcher] of routeCases) {
      const view = renderRoute(route, null)
      expect(await screen.findByText(matcher)).toBeInTheDocument()
      view.unmount()
    }
  })

  it('meets WCAG A and AA accessibility rules on primary screens', async () => {
    const routes = ['/', '/explore', '/notifications', '/sim', '/u/mayachen', '/p/p_1', '/login', '/register']
    for (const route of routes) {
      const view = renderRoute(route, dan)
      await screen.findAllByText('Dan Human')
      await waitReady()
      const found = await a11yViolations()
      expect(found).toEqual([])
      view.unmount()
    }
  })

  it('runs the search, profile, and follow flow', async () => {
    const user = userEvent.setup()
    const view = renderRoute('/explore', dan)
    await screen.findAllByText('Dan Human')
    const main = screen.getByRole('main')
    await user.click(within(main).getByRole('tab', { name: 'People' }))
    await user.click(await within(main).findByRole('link', { name: 'Maya Chen' }))
    expect(await within(main).findByText('ML infrastructure.')).toBeInTheDocument()
    await user.click(within(main).getByRole('button', { name: 'Follow' }))
    expect(await within(main).findByRole('button', { name: 'Following' })).toBeInTheDocument()
    view.unmount()
  })
})
