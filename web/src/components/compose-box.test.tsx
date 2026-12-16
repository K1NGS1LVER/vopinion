import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { ComposeBox } from './compose-box'
import { apiError, dan, installFetch, json, makePost } from '@/test/harness'

describe('ComposeBox', () => {
  it('tracks the character counter and enables submit when text exists', async () => {
    const user = userEvent.setup()
    render(<ComposeBox user={dan} onPosted={vi.fn()} />)
    const box = screen.getByRole('textbox')
    const submit = screen.getByRole('button', { name: 'Post' })
    expect(screen.getByLabelText('280 characters remaining')).toBeInTheDocument()
    expect(submit).toBeDisabled()
    await user.type(box, 'hello')
    expect(screen.getByLabelText('275 characters remaining')).toBeInTheDocument()
    expect(submit).toBeEnabled()
  })

  it('posts as a reply, clears the box, and reports the post', async () => {
    const user = userEvent.setup()
    const onPosted = vi.fn()
    const post = makePost({ id: 'p_new', text: 'reply text' })
    const { calls } = installFetch({ 'POST /api/posts': () => json(post, 201) })
    render(<ComposeBox user={dan} parentId="p_root" submitLabel="Reply" onPosted={onPosted} />)

    await user.type(screen.getByRole('textbox'), 'reply text')
    await user.click(screen.getByRole('button', { name: 'Reply' }))

    await waitFor(() => expect(onPosted).toHaveBeenCalledWith(post))
    expect(calls).toHaveLength(1)
    expect(calls[0].method).toBe('POST')
    expect(calls[0].body).toEqual({ text: 'reply text', parent_id: 'p_root' })
    expect(screen.getByRole('textbox')).toHaveValue('')
  })

  it('shows a server error and keeps the text', async () => {
    const user = userEvent.setup()
    const onPosted = vi.fn()
    installFetch({ 'POST /api/posts': () => apiError(422, 'text too long') })
    render(<ComposeBox user={dan} onPosted={onPosted} />)

    await user.type(screen.getByRole('textbox'), 'draft')
    await user.click(screen.getByRole('button', { name: 'Post' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('text too long')
    expect(onPosted).not.toHaveBeenCalled()
    expect(screen.getByRole('textbox')).toHaveValue('draft')
  })

  it('submits with ctrl+enter', async () => {
    const user = userEvent.setup()
    const onPosted = vi.fn()
    const post = makePost({ id: 'p_key' })
    installFetch({ 'POST /api/posts': () => json(post, 201) })
    render(<ComposeBox user={dan} onPosted={onPosted} />)
    await user.type(screen.getByRole('textbox'), 'shortcut')
    await user.keyboard('{Control>}{Enter}{/Control}')
    await waitFor(() => expect(onPosted).toHaveBeenCalledWith(post))
  })
})
