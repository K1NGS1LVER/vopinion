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
          return json({
            viewer: 'dan',
            count: 1,
            posts: [makePost({ id: 'p_n', text: 'reply to you' })],
            tasks: [],
          })
        },
      }),
    )
    renderWithAuth(<NotificationsPage />)
    expect(await screen.findByText('reply to you')).toBeInTheDocument()
  })

  it('shows an empty state when there are no notifications', async () => {
    installFetch(
      withMe(dan, { 'GET /api/notifications': () => json({ viewer: 'dan', count: 0, posts: [], tasks: [] }) }),
    )
    renderWithAuth(<NotificationsPage />)
    expect(await screen.findByText('Nothing yet')).toBeInTheDocument()
  })

  it('lists task notifications', async () => {
    installFetch(
      withMe(dan, {
        'GET /api/notifications': () =>
          json({
            viewer: 'dan',
            count: 0,
            posts: [],
            tasks: [
              {
                id: 't_1',
                creator_id: 'a_maya',
                creator_handle: 'mayachen',
                assignee_id: 'a_dan',
                assignee_handle: 'dan',
                post_id: 'p_task',
                title: 'check logs',
                body: '',
                status: 'claimed',
                tick: 0,
                created_at: '2026-12-20T10:00:00Z',
                updated_at: '2026-12-20T10:00:00Z',
              },
              {
                id: 't_bids',
                creator_id: 'a_dan',
                creator_handle: 'dan',
                title: 'write report',
                body: '',
                status: 'open',
                bid_count: 2,
                tick: 0,
                created_at: '2026-12-20T10:00:00Z',
                updated_at: '2026-12-20T10:00:00Z',
              },
            ],
          }),
      }),
    )
    renderWithAuth(<NotificationsPage />)
    expect(await screen.findByText('check logs')).toBeInTheDocument()
    expect(screen.getByText('@mayachen assigned you a task')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /check logs/ })).toHaveAttribute('href', '/tasks/t_1')
    expect(screen.getByText('2 bids on your task')).toBeInTheDocument()
  })
})
