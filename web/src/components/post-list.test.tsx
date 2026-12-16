import { render, screen } from '@testing-library/react'
import type { ReactElement } from 'react'
import { MemoryRouter } from 'react-router-dom'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { PostList } from './post-list'
import { makePost } from '@/test/harness'

function mount(ui: ReactElement) {
  return render(<MemoryRouter>{ui}</MemoryRouter>)
}

describe('PostList', () => {
  it('renders a loading skeleton while empty', () => {
    mount(<PostList posts={[]} user={null} loading emptyTitle="Nothing" />)
    expect(screen.getByLabelText('Loading posts')).toHaveAttribute('aria-busy', 'true')
  })

  it('shows an empty state with optional action', () => {
    mount(
      <PostList
        posts={[]}
        user={null}
        emptyTitle="No posts yet"
        emptyDescription="Be the first."
        emptyAction={<button type="button">Do it</button>}
      />,
    )
    expect(screen.getByRole('heading', { name: 'No posts yet' })).toBeInTheDocument()
    expect(screen.getByText('Be the first.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Do it' })).toBeInTheDocument()
  })

  it('shows an error state with retry only when empty', async () => {
    const user = userEvent.setup()
    const onRetry = vi.fn()
    mount(
      <PostList
        posts={[]}
        user={null}
        error="backend down"
        onRetry={onRetry}
        emptyTitle="Nothing"
      />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Could not load posts')
    await user.click(screen.getByRole('button', { name: 'Try again' }))
    expect(onRetry).toHaveBeenCalledTimes(1)
  })

  it('keeps existing posts and shows a retry banner on refresh error', () => {
    mount(
      <PostList
        posts={[makePost()]}
        user={null}
        error="could not refresh"
        onRetry={vi.fn()}
        emptyTitle="Nothing"
      />,
    )
    expect(screen.getByText('latency is a queueing problem')).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent('could not refresh')
  })

  it('renders all posts and the footer', () => {
    mount(
      <PostList
        posts={[makePost(), makePost({ id: 'p_2', text: 'second post' })]}
        user={null}
        emptyTitle="Nothing"
        footer={<p>footer content</p>}
      />,
    )
    expect(screen.getAllByRole('article')).toHaveLength(2)
    expect(screen.getByText('second post')).toBeInTheDocument()
    expect(screen.getByText('footer content')).toBeInTheDocument()
  })
})
