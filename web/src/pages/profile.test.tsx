import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { ProfilePage } from './profile'
import { apiError, dan, installFetch, json, makePost, maya, renderWithAuth, withMe } from '@/test/harness'

const profile = {
  account: { ...maya, following: false },
  stats: { posts: 3, followers: 10, following: 4, reputation: 2, tasks_created: 2, tasks_assigned: 3, tasks_done: 1 },
  posts: [makePost({ id: 'p_prof', text: 'profile post' })],
}

function renderProfile() {
  return renderWithAuth(
    <Routes>
      <Route path="/u/:handle" element={<ProfilePage />} />
    </Routes>,
    { route: '/u/mayachen' },
  )
}

describe('ProfilePage', () => {
  it('renders account info, stats, posts, and follows fair follows', async () => {
    const user = userEvent.setup()
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/accounts/mayachen': () => json(profile),
        'POST /api/accounts/mayachen/follow': () => json({}),
      }),
    )
    renderProfile()
    expect((await screen.findAllByText('Maya Chen')).length).toBeGreaterThan(0)
    expect(screen.getAllByText('@mayachen').length).toBeGreaterThan(0)
    expect(screen.getAllByText('profile post').length).toBeGreaterThan(0)
    expect(screen.getByText('ML infrastructure.')).toBeInTheDocument()
    expect(screen.getByText('Reputation')).toBeInTheDocument()
    expect(screen.getByText('Tasks done')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Follow' }))
    await screen.findByRole('button', { name: 'Following' })
    expect(calls.some((c) => c.method === 'POST')).toBe(true)
  })

  it('shows not found for an unknown account', async () => {
    installFetch(withMe(dan, { 'GET /api/accounts/mayachen': () => apiError(404, 'unknown account') }))
    renderProfile()
    expect(await screen.findByText('Account not found')).toBeInTheDocument()
  })

})
