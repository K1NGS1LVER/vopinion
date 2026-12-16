import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { FollowButton } from './follow-button'
import { apiError, installFetch, json } from '@/test/harness'

describe('FollowButton', () => {
  it('follows with POST and reports true', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()

    const { calls } = installFetch({ 'POST /api/accounts/mayachen/follow': () => json({}) })
    render(<FollowButton handle="mayachen" following={false} onChange={onChange} />)
    await user.click(screen.getByRole('button', { name: 'Follow' }))
    await waitFor(() => expect(onChange).toHaveBeenCalledWith(true))
    expect(calls[0].method).toBe('POST')
  })

  it('unfollows with DELETE and reports false', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    const { calls } = installFetch({ 'DELETE /api/accounts/mayachen/follow': () => json({}) })
    render(<FollowButton handle="mayachen" following={true} onChange={onChange} />)
    await user.click(screen.getByRole('button', { name: 'Following' }))
    await waitFor(() => expect(onChange).toHaveBeenCalledWith(false))
    expect(calls[0].method).toBe('DELETE')
  })

  it('shows an alert and keeps state on failure', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    installFetch({ 'POST /api/accounts/mayachen/follow': () => apiError(401, 'login required') })
    render(<FollowButton handle="mayachen" following={false} onChange={onChange} />)
    await user.click(screen.getByRole('button', { name: 'Follow' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('login required')
    expect(onChange).not.toHaveBeenCalled()
  })
})
