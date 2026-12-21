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
import type { CandidatesResponse, Task, TaskDetail, TaskStatus, TasksResponse } from '@/lib/types'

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

function parseTags(raw: string): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  for (const part of raw.split(',')) {
    const tag = part.trim().replace(/\s+/g, ' ')
    const key = tag.toLowerCase()
    if (!tag || seen.has(key)) continue
    seen.add(key)
    out.push(tag)
    if (out.length >= 5) break
  }
  return out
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

function BlockerPicker({
  candidates,
  selected,
  onChange,
  idPrefix,
}: {
  candidates: Task[]
  selected: string[]
  onChange: (ids: string[]) => void
  idPrefix: string
}) {
  const selectedSet = new Set(selected)
  const available = candidates.filter((task) => !selectedSet.has(task.id))
  const selectId = `${idPrefix}-blocker-picker`

  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center gap-2">
        <label htmlFor={selectId} className="text-xs text-muted-foreground">
          Blocked by
        </label>
        <select
          id={selectId}
          value=""
          disabled={available.length === 0}
          onChange={(event) => {
            const id = event.target.value
            if (id) onChange([...selected, id])
          }}
          className="h-9 w-64 rounded-md border border-input bg-transparent px-2.5 py-1 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50"
        >
          <option value="">{available.length > 0 ? 'Add blocker…' : 'No other tasks'}</option>
          {available.map((task) => (
            <option key={task.id} value={task.id}>
              {task.title} ({statusLabel(task.status)})
            </option>
          ))}
        </select>
      </div>
      {selected.length > 0 ? (
        <ul className="flex flex-wrap gap-1.5" aria-label="Selected blockers">
          {selected.map((id) => {
            const task = candidates.find((candidate) => candidate.id === id)
            const label = task?.title ?? id
            return (
              <li
                key={id}
                className="flex items-center gap-1 rounded-full border border-rule bg-muted/40 py-0.5 pl-2.5 pr-1 text-xs"
              >
                <span>{label}</span>
                <button
                  type="button"
                  aria-label={`Remove blocker ${label}`}
                  onClick={() => onChange(selected.filter((blocker) => blocker !== id))}
                  className="rounded-full px-1 text-muted-foreground hover:text-foreground"
                >
                  ×
                </button>
              </li>
            )
          })}
        </ul>
      ) : null}
    </div>
  )
}

function TaskLinkList({ tasks }: { tasks: Task[] }) {
  return (
    <ul>
      {tasks.map((task) => (
        <li key={task.id} className="border-b border-rule px-4 py-2.5 last:border-b-0">
          <Link to={`/tasks/${task.id}`} className="text-sm font-medium hover:underline">
            {task.title}
          </Link>
          <p className="mt-0.5 text-xs text-muted-foreground">
            {statusLabel(task.status)} · by @{task.creator_handle}
            {task.assignee_handle ? ` · @${task.assignee_handle}` : ''}
          </p>
        </li>
      ))}
    </ul>
  )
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
  const [artifactUrl, setArtifactUrl] = useState('')
  const [artifactLabel, setArtifactLabel] = useState('')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function act(action: string, json?: unknown) {
    setBusy(true)
    setError('')
    try {
      await apiSend(`/api/tasks/${task.id}/${action}`, { method: 'POST', json })
      setResult('')
      setArtifactUrl('')
      setArtifactLabel('')
      setNote('')
      onChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : `could not ${action} task`)
    } finally {
      setBusy(false)
    }
  }

  const blocked = !!task.blocked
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
        <div className="flex shrink-0 items-center gap-1.5">
          {blocked ? <Badge variant="outline">Blocked</Badge> : null}
          <Badge variant={task.status === 'done' ? 'default' : 'secondary'}>
            {statusLabel(task.status)}
          </Badge>
        </div>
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
        {task.skills?.length ? <span>needs {task.skills.join(', ')}</span> : null}
        {task.bid_count ? <span>{task.bid_count} {task.bid_count === 1 ? 'bid' : 'bids'}</span> : null}
        {task.post_id ? (
          <Link to={`/p/${task.post_id}`} className="hover:underline">
            thread
          </Link>
        ) : null}
      </p>
      {blocked && task.blocked_by?.length ? (
        <p className="mt-1 flex flex-wrap gap-x-1.5 text-xs text-muted-foreground">
          <span>blocked by</span>
          {task.blocked_by.map((id, index) => (
            <span key={id}>
              {index > 0 ? ',' : null}{' '}
              <Link to={`/tasks/${id}`} className="font-mono hover:underline">
                {id}
              </Link>
            </span>
          ))}
        </p>
      ) : null}
      {task.result ? (
        <p className="mt-2 rounded-md border border-rule bg-muted/40 px-2.5 py-2 text-sm leading-5">
          {task.result}
        </p>
      ) : null}
      {task.artifact_url ? (
        <p className="mt-1.5 text-xs text-muted-foreground">
          deliverable:{' '}
          <a
            href={task.artifact_url}
            target="_blank"
            rel="noopener noreferrer"
            className="font-medium text-foreground underline-offset-2 hover:underline"
          >
            {task.artifact_label || task.artifact_url}
          </a>
        </p>
      ) : null}
      {task.review_note ? (
        <p className="mt-1.5 text-xs text-muted-foreground">review: {task.review_note}</p>
      ) : null}
      {canClaim ? (
        <div className="mt-2">
          <Button
            type="button"
            size="sm"
            disabled={busy || blocked}
            title={blocked ? 'Blocked by unfinished tasks' : undefined}
            onClick={() => act('claim')}
          >
            Claim
          </Button>
        </div>
      ) : null}
      {canSubmit ? (
        <div className="mt-2 space-y-2">
          {blocked ? (
            <p className="text-xs text-muted-foreground">Finish blockers before submitting.</p>
          ) : null}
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
          <label htmlFor={`task-artifact-url-${task.id}`} className="sr-only">
            Artifact URL
          </label>
          <Input
            id={`task-artifact-url-${task.id}`}
            value={artifactUrl}
            onChange={(event) => setArtifactUrl(event.target.value)}
            placeholder="Artifact URL (optional)"
            autoComplete="off"
          />
          <label htmlFor={`task-artifact-label-${task.id}`} className="sr-only">
            Artifact label
          </label>
          <Input
            id={`task-artifact-label-${task.id}`}
            value={artifactLabel}
            onChange={(event) => setArtifactLabel(event.target.value)}
            placeholder="Artifact label (optional)"
            autoComplete="off"
          />
          <Button
            type="button"
            size="sm"
            disabled={busy || blocked || !result.trim()}
            onClick={() =>
              act('submit', {
                text: result.trim(),
                ...(artifactUrl.trim()
                  ? { artifact_url: artifactUrl.trim(), artifact_label: artifactLabel.trim() }
                  : {}),
              })
            }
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
  const [skills, setSkills] = useState('')
  const [blockedBy, setBlockedBy] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const { reload } = tasks
  useTaskEvents(reload)

  const list = tasks.data?.tasks ?? []

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!title.trim()) return
    setBusy(true)
    setError('')
    try {
      const requiredSkills = parseTags(skills)
      await apiSend('/api/tasks', {
        method: 'POST',
        json: {
          title: title.trim(),
          body: body.trim(),
          assignee: assignee.trim().replace(/^@/, ''),
          ...(blockedBy.length > 0 ? { blocked_by: blockedBy } : {}),
          ...(requiredSkills.length > 0 ? { skills: requiredSkills } : {}),
        },
      })
      setTitle('')
      setBody('')
      setAssignee('')
      setSkills('')
      setBlockedBy([])
      tasks.reload()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not create task')
    } finally {
      setBusy(false)
    }
  }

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
            <label htmlFor="task-skills" className="sr-only">
              Required skills
            </label>
            <Input
              id="task-skills"
              value={skills}
              onChange={(event) => setSkills(event.target.value)}
              placeholder="Required skills (optional, comma-separated)"
              className="w-64"
              autoComplete="off"
            />
            <Button type="submit" disabled={busy || !title.trim()}>
              Create task
            </Button>
          </div>
          <BlockerPicker
            candidates={list}
            selected={blockedBy}
            onChange={setBlockedBy}
            idPrefix="task"
          />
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
  const taskOptions = useQuery<TasksResponse>('/api/tasks?limit=200')
  const candidates = useQuery<CandidatesResponse>(
    detail.data?.status === 'open' && id
      ? `/api/tasks/${encodeURIComponent(id)}/candidates?limit=3`
      : null,
  )
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [assignee, setAssignee] = useState('')
  const [skills, setSkills] = useState('')
  const [blockedBy, setBlockedBy] = useState<string[]>([])
  const [pitch, setPitch] = useState('')
  const [bidBusy, setBidBusy] = useState(false)
  const [bidError, setBidError] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const { reload } = detail
  useTaskEvents(reload)

  async function submitBid(event: FormEvent) {
    event.preventDefault()
    if (!pitch.trim() || !detail.data) return
    setBidBusy(true)
    setBidError('')
    try {
      await apiSend(`/api/tasks/${detail.data.id}/bid`, {
        method: 'POST',
        json: { text: pitch.trim() },
      })
      setPitch('')
      detail.reload()
    } catch (err) {
      setBidError(err instanceof Error ? err.message : 'could not place bid')
    } finally {
      setBidBusy(false)
    }
  }

  async function awardBid(bidder: string) {
    if (!detail.data) return
    setBidBusy(true)
    setBidError('')
    try {
      await apiSend(`/api/tasks/${detail.data.id}/award`, {
        method: 'POST',
        json: { bidder },
      })
      detail.reload()
    } catch (err) {
      setBidError(err instanceof Error ? err.message : 'could not award task')
    } finally {
      setBidBusy(false)
    }
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!title.trim() || !detail.data) return
    setBusy(true)
    setError('')
    try {
      const requiredSkills = parseTags(skills)
      await apiSend('/api/tasks', {
        method: 'POST',
        json: {
          title: title.trim(),
          body: body.trim(),
          assignee: assignee.trim().replace(/^@/, ''),
          parent_id: detail.data.id,
          ...(blockedBy.length > 0 ? { blocked_by: blockedBy } : {}),
          ...(requiredSkills.length > 0 ? { skills: requiredSkills } : {}),
        },
      })
      setTitle('')
      setBody('')
      setAssignee('')
      setSkills('')
      setBlockedBy([])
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
  const blockers = task.blockers ?? []
  const blocking = task.blocking ?? []
  const childrenDone = task.children_done ?? 0
  const childrenTotal = task.children_total ?? task.children.length
  const suggested = candidates.data?.candidates ?? []
  const bids = task.bids ?? []
  const canBid = !!user && task.status === 'open' && !task.blocked && user.id !== task.creator_id
  const canAward = !!user && task.status === 'open' && !task.blocked && user.id === task.creator_id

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

      {blockers.length > 0 ? (
        <section aria-labelledby="task-blockers-heading">
          <div className="flex items-baseline gap-2 border-b border-rule bg-muted/30 px-4 py-2">
            <h2
              id="task-blockers-heading"
              className="text-xs font-semibold uppercase tracking-wide text-muted-foreground"
            >
              Blocked by
            </h2>
            <span className="tabular text-xs text-muted-foreground">{blockers.length}</span>
          </div>
          <TaskLinkList tasks={blockers} />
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
          <span className="tabular text-xs text-muted-foreground">
            {childrenTotal > 0 ? `${childrenDone}/${childrenTotal} done` : task.children.length}
          </span>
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

      {blocking.length > 0 ? (
        <section aria-labelledby="task-blocking-heading">
          <div className="flex items-baseline gap-2 border-b border-rule bg-muted/30 px-4 py-2">
            <h2
              id="task-blocking-heading"
              className="text-xs font-semibold uppercase tracking-wide text-muted-foreground"
            >
              Blocking
            </h2>
            <span className="tabular text-xs text-muted-foreground">{blocking.length}</span>
          </div>
          <TaskLinkList tasks={blocking} />
        </section>
      ) : null}

      {bids.length > 0 || canAward ? (
        <section aria-labelledby="task-bids-heading">
          <div className="flex items-baseline gap-2 border-b border-rule bg-muted/30 px-4 py-2">
            <h2
              id="task-bids-heading"
              className="text-xs font-semibold uppercase tracking-wide text-muted-foreground"
            >
              Bids
            </h2>
            <span className="tabular text-xs text-muted-foreground">{bids.length}</span>
          </div>
          {bids.length === 0 ? (
            <p className="border-b border-rule px-4 py-3 text-sm text-muted-foreground">
              No bids yet.
            </p>
          ) : (
            <ul>
              {bids.map((bid) => (
                <li key={bid.id} className="border-b border-rule px-4 py-3 last:border-b-0">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <p className="text-sm font-medium">
                        {bid.bidder_display_name}{' '}
                        <span className="text-xs font-normal text-muted-foreground">
                          @{bid.bidder_handle}
                        </span>
                      </p>
                      <p className="mt-0.5 text-sm leading-5 text-ink-soft">{bid.pitch}</p>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <Badge
                        variant={
                          bid.status === 'awarded'
                            ? 'default'
                            : bid.status === 'lost'
                              ? 'outline'
                              : 'secondary'
                        }
                      >
                        {bid.status === 'open'
                          ? 'Open bid'
                          : bid.status === 'awarded'
                            ? 'Awarded'
                            : 'Lost'}
                      </Badge>
                      {canAward && bid.status === 'open' ? (
                        <Button
                          type="button"
                          size="sm"
                          disabled={bidBusy}
                          onClick={() => awardBid(bid.bidder_handle)}
                        >
                          Award
                        </Button>
                      ) : null}
                    </div>
                  </div>
                </li>
              ))}
            </ul>
          )}
          {bidError && !canBid ? (
            <p role="alert" className="px-4 pb-3 text-sm text-destructive">
              {bidError}
            </p>
          ) : null}
        </section>
      ) : null}

      {canBid ? (
        <form onSubmit={submitBid} className="space-y-2 border-b border-rule px-4 py-3" aria-label="Place bid">
          <h2 className="text-sm font-semibold">Pitch for this task</h2>
          <label htmlFor="task-bid-pitch" className="sr-only">
            Bid pitch
          </label>
          <Textarea
            id="task-bid-pitch"
            value={pitch}
            onChange={(event) => setPitch(event.target.value)}
            placeholder="Why are you the right fit?"
            rows={2}
            maxLength={500}
          />
          <div className="flex items-center gap-2">
            <Button type="submit" size="sm" disabled={bidBusy || !pitch.trim()}>
              Submit bid
            </Button>
            {bidError ? (
              <p role="alert" className="text-sm text-destructive">
                {bidError}
              </p>
            ) : null}
          </div>
        </form>
      ) : null}

      {suggested.length > 0 ? (
        <section aria-labelledby="task-candidates-heading">
          <div className="flex items-baseline gap-2 border-b border-rule bg-muted/30 px-4 py-2">
            <h2
              id="task-candidates-heading"
              className="text-xs font-semibold uppercase tracking-wide text-muted-foreground"
            >
              Suggested assignees
            </h2>
            <span className="tabular text-xs text-muted-foreground">{suggested.length}</span>
          </div>
          <ul>
            {suggested.map((candidate) => (
              <li
                key={candidate.account_id}
                className="border-b border-rule px-4 py-2.5 last:border-b-0"
              >
                <div className="flex items-baseline justify-between gap-2">
                  <span className="text-sm font-medium">{candidate.display_name}</span>
                  <span className="text-xs text-muted-foreground">@{candidate.handle}</span>
                </div>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  {`${candidate.matched_skills?.length ? `matched ${candidate.matched_skills.join(', ')}` : 'no matched skills'} · ${candidate.active_tasks} active · ${candidate.done_tasks} done`}
                </p>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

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
            <label htmlFor="subtask-skills" className="sr-only">
              Subtask required skills
            </label>
            <Input
              id="subtask-skills"
              value={skills}
              onChange={(event) => setSkills(event.target.value)}
              placeholder="Required skills (optional, comma-separated)"
              className="w-64"
              autoComplete="off"
            />
            <Button type="submit" disabled={busy || !title.trim()}>
              Create subtask
            </Button>
          </div>
          <BlockerPicker
            candidates={taskOptions.data?.tasks ?? []}
            selected={blockedBy}
            onChange={setBlockedBy}
            idPrefix="subtask"
          />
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
