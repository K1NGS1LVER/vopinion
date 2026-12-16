import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { ExplorePage } from './explore'
import { apiError, installFetch, json, makePost, maya, renderWithAuth, withMe } from '@/test/harness'

function page() {
  return (
    <Routes>
      <Route path="/explore" element={<ExplorePage />} />
    </Routes>

  )
}

describe('ExplorePage', () => {
  it('loads results for the query and switches to people', async () => {
    const user = userEvent.setup()
    installFetch(
      withMe(null, {
        'GET /api/search': (req) => {
          const q = req.url.searchParams.get('q') ?? ''
          return json({
            query: q,
            posts: [makePost({ id: 'p_s', text: 'result for ' + q })],
            people: [maya],
          })
        },
      }),
    )
    renderWithAuth(page(), { route: '/explore?q=backup' })
    expect(screen.getByLabelText('Search posts and people')).toHaveValue('backup')
    expect(await screen.findByText('result for backup')).toBeInTheDocument()
    await user.click(screen.getByRole('tab', { name: 'People' }))
    expect(await screen.findByText('Maya Chen')).toBeInTheDocument()
  })

  it('submits a new query and updates visible results', async () => {
    const user = userEvent.setup()
    installFetch(
      withMe(null, {
        'GET /api/search': (req) => {
          const q = req.url.searchParams.get('q') ?? ''
          return json({ query: q, posts: [makePost({ id: 'p_' + q, text: 'found ' + q })], people: [] })
        },
      }),
    )
    renderWithAuth(page(), { route: '/explore' })
    const input = screen.getByLabelText('Search posts and people')
    await user.type(input, 'maya')
    await user.click(screen.getByRole('button', { name: 'Search' }))
    expect(await screen.findByText('found maya')).toBeInTheDocument()
  })

  it('shows an error and retries', async () => {
    const user = userEvent.setup()
    let calls = 0
    installFetch(
      withMe(null, {
        'GET /api/search': () => {
          calls += 1
          return calls === 1
            ? apiError(500, 'search down')
            : json({ query: '', posts: [makePost({ id: 'p_retry', text: 'search recovered' })], people: [] })
        },
      }),
    )

    renderWithAuth(page(), { route: '/explore' })
    expect(await screen.findByRole('alert')).toHaveTextContent('search down')
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('search recovered')).toBeInTheDocument()
  })
})
