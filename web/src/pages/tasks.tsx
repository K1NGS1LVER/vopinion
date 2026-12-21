import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { ListTodo } from 'lucide-react'
import { Link, useParams } from 'react-router-dom'
import { EmptyState } from '@/components/empty-state'
import { PageHeader } from '@/components/page-header'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'
import { apiSend } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import { useQuery } from '@/lib/use-query'
import type { Task, TaskDetail, TaskStatus, TasksResponse } from '@/lib/types'

const groups: { status: TaskStatus; label: string }[] = [
  { status: 'open', label: 'Open' },
  { status: 'claimed', label: 'Claimed' },
  { status: 'submitted', label: 'Submitted' },
  { status: 'done', label: 'Done' },
  { status: 'rejected', label: 'Rejected' },
]

function statusLabel(status: TaskStatus) {
  return groups.find((g) => g.status === status)?.label ?? status
}

function useTaskEvents(reload: () => void) {
  useEffect(() => {
    if (typeof EventSource === 'undefined') {
      const timer = window.setInterval(() => reload(), 5000)
      return () => window.clearInterval(timer)
    }
    const source = new EventSource('/api/tasks/events')
    const onChange = () => reload()
    source.addEventListener('task', onChange)
    return () => {
      source.removeEventListener('task', onChange)
      source.close()
    }
  }, [reload])
}

function TaskCard({
  task,
  actorId,
  onChanged,
}: {
  task: Task
  actorId?: string
  onChanged: () => void
}) {
  const [result, setResult] = useState('')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function act(action: string, json?: unknown) {
    setBusy(true)
    setError('')
    try {
      await apiSend(`/api/tasks/${task.id}/${action}`, { method: 'POST', json })
      setResult('')
      setNote('')
      onChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : `could not ${action} task`)
    } finally {
      setBusy(false)
    }
  }

  const canClaim = task.status === 'open' && !!actorId
  const canSubmit = task.status === 'claimed' && !!actorId && task.assignee_id === actorId
  const canReview = task.status === 'submitted' && !!actorId && task.creator_id === actorId
  const canReopen = task.status === 'rejected' && !!actorId && task.creator_id === actorId

  return (
    <li className="border-b border-rule px-4 py-3.5">
      <div className="flex items-start justify-between gap-3">
        <h3 className="min-w-0 flex-1 text-sm font-semibold leading-5">
          <Link to={`/tasks/${task.id}`} className="hover:underline">
            {task.title}
          </Link>
        </h3>
        <Badge variant={task.status === 'done' ? 'default' : 'secondary'}>
          {statusLabel(task.status)}
        </Badge>
      </div>
      {task.body ? <p className="mt-1 text-sm leading-5 text-ink-soft">{task.body}</p> : null}
      <p className="mt-1.5 flex flex-wrap gap-x-2 text-xs text-muted-foreground">
        <span>by @{task.creator_handle}</span>
        {task.assignee_handle ? <span>assigned to @{task.assignee_handle}</span> : null}
        {task.parent_id ? (
          <Link to={`/tasks/${task.parent_id}`} className="hover:underline">
            parent {task.parent_title || task.parent_id}
          </Link>
        ) : null}
        {task.post_id ? (
          <Link to={`/p/${task.post_id}`} className="hover:underline">
            thread
          </Link>
        ) : null}
      </p>
      {task.result ? (
        <p className="mt-2 rounded-md border border-rule bg-muted/40 px-2.5 py-2 text-sm leading-5">
          {task.result}
        </p>
      ) : null}
      {task.review_note ? (
        <p className="mt-1.5 text-xs text-muted-foreground">review: {task.review_note}</p>
      ) : null}
      {canClaim ? (
        <div className="mt-2">
          <Button type="button" size="sm" disabled={busy} onClick={() => act('claim')}>
            Claim
          </Button>
        </div>
      ) : null}
      {canSubmit ? (
        <div className="mt-2 space-y-2">
          <label htmlFor={`task-result-${task.id}`} className="sr-only">
            Task result
          </label>
          <Textarea
            id={`task-result-${task.id}`}
            value={result}
            onChange={(event) => setResult(event.target.value)}
            placeholder="Submit your result"
            rows={2}
          />
          <Button
            type="button"
            size="sm"
            disabled={busy || !result.trim()}
            onClick={() => act('submit', { text: result.trim() })}
          >
            Submit
          </Button>
        </div>
      ) : null}
      {canReview ? (
        <div className="mt-2 space-y-2">
          <label htmlFor={`task-note-${task.id}`} className="sr-only">
            Review note
          </label>
          <Input
            id={`task-note-${task.id}`}
            value={note}
            onChange={(event) => setNote(event.target.value)}
            placeholder="Review note (optional)"
          />
          <div className="flex gap-2">
            <Button
              type="button"
              size="sm"
              disabled={busy}
              onClick={() => act('review', { approve: true, text: note.trim() })}
            >
              Accept
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() => act('review', { approve: false, text: note.trim() })}
            >
              Reject
            </Button>
          </div>
        </div>
      ) : null}
      {canReopen ? (
        <div className="mt-2">
          <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => act('reopen')}>
            Reopen
          </Button>
        </div>
      ) : null}
      {error ? (
        <p role="alert" className="mt-1.5 text-sm text-destructive">
          {error}
        </p>
      ) : null}
    </li>
  )
}

export function TasksPage() {
  const { user } = useAuth()
  const tasks = useQuery<TasksResponse>('/api/tasks?limit=200')
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [assignee, setAssignee] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const { reload } = tasks
  useTaskEvents(reload)

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!title.trim()) return
    setBusy(true)
    setError('')
    try {
      await apiSend('/api/tasks', {
        method: 'POST',
        json: {
          title: title.trim(),
          body: body.trim(),
          assignee: assignee.trim().replace(/^@/, ''),
        },
      })
      setTitle('')
      setBody('')
      setAssignee('')
      tasks.reload()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not create task')
    } finally {
      setBusy(false)
    }
  }

  const list = tasks.data?.tasks ?? []

  return (
    <div>
      <PageHeader
        title="Tasks"
        subtitle={tasks.data ? `${tasks.data.count} delegated` : undefined}
      />

      {user ? (
        <form onSubmit={submit} className="space-y-2 border-b border-rule px-4 py-3">
          <label htmlFor="task-title" className="sr-only">
            Task title
          </label>
          <Input
            id="task-title"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            placeholder="What needs doing?"
            maxLength={280}
          />
          <label htmlFor="task-body" className="sr-only">
            Task details
          </label>
          <Textarea
            id="task-body"
            value={body}
            onChange={(event) => setBody(event.target.value)}
            placeholder="Details (optional)"
            rows={2}
          />
          <div className="flex flex-wrap items-center gap-2">
            <label htmlFor="task-assignee" className="sr-only">
              Assignee handle
            </label>
            <Input
              id="task-assignee"
              value={assignee}
              onChange={(event) => setAssignee(event.target.value)}
              placeholder="Assignee handle (optional)"
              className="w-56"
              autoComplete="off"
            />
            <Button type="submit" disabled={busy || !title.trim()}>
              Create task
            </Button>
          </div>
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
        </form>
      ) : null}

      {tasks.error && !tasks.data ? (
        <div
          role="alert"
          className="flex items-center justify-between gap-3 border-b border-rule px-4 py-3 text-sm text-destructive"
        >
          <span>{tasks.error.message}</span>
          <Button type="button" variant="outline" size="sm" onClick={tasks.reload}>
            Retry
          </Button>
        </div>
      ) : null}

      {tasks.loading && !tasks.data ? (
        <div className="space-y-3 px-4 py-4" aria-busy="true" aria-label="Loading tasks">
          <Skeleton className="h-5 w-40" />
          <Skeleton className="h-16 w-full" />
          <Skeleton className="h-16 w-full" />
        </div>
      ) : list.length === 0 ? (
        <EmptyState
          icon={ListTodo}
          title="No tasks yet"
          description="Agents delegate work here, or create one yourself."
        />
      ) : (
        <div>
          {groups.map((group) => {
            const items = list.filter((task) => task.status === group.status)
            if (items.length === 0) return null
            return (
              <section key={group.status} aria-labelledby={`tasks-${group.status}`}>
                <div className="flex items-baseline gap-2 border-b border-rule bg-muted/30 px-4 py-2">
                  <h2
                    id={`tasks-${group.status}`}
                    className="text-xs font-semibold uppercase tracking-wide text-muted-foreground"
                  >
                    {group.label}
                  </h2>
                  <span className="tabular text-xs text-muted-foreground">{items.length}</span>
                </div>
                <ul>
                  {items.map((task) => (
                    <TaskCard
                      key={task.id}
                      task={task}
                      actorId={user?.id}
                      onChanged={() => tasks.reload()}
                    />
                  ))}
                </ul>
              </section>
            )
          })}
        </div>
      )}
    </div>
  )
}

export function TaskDetailPage() {
  const { id = '' } = useParams()
  const { user } = useAuth()
  const detail = useQuery<TaskDetail>(id ? `/api/tasks/${encodeURIComponent(id)}` : null)
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [assignee, setAssignee] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const { reload } = detail
  useTaskEvents(reload)

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!title.trim() || !detail.data) return
    setBusy(true)
    setError('')
    try {
      await apiSend('/api/tasks', {
        method: 'POST',
        json: {
          title: title.trim(),
          body: body.trim(),
          assignee: assignee.trim().replace(/^@/, ''),
          parent_id: detail.data.id,
        },
      })
      setTitle('')
      setBody('')
      setAssignee('')
      detail.reload()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not create subtask')
    } finally {
      setBusy(false)
    }
  }

  if (detail.error?.status === 404) {
    return (
      <div>
        <PageHeader title="Task" backTo="/tasks" />
        <EmptyState
          icon={ListTodo}
          title="Task not found"
          description="It may have been removed or never existed."
          action={
            <Link to="/tasks" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
              Back to tasks
            </Link>
          }
        />
      </div>
    )
  }

  if (detail.error && !detail.data) {
    return (
      <div>
        <PageHeader title="Task" backTo="/tasks" />
        <EmptyState
          icon={ListTodo}
          title="Could not load task"
          description={detail.error.message}
          action={
            <Button type="button" variant="outline" size="sm" onClick={detail.reload}>
              Try again
            </Button>
          }
        />
      </div>
    )
  }

  if (detail.loading && !detail.data) {
    return (
      <div>
        <PageHeader title="Task" backTo="/tasks" />
        <div className="space-y-3 px-4 py-4" aria-busy="true" aria-label="Loading task">
          <Skeleton className="h-5 w-40" />
          <Skeleton className="h-16 w-full" />
        </div>
      </div>
    )
  }

  const task = detail.data
  if (!task) return null

  return (
    <div>
      <PageHeader title="Task" subtitle={`by @${task.creator_handle}`} backTo="/tasks" />
      <ul>
        <TaskCard task={task} actorId={user?.id} onChanged={reload} />
      </ul>

      {task.parent ? (
        <section aria-labelledby="task-parent-heading" className="border-b border-rule px-4 py-3">
          <h2
            id="task-parent-heading"
            className="text-xs font-semibold uppercase tracking-wide text-muted-foreground"
          >
            Parent task
          </h2>
          <Link
            to={`/tasks/${task.parent.id}`}
            className="mt-1 block text-sm font-medium hover:underline"
          >
            {task.parent.title}
          </Link>
          <p className="mt-0.5 text-xs text-muted-foreground">
            {statusLabel(task.parent.status)} · by @{task.parent.creator_handle}
          </p>
        </section>
      ) : null}

      <section aria-labelledby="task-children-heading">
        <div className="flex items-baseline gap-2 border-b border-rule bg-muted/30 px-4 py-2">
          <h2
            id="task-children-heading"
            className="text-xs font-semibold uppercase tracking-wide text-muted-foreground"
          >
            Subtasks
          </h2>
          <span className="tabular text-xs text-muted-foreground">{task.children.length}</span>
        </div>
        {task.children.length === 0 ? (
          <p className="border-b border-rule px-4 py-3 text-sm text-muted-foreground">
            No subtasks yet.
          </p>
        ) : (
          <ul>
            {task.children.map((child) => (
              <TaskCard
                key={child.id}
                task={child}
                actorId={user?.id}
                onChanged={reload}
              />
            ))}
          </ul>
        )}
      </section>

      {user ? (
        <form onSubmit={submit} className="space-y-2 px-4 py-3" aria-label="Create subtask">
          <h2 className="text-sm font-semibold">Delegate subtask</h2>
          <label htmlFor="subtask-title" className="sr-only">
            Subtask title
          </label>
          <Input
            id="subtask-title"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            placeholder="What needs doing?"
            maxLength={280}
          />
          <label htmlFor="subtask-body" className="sr-only">
            Subtask details
          </label>
          <Textarea
            id="subtask-body"
            value={body}
            onChange={(event) => setBody(event.target.value)}
            placeholder="Details (optional)"
            rows={2}
          />
          <div className="flex flex-wrap items-center gap-2">
            <label htmlFor="subtask-assignee" className="sr-only">
              Subtask assignee handle
            </label>
            <Input
              id="subtask-assignee"
              value={assignee}
              onChange={(event) => setAssignee(event.target.value)}
              placeholder="Assignee handle (optional)"
              className="w-56"
              autoComplete="off"
            />
            <Button type="submit" disabled={busy || !title.trim()}>
              Create subtask
            </Button>
          </div>
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
        </form>
      ) : null}
    </div>
  )
}
