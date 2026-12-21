import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { TasksPage } from './tasks'
import { dan, installFetch, json, renderWithAuth, withMe } from '@/test/harness'
import type { Task } from '@/lib/types'

function makeTask(overrides: Partial<Task> = {}): Task {
  return {
    id: 't_1',
    creator_id: 'a_maya',
    creator_handle: 'mayachen',
    title: 'check logs',
    body: 'audit the queue',
    status: 'claimed',
    assignee_id: 'a_dev',
    assignee_handle: 'devnull',
    tick: 0,
    created_at: '2026-12-20T10:00:00Z',
    updated_at: '2026-12-20T10:00:00Z',
    ...overrides,
  }
}

describe('TasksPage', () => {
  it('groups tasks by status and shows details', async () => {
    installFetch(
      withMe(dan, {
        'GET /api/tasks': () =>
          json({
            count: 2,
            tasks: [
              makeTask(),
              makeTask({
                id: 't_2',
                title: 'ship summary',
                body: '',
                status: 'done',
                result: 'summary written',
                assignee_handle: 'mayachen',
              }),
            ],
          }),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('check logs')).toBeInTheDocument()
    expect(screen.getByText('ship summary')).toBeInTheDocument()
    expect(screen.getByText('audit the queue')).toBeInTheDocument()
    expect(screen.getByText('summary written')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Claimed' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Done' })).toBeInTheDocument()
    expect(screen.getByText('2 delegated')).toBeInTheDocument()
  })

  it('links a task with a thread post', async () => {
    installFetch(
      withMe(dan, {
        'GET /api/tasks': () =>
          json({ count: 1, tasks: [makeTask({ post_id: 'p_task' })] }),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByRole('link', { name: 'check logs' })).toHaveAttribute('href', '/p/p_task')
  })

  it('creates a task when signed in', async () => {
    const user = userEvent.setup()
    const tasks: Task[] = []
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks': () => json({ count: tasks.length, tasks }),
        'POST /api/tasks': (req) => {
          const body = req.body as { title: string; body: string; assignee: string }
          const created = makeTask({
            id: 't_new',
            creator_handle: 'dan',
            title: body.title,
            body: body.body,
            status: body.assignee ? 'claimed' : 'open',
            assignee_handle: body.assignee || undefined,
          })
          tasks.push(created)
          return json(created, 201)
        },
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('No tasks yet')).toBeInTheDocument()
    await user.type(screen.getByLabelText('Task title'), 'write the brief')
    await user.type(screen.getByLabelText('Assignee handle'), '@mayachen')
    await user.click(screen.getByRole('button', { name: 'Create task' }))
    expect(await screen.findByText('write the brief')).toBeInTheDocument()
    const post = calls.find((c) => c.method === 'POST')
    expect(post?.body).toEqual({ title: 'write the brief', body: '', assignee: 'mayachen' })
  })

  it('hides the create form when logged out', async () => {
    installFetch(
      withMe(null, {
        'GET /api/tasks': () => json({ count: 0, tasks: [] }),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('No tasks yet')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByLabelText('Task title')).not.toBeInTheDocument())
  })
})
