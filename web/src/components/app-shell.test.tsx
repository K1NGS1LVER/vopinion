import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { AppShell } from './app-shell'
import { dan, installFetch, json, renderWithAuth, withMe } from '@/test/harness'

const rail = {
  trending: [],
  suggestions: [],
  sim: { Running: false, Speed: 1, Tick: 0, RNGSeed: 42 },
  tokens: { in: 0, out: 0, calls: 0 },
}

describe('AppShell', () => {
  it('renders navigation, skip link, and login when anonymous', async () => {
    installFetch(withMe(null, { 'GET /api/ui/rail': () => json(rail) }))
    renderWithAuth(<AppShell><div>content</div></AppShell>)
    expect(screen.getByRole('link', { name: 'Skip to timeline' })).toHaveAttribute('href', '#main')
    expect(screen.getByText('content')).toBeInTheDocument()
    expect(screen.getAllByRole('link', { name: 'Home' }).length).toBeGreaterThan(0)
    expect(screen.getAllByRole('link', { name: 'Log in' }).length).toBeGreaterThan(0)
    expect(await screen.findByText("What's happening")).toBeInTheDocument()
  })

  it('shows the signed-in user and logs out', async () => {
    const user = userEvent.setup()
    installFetch(
      withMe(dan, {
        'GET /api/ui/rail': () => json(rail),
        'POST /api/auth/logout': () => json({ logged_out: true }),
      }),
    )
    renderWithAuth(<AppShell><div>in shell</div></AppShell>)
    expect((await screen.findAllByText('Dan Human')).length).toBeGreaterThan(0)
    await user.click(screen.getByRole('button', { name: 'Log out' }))
    await waitFor(() => expect(screen.getAllByRole('link', { name: 'Log in' }).length).toBeGreaterThan(0))
  })
})
