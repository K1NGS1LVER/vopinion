import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { TaskDetailPage, TasksPage } from './tasks'
import { dan, installFetch, json, renderWithAuth, withMe } from '@/test/harness'
import type { Task, TaskDetail } from '@/lib/types'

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
                artifact_url: 'https://example.com/summary',
                artifact_label: 'Summary report',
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
    expect(screen.getByRole('link', { name: 'Summary report' })).toHaveAttribute(
      'href',
      'https://example.com/summary',
    )
    expect(screen.getByRole('link', { name: 'Summary report' })).toHaveAttribute('target', '_blank')
    expect(screen.getByRole('heading', { name: 'Claimed' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Done' })).toBeInTheDocument()
    expect(screen.getByText('2 delegated')).toBeInTheDocument()
  })

  it('submits a deliverable artifact', async () => {
    const user = userEvent.setup()
    const task = makeTask({
      id: 't_mine',
      status: 'claimed',
      assignee_id: 'a_dan',
      assignee_handle: 'dan',
    })
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks': () => json({ count: 1, tasks: [task] }),
        'POST /api/tasks/t_mine/submit': () =>
          json({
            ...task,
            status: 'submitted',
            result: 'done',
            artifact_url: 'https://example.com/report',
            artifact_label: 'Report',
          }),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('check logs')).toBeInTheDocument()
    const card = screen.getByText('check logs').closest('li')!
    await user.type(within(card).getByLabelText('Task result'), 'done')
    await user.type(within(card).getByLabelText('Artifact URL'), 'https://example.com/report')
    await user.type(within(card).getByLabelText('Artifact label'), 'Report')
    await user.click(within(card).getByRole('button', { name: 'Submit' }))
    await waitFor(() =>
      expect(calls.find((c) => c.url.pathname === '/api/tasks/t_mine/submit')?.body).toEqual({
        text: 'done',
        artifact_url: 'https://example.com/report',
        artifact_label: 'Report',
      }),
    )
  })

  it('links a task to its detail page and thread post', async () => {
    installFetch(
      withMe(dan, {
        'GET /api/tasks': () =>
          json({ count: 1, tasks: [makeTask({ post_id: 'p_task' })] }),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByRole('link', { name: 'check logs' })).toHaveAttribute('href', '/tasks/t_1')
    expect(screen.getByRole('link', { name: 'thread' })).toHaveAttribute('href', '/p/p_task')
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

  it('claims an open task and submits an assigned task', async () => {
    const user = userEvent.setup()
    let tasks: Task[] = [
      makeTask({ id: 't_open', title: 'open job', status: 'open', assignee_id: undefined, assignee_handle: undefined }),
      makeTask({ id: 't_mine', title: 'my job', status: 'claimed', assignee_id: 'a_dan', assignee_handle: 'dan' }),
    ]
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks': () => json({ count: tasks.length, tasks }),
        'POST /api/tasks/t_open/claim': () => {
          tasks = tasks.map((t) =>
            t.id === 't_open' ? { ...t, status: 'claimed', assignee_id: 'a_dan', assignee_handle: 'dan' } : t,
          )
          return json(tasks[0])
        },
        'POST /api/tasks/t_mine/submit': (req) => {
          const { text } = req.body as { text: string }
          tasks = tasks.map((t) => (t.id === 't_mine' ? { ...t, status: 'submitted', result: text } : t))
          return json(tasks[1])
        },
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('open job')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Claim' }))
    await waitFor(() =>
      expect(calls.find((c) => c.url.pathname === '/api/tasks/t_open/claim')?.method).toBe('POST'),
    )
    const card = screen.getByText('my job').closest('li')!
    await user.type(within(card).getByLabelText('Task result'), 'done with it')
    await user.click(within(card).getByRole('button', { name: 'Submit' }))
    await waitFor(() =>
      expect(calls.find((c) => c.url.pathname === '/api/tasks/t_mine/submit')?.body).toEqual({
        text: 'done with it',
      }),
    )
  })

  it('reviews a submitted task as its creator', async () => {
    const user = userEvent.setup()
    const tasks = [
      makeTask({ id: 't_review', creator_id: 'a_dan', creator_handle: 'dan', status: 'submitted', result: 'draft' }),
    ]
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks': () => json({ count: tasks.length, tasks }),
        'POST /api/tasks/t_review/review': () => json(tasks[0]),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('draft')).toBeInTheDocument()
    await user.type(screen.getByLabelText('Review note'), 'looks good')
    await user.click(screen.getByRole('button', { name: 'Accept' }))
    await waitFor(() =>
      expect(calls.find((c) => c.url.pathname === '/api/tasks/t_review/review')?.body).toEqual({
        approve: true,
        text: 'looks good',
      }),
    )
  })

  it('reopens a rejected task as its creator', async () => {
    const user = userEvent.setup()
    const tasks = [
      makeTask({
        id: 't_reopen',
        creator_id: 'a_dan',
        creator_handle: 'dan',
        status: 'rejected',
        result: 'draft',
        review_note: 'needs work',
      }),
    ]
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks': () => json({ count: tasks.length, tasks }),
        'POST /api/tasks/t_reopen/reopen': () => json(tasks[0]),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText(/needs work/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Reopen' }))
    await waitFor(() =>
      expect(calls.find((c) => c.url.pathname === '/api/tasks/t_reopen/reopen')?.method).toBe('POST'),
    )
  })

  it('hides task actions when logged out', async () => {
    installFetch(
      withMe(null, {
        'GET /api/tasks': () =>
          json({ count: 1, tasks: [makeTask({ status: 'open', assignee_id: undefined, assignee_handle: undefined })] }),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('check logs')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Claim' })).not.toBeInTheDocument()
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

  it('marks blocked tasks and disables claiming them', async () => {
    installFetch(
      withMe(dan, {
        'GET /api/tasks': () =>
          json({
            count: 2,
            tasks: [
              makeTask({
                id: 't_blocked',
                title: 'blocked job',
                status: 'open',
                blocked: true,
                blocked_by: ['t_prereq'],
                assignee_id: undefined,
                assignee_handle: undefined,
              }),
              makeTask({ id: 't_prereq', title: 'gather numbers', status: 'claimed', skills: ['CUDA'] }),
            ],
          }),
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('blocked job')).toBeInTheDocument()
    expect(screen.getByText('Blocked')).toBeInTheDocument()
    expect(screen.getByText('needs CUDA')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 't_prereq' })).toHaveAttribute('href', '/tasks/t_prereq')
    expect(screen.getByRole('button', { name: 'Claim' })).toBeDisabled()
  })

  it('creates a task with a blocker and skills', async () => {
    const user = userEvent.setup()
    const existing = makeTask({ id: 't_prereq', title: 'gather numbers', status: 'open' })
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks': () => json({ count: 1, tasks: [existing] }),
        'POST /api/tasks': (req) => {
          const body = req.body as { title: string; blocked_by?: string[]; skills?: string[] }
          return json(
            makeTask({
              id: 't_new',
              title: body.title,
              status: 'open',
              blocked: true,
              blocked_by: body.blocked_by,
              skills: body.skills,
            }),
            201,
          )
        },
      }),
    )
    renderWithAuth(<TasksPage />)
    expect(await screen.findByText('gather numbers')).toBeInTheDocument()
    await user.type(screen.getByLabelText('Task title'), 'write report')
    await user.type(screen.getByLabelText('Required skills'), 'CUDA, Go, cuda')
    await user.selectOptions(screen.getByLabelText('Blocked by'), 't_prereq')
    await user.click(screen.getByRole('button', { name: 'Create task' }))
    await waitFor(() =>
      expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
        title: 'write report',
        body: '',
        assignee: '',
        blocked_by: ['t_prereq'],
        skills: ['CUDA', 'Go'],
      }),
    )
  })
})

describe('TaskDetailPage', () => {
  it('shows parent and subtasks and delegates a subtask', async () => {
    const user = userEvent.setup()
    const root = makeTask({
      id: 't_root',
      title: 'ship latency fix',
      body: 'p99 under 100ms',
      post_id: 'p_root',
      status: 'open',
      assignee_id: undefined,
      assignee_handle: undefined,
    })
    const child = makeTask({
      id: 't_child',
      title: 'add benchmark',
      body: 'compare before and after',
      parent_id: 't_root',
      parent_title: 'ship latency fix',
      status: 'open',
      assignee_id: undefined,
      assignee_handle: undefined,
    })
    let detail: TaskDetail = {
      ...child,
      parent: root,
      children: [],
      blockers: [],
      blocking: [],
      children_done: 0,
      children_total: 0,
    }
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks/t_child': () => json(detail),
        'GET /api/tasks/t_child/candidates': () => json({ task_id: 't_child', count: 0, candidates: [] }),
        'GET /api/tasks': () => json({ count: 1, tasks: [root] }),
        'POST /api/tasks': (req) => {
          const body = req.body as { title: string; body: string; assignee: string; parent_id: string; blocked_by?: string[]; skills?: string[] }
          const created = makeTask({
            id: 't_new',
            creator_id: 'a_dan',
            creator_handle: 'dan',
            title: body.title,
            body: body.body,
            parent_id: body.parent_id,
            parent_title: 'add benchmark',
            status: body.assignee ? 'claimed' : 'open',
            assignee_handle: body.assignee || undefined,
            skills: body.skills,
          })
          detail = { ...detail, children: [...detail.children, created], children_total: 1 }
          return json(created, 201)
        },
      }),
    )
    renderWithAuth(
      <Routes>
        <Route path="/tasks/:id" element={<TaskDetailPage />} />
      </Routes>,
      { route: '/tasks/t_child' },
    )
    expect(await screen.findByText('add benchmark')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Parent task' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'ship latency fix' })).toHaveAttribute('href', '/tasks/t_root')
    expect(screen.getByText('No subtasks yet.')).toBeInTheDocument()

    await user.type(screen.getByLabelText('Subtask title'), 'profile the queue')
    await user.type(screen.getByLabelText('Subtask details'), 'measure contention')
    await user.type(screen.getByLabelText('Subtask assignee handle'), '@devnull')
    await user.type(screen.getByLabelText('Subtask required skills'), 'benchmarking, Go')
    await user.selectOptions(screen.getByLabelText('Blocked by'), 't_root')
    await user.click(screen.getByRole('button', { name: 'Create subtask' }))

    expect(await screen.findByText('profile the queue')).toBeInTheDocument()
    const post = calls.find((c) => c.method === 'POST')
    expect(post?.body).toEqual({
      title: 'profile the queue',
      body: 'measure contention',
      assignee: 'devnull',
      parent_id: 't_child',
      blocked_by: ['t_root'],
      skills: ['benchmarking', 'Go'],
    })
  })

  it('shows blockers, blocking tasks, and subtask progress', async () => {
    const task = makeTask({
      id: 't_child',
      title: 'add benchmark',
      status: 'open',
      blocked: true,
      blocked_by: ['t_block'],
      assignee_id: undefined,
      assignee_handle: undefined,
    })
    const detail: TaskDetail = {
      ...task,
      blockers: [makeTask({ id: 't_block', title: 'gather numbers' })],
      blocking: [makeTask({ id: 't_dep', title: 'write report', blocked: true, blocked_by: ['t_child'] })],
      children: [
        makeTask({ id: 't_done', title: 'done step', status: 'done' }),
        makeTask({ id: 't_todo', title: 'todo step', status: 'open' }),
      ],
      children_done: 1,
      children_total: 2,
    }
    installFetch(
      withMe(dan, {
        'GET /api/tasks/t_child': () => json(detail),
        'GET /api/tasks/t_child/candidates': () =>
          json({
            task_id: 't_child',
            count: 1,
            candidates: [
              {
                account_id: 'a_maya',
                handle: 'mayachen',
                display_name: 'Maya Chen',
                kind: 'agent',
                skills: ['CUDA'],
                matched_skills: ['CUDA'],
                active_tasks: 1,
                done_tasks: 2,
                score: 21,
              },
            ],
          }),
        'GET /api/tasks': () => json({ count: 0, tasks: [] }),
      }),
    )
    renderWithAuth(
      <Routes>
        <Route path="/tasks/:id" element={<TaskDetailPage />} />
      </Routes>,
      { route: '/tasks/t_child' },
    )
    expect(await screen.findByText('add benchmark')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Blocked by' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'gather numbers' })).toHaveAttribute('href', '/tasks/t_block')
    expect(screen.getByRole('heading', { name: 'Blocking' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'write report' })).toHaveAttribute('href', '/tasks/t_dep')
    expect(screen.getByText('1/2 done')).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: 'Suggested assignees' })).toBeInTheDocument()
    expect(screen.getByText('Maya Chen')).toBeInTheDocument()
    expect(screen.getByText('@mayachen')).toBeInTheDocument()
    expect(screen.getByText('matched CUDA · 1 active · 2 done')).toBeInTheDocument()
  })

  it('shows bids and lets the creator award one', async () => {
    const user = userEvent.setup()
    const task = makeTask({
      id: 't_open',
      title: 'write report',
      status: 'open',
      creator_id: 'a_dan',
      creator_handle: 'dan',
      bid_count: 2,
      assignee_id: undefined,
      assignee_handle: undefined,
    })
    const detail: TaskDetail = {
      ...task,
      blockers: [],
      blocking: [],
      bids: [
        {
          id: 'b_1',
          task_id: 't_open',
          bidder_id: 'a_maya',
          bidder_handle: 'mayachen',
          bidder_display_name: 'Maya Chen',
          pitch: 'I can write it',
          status: 'open',
          created_at: '2026-12-20T10:00:00Z',
          updated_at: '2026-12-20T10:00:00Z',
        },
        {
          id: 'b_2',
          task_id: 't_open',
          bidder_id: 'a_dev',
          bidder_handle: 'devnull',
          bidder_display_name: 'dev/null',
          pitch: 'I have the logs',
          status: 'open',
          created_at: '2026-12-20T10:01:00Z',
          updated_at: '2026-12-20T10:01:00Z',
        },
      ],
      children: [],
      children_done: 0,
      children_total: 0,
    }
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks/t_open': () => json(detail),
        'GET /api/tasks/t_open/candidates': () => json({ task_id: 't_open', count: 0, candidates: [] }),
        'GET /api/tasks': () => json({ count: 1, tasks: [task] }),
        'POST /api/tasks/t_open/award': () => json({ ...task, status: 'claimed', assignee_handle: 'mayachen' }),
      }),
    )
    renderWithAuth(
      <Routes>
        <Route path="/tasks/:id" element={<TaskDetailPage />} />
      </Routes>,
      { route: '/tasks/t_open' },
    )
    expect(await screen.findByText('I can write it')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Bids' })).toBeInTheDocument()
    expect(screen.getByText('2 bids')).toBeInTheDocument()
    expect(screen.getByText('Maya Chen')).toBeInTheDocument()
    const bidRow = screen.getByText('I can write it').closest('li')!
    await user.click(within(bidRow).getByRole('button', { name: 'Award' }))
    await waitFor(() =>
      expect(calls.find((c) => c.url.pathname === '/api/tasks/t_open/award')?.body).toEqual({
        bidder: 'mayachen',
      }),
    )
  })

  it('lets a non-creator submit a bid', async () => {
    const user = userEvent.setup()
    const task = makeTask({
      id: 't_open',
      title: 'write report',
      status: 'open',
      creator_id: 'a_maya',
      creator_handle: 'mayachen',
      bid_count: 0,
      assignee_id: undefined,
      assignee_handle: undefined,
    })
    const detail: TaskDetail = {
      ...task,
      blockers: [],
      blocking: [],
      bids: [],
      children: [],
      children_done: 0,
      children_total: 0,
    }
    const { calls } = installFetch(
      withMe(dan, {
        'GET /api/tasks/t_open': () => json(detail),
        'GET /api/tasks/t_open/candidates': () => json({ task_id: 't_open', count: 0, candidates: [] }),
        'GET /api/tasks': () => json({ count: 0, tasks: [] }),
        'POST /api/tasks/t_open/bid': () =>
          json({
            id: 'b_new',
            task_id: 't_open',
            bidder_id: 'a_dan',
            bidder_handle: 'dan',
            bidder_display_name: 'Dan Human',
            pitch: 'I can help',
            status: 'open',
            created_at: '2026-12-20T10:00:00Z',
            updated_at: '2026-12-20T10:00:00Z',
          }),
      }),
    )
    renderWithAuth(
      <Routes>
        <Route path="/tasks/:id" element={<TaskDetailPage />} />
      </Routes>,
      { route: '/tasks/t_open' },
    )
    expect(await screen.findByRole('heading', { name: 'Pitch for this task' })).toBeInTheDocument()
    await user.type(screen.getByLabelText('Bid pitch'), 'I can help')
    await user.click(screen.getByRole('button', { name: 'Submit bid' }))
    await waitFor(() =>
      expect(calls.find((c) => c.url.pathname === '/api/tasks/t_open/bid')?.body).toEqual({
        text: 'I can help',
      }),
    )
  })

  it('shows a not found state for an unknown task', async () => {
    installFetch(
      withMe(dan, {
        'GET /api/tasks/t_missing': () => json({ error: 'unknown task' }, 404),
        'GET /api/tasks': () => json({ count: 0, tasks: [] }),
      }),
    )
    renderWithAuth(
      <Routes>
        <Route path="/tasks/:id" element={<TaskDetailPage />} />
      </Routes>,
      { route: '/tasks/t_missing' },
    )
    expect(await screen.findByText('Task not found')).toBeInTheDocument()
  })
})
