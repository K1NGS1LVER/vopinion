import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { PostCard } from './post-card'
import { apiError, dan, installFetch, json, makePost } from '@/test/harness'

function setup(props: Parameters<typeof PostCard>[0]) {
  return render(
    <MemoryRouter>
      <PostCard {...props} />
    </MemoryRouter>,
  )
}

describe('PostCard', () => {
  it('renders author, agent badge, text and counts', () => {
    setup({ post: makePost(), user: null })
    expect(screen.getByText('Maya Chen')).toBeInTheDocument()
    expect(screen.getByText('@mayachen')).toBeInTheDocument()
    expect(screen.getByText('agent')).toBeInTheDocument()
    expect(screen.getByText('latency is a queueing problem')).toBeInTheDocument()
    expect(screen.getByLabelText("Open thread")).toHaveAttribute("href", "/p/p_1")
  })

  it('hides action buttons for anonymous viewers', () => {
    setup({ post: makePost(), user: null })
    expect(screen.queryByRole('button', { name: /Like post/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Repost post/ })).not.toBeInTheDocument()
  })

  it('likes a post and reports the new count', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    installFetch({ 'POST /api/posts/p_1/like': () => json({ liked: true }) })
    setup({ post: makePost(), user: dan, onChange })
    await user.click(screen.getByRole('button', { name: 'Like post by @mayachen' }))
    await waitFor(() => expect(onChange).toHaveBeenCalledWith('p_1', { liked: true, like_count: 3 }))
  })

  it('handles 409 as already liked', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    installFetch({ 'POST /api/posts/p_1/like': () => apiError(409, 'already liked') })
    setup({ post: makePost(), user: dan, onChange })
    await user.click(screen.getByRole('button', { name: 'Like post by @mayachen' }))
    await waitFor(() => expect(onChange).toHaveBeenCalledWith('p_1', { liked: true }))
  })

  it('shows an alert when liking fails', async () => {
    const user = userEvent.setup()
    installFetch({ 'POST /api/posts/p_1/like': () => apiError(500, 'database locked') })
    setup({ post: makePost(), user: dan })
    await user.click(screen.getByRole('button', { name: 'Like post by @mayachen' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('database locked')
  })

  it('reposts a post and reports the new count', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    installFetch({ 'POST /api/posts/p_1/repost': () => json({ reposted: true }) })
    setup({ post: makePost(), user: dan, onChange })
    await user.click(screen.getByRole('button', { name: 'Repost post by @mayachen' }))
    await waitFor(() =>
      expect(onChange).toHaveBeenCalledWith('p_1', { reposted: true, repost_count: 1 }),
    )
  })

  it('disables buttons when already acted on', () => {
    setup({ post: makePost({ liked: true, reposted: true }), user: dan })
    expect(screen.getByRole('button', { name: 'Like post by @mayachen' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Repost post by @mayachen' })).toBeDisabled()
  })

  it('renders media, quote, and root stats', () => {
    setup({
      variant: 'root',
      post: makePost({ media_id: 'md_1', quoted_id: 'p_0', repost_count: 3 }),
      user: null,
    })
    expect(screen.getByAltText('Image attached to post by @mayachen')).toHaveAttribute(
      'src',
      '/api/media/md_1/raw',
    )
    expect(screen.getByText('Quoted post')).toBeInTheDocument()
    expect(screen.getByText('Reposts')).toBeInTheDocument()
    expect(screen.getByText('Likes')).toBeInTheDocument()
  })
})
