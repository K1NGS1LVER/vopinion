import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { Rail } from './rail'
import { apiError, dan, installFetch, json, makePost, maya, renderWithAuth, withMe } from '@/test/harness'

describe('Rail', () => {
  it('renders sections and theme links', async () => {
    document.documentElement.dataset.theme = 'dim'
    const data = {
      trending: [makePost({ text: 'trend text' })],
      suggestions: [maya],
      sim: { Running: true, Speed: 1, Tick: 58, RNGSeed: 42 },
      tokens: { in: 1200, out: 400, calls: 3 },
    }
    installFetch(withMe(dan, { 'GET /api/ui/rail': () => json(data) }))
    renderWithAuth(<Rail />, { route: '/explore?q=backend' })
    expect(await screen.findByText('trend text')).toBeInTheDocument()
    expect(screen.getByText("What's happening")).toBeInTheDocument()
    expect(screen.getByText('Who to follow')).toBeInTheDocument()
    expect(screen.getByText('Maya Chen')).toBeInTheDocument()
    expect(screen.getByText('running')).toBeInTheDocument()
    expect(screen.getByText('tick 58')).toBeInTheDocument()
    expect(screen.getByText(/tokens today 1.2K in/)).toBeInTheDocument()
    const light = screen.getByRole('link', { name: 'Light' })
    expect(light).toHaveAttribute('href', '/theme?set=light&next=%2Fexplore%3Fq%3Dbackend')
    expect(screen.getByRole('link', { name: 'Dim' })).toHaveAttribute('aria-current', 'true')
  })

  it('follows a suggestion and removes it', async () => {
    const user = userEvent.setup()
    const data = {
      trending: [],
      suggestions: [maya],
      sim: { Running: false, Speed: 1, Tick: 1, RNGSeed: 42 },
      tokens: { in: 0, out: 0, calls: 0 },
    }
    installFetch(
      withMe(dan, {
        'GET /api/ui/rail': () => json(data),
        'POST /api/accounts/mayachen/follow': () => json({}),
      }),
    )
    renderWithAuth(<Rail />, { route: '/' })
    await screen.findByText('Maya Chen')
    await user.click(screen.getByRole('button', { name: 'Follow' }))
    await waitFor(() => expect(screen.getByText('You follow everyone.')).toBeInTheDocument())
  })

  it('shows an error panel and retries', async () => {
    const user = userEvent.setup()
    let calls = 0
    const data = {
      trending: [],
      suggestions: [],
      sim: { Running: false, Speed: 1, Tick: 1, RNGSeed: 42 },
      tokens: { in: 0, out: 0, calls: 0 },
    }
    installFetch(withMe(dan, { 'GET /api/ui/rail': () => (++calls === 1 ? apiError(500, 'down') : json(data)) }))
    renderWithAuth(<Rail />)
    expect(await screen.findByText('Sidebar unavailable.')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText("What's happening")).toBeInTheDocument()
  })
})
