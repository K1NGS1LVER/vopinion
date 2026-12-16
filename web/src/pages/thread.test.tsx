import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { ThreadPage } from './thread'
import { apiError, dan, installFetch, json, makePost, renderWithAuth, withMe } from '@/test/harness'

const root = makePost({ id: 'p_root', text: 'root post' })
const reply = makePost({ id: 'p_reply', kind: 'reply', parent_id: 'p_root', text: 'reply post' })

function page() {
  return (

    <Routes>
      <Route path="/p/:id" element={<ThreadPage />} />
    </Routes>
  )
}
describe('ThreadPage', () => {
  it('renders the root post and replies', async () => {
    installFetch(withMe(dan, {
      'GET /api/posts/p_root/thread': () => json({ root_id: 'p_root', count: 2, posts: [root, reply] }),
    }))
    renderWithAuth(page(), { route: '/p/p_root' })
    expect((await screen.findAllByText('root post')).length).toBeGreaterThan(0)
    expect(screen.getAllByText('reply post').length).toBeGreaterThan(0)
    expect(screen.getByPlaceholderText('Reply to @mayachen')).toBeInTheDocument()
  })

  it('posts a reply and reloads the thread', async () => {
    const user = userEvent.setup()
    let posted = false
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/posts/p_root/thread': () => json({
          root_id: 'p_root',
          count: posted ? 3 : 2,
          posts: posted ? [root, reply, makePost({ id: 'p_new', text: 'new reply' })] : [root, reply],
        }),
        'POST /api/posts': () => {
          posted = true
          return json(makePost({ id: 'p_new', text: 'new reply' }), 201)
        },
      }),
    )
    renderWithAuth(page(), { route: '/p/p_root' })
    await screen.findAllByText('root post')
    await user.type(screen.getByPlaceholderText('Reply to @mayachen'), 'new reply')
    await user.click(screen.getByRole('button', { name: 'Reply' }))
    expect(await screen.findByText('new reply')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(true)
  })

  it('shows not found for a missing thread', async () => {
    installFetch(withMe(dan, { 'GET /api/posts/p_root/thread': () => apiError(404, 'no post') }))
    renderWithAuth(page(), { route: '/p/p_root' })
    expect(await screen.findByText('Post not found')).toBeInTheDocument()
  })
})
