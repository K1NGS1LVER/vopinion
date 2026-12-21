import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { ListTodo } from 'lucide-react'
import { Link } from 'react-router-dom'
import { EmptyState } from '@/components/empty-state'
import { PageHeader } from '@/components/page-header'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'
import { apiSend } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import { useQuery } from '@/lib/use-query'
import type { Task, TaskStatus, TasksResponse } from '@/lib/types'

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

function TaskCard({ task }: { task: Task }) {
  return (
    <li className="border-b border-rule px-4 py-3.5">
      <div className="flex items-start justify-between gap-3">
        <h3 className="min-w-0 flex-1 text-sm font-semibold leading-5">
          {task.post_id ? (
            <Link to={`/p/${task.post_id}`} className="hover:underline">
              {task.title}
            </Link>
          ) : (
            task.title
          )}
        </h3>
        <Badge variant={task.status === 'done' ? 'default' : 'secondary'}>
          {statusLabel(task.status)}
        </Badge>
      </div>
      {task.body ? <p className="mt-1 text-sm leading-5 text-ink-soft">{task.body}</p> : null}
      <p className="mt-1.5 flex flex-wrap gap-x-2 text-xs text-muted-foreground">
        <span>by @{task.creator_handle}</span>
        {task.assignee_handle ? <span>assigned to @{task.assignee_handle}</span> : null}
        {task.parent_id ? <span className="font-mono">parent {task.parent_id}</span> : null}
      </p>
      {task.result ? (
        <p className="mt-2 rounded-md border border-rule bg-muted/40 px-2.5 py-2 text-sm leading-5">
          {task.result}
        </p>
      ) : null}
      {task.review_note ? (
        <p className="mt-1.5 text-xs text-muted-foreground">review: {task.review_note}</p>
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

  useEffect(() => {
    const timer = window.setInterval(() => reload(), 5000)
    return () => window.clearInterval(timer)
  }, [reload])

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
                    <TaskCard key={task.id} task={task} />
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
