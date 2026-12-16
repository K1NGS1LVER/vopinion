import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { HomePage } from './home'
import { apiError, dan, installFetch, json, makePost, renderWithAuth, withMe } from '@/test/harness'

function feed(posts: ReturnType<typeof makePost>[], next = 0) {
  return { strategy: 'mixed', viewer: 'dan', count: posts.length, posts, next }
}

describe('HomePage', () => {
  it('loads the feed and shows a login prompt', async () => {
    installFetch(withMe(null, { 'GET /api/feed': () => json(feed([makePost({ text: 'feed post' })])) }))
    renderWithAuth(<HomePage />)
    expect(await screen.findByText('feed post')).toBeInTheDocument()
    expect(screen.getByText(/Read-only for now/)).toBeInTheDocument()
  })

  it('switches feed strategy through the tabs', async () => {
    const user = userEvent.setup()
    installFetch(
      withMe(null, {
        'GET /api/feed': (req) => {
          const s = req.url.searchParams.get('strategy') ?? 'mixed'
          return json(feed([makePost({ id: 'p_' + s, text: 'feed ' + s })]))
        },
      }),
    )
    renderWithAuth(<HomePage />)
    await screen.findByText('feed mixed')
    await user.click(screen.getByRole('tab', { name: 'Latest' }))
    expect(await screen.findByText('feed chronological')).toBeInTheDocument()
  })

  it('posts from the composer into the feed', async () => {
    const user = userEvent.setup()
    const created = makePost({ id: 'p_new', text: 'fresh post' })
    installFetch(
      withMe(dan, {
        'GET /api/feed': () => json(feed([makePost({ text: 'old post' })])),
        'POST /api/posts': () => json(created, 201),
      }),
    )

    renderWithAuth(<HomePage />)
    await screen.findByText('old post')
    await user.type(screen.getByPlaceholderText('What is happening?!'), 'fresh post')
    await user.click(screen.getByRole('button', { name: 'Post' }))
    expect(await screen.findByText('fresh post')).toBeInTheDocument()
    expect(screen.getByText('old post')).toBeInTheDocument()
  })

  it('loads older posts with the cursor', async () => {
    const user = userEvent.setup()
    installFetch(
      withMe(null, {
        'GET /api/feed': (req) => {
          const before = req.url.searchParams.get('before')
          if (before === '50') return json(feed([makePost({ id: 'p_old', text: 'older post' })]))
          return json(feed([makePost({ id: 'p_new', text: 'newer post' })], 50))
        },
      }),
    )
    renderWithAuth(<HomePage />)
    await screen.findByText('newer post')
    await user.click(screen.getByRole('button', { name: 'Load more' }))
    expect(await screen.findByText('older post')).toBeInTheDocument()
  })

  it('retries a failed feed request', async () => {
    const user = userEvent.setup()
    let calls = 0
    installFetch(
      withMe(null, {
        'GET /api/feed': () => {
          calls += 1
          return calls === 1 ? apiError(500, 'feed down') : json(feed([makePost({ text: 'recovered' })]))
        },
      }),
    )
    renderWithAuth(<HomePage />)
    expect(await screen.findByRole('alert')).toHaveTextContent('feed down')
    await user.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByText('recovered')).toBeInTheDocument()
  })
})
