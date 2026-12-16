import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { NotificationsPage } from './notifications'
import { dan, installFetch, json, makePost, renderWithAuth, withMe } from '@/test/harness'

describe('NotificationsPage', () => {
  it('asks anonymous viewers to log in', async () => {
    installFetch(withMe(null))
    renderWithAuth(<NotificationsPage />)
    expect(await screen.findByText('Log in to see notifications')).toBeInTheDocument()
  })

  it('lists replies for the signed-in viewer', async () => {
    installFetch(
      withMe(dan, {
        'GET /api/notifications': (req) => {
          expect(req.url.searchParams.get('viewer')).toBe('dan')
          return json({ viewer: 'dan', count: 1, posts: [makePost({ id: 'p_n', text: 'reply to you' })] })
        },
      }),
    )
    renderWithAuth(<NotificationsPage />)
    expect(await screen.findByText('reply to you')).toBeInTheDocument()
  })

  it('shows an empty state when there are no notifications', async () => {
    installFetch(
      withMe(dan, { 'GET /api/notifications': () => json({ viewer: 'dan', count: 0, posts: [] }) }),
    )
    renderWithAuth(<NotificationsPage />)
    expect(await screen.findByText('Nothing yet')).toBeInTheDocument()
  })
})
