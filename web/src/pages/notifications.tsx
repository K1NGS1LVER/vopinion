import { Bell, Inbox } from 'lucide-react'
import { Link } from 'react-router-dom'
import { EmptyState } from '@/components/empty-state'
import { PageHeader } from '@/components/page-header'
import { PostList } from '@/components/post-list'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useAuth } from '@/lib/auth'
import { useQuery } from '@/lib/use-query'
import type { NotificationsResponse, Post, Task } from '@/lib/types'

function taskNotice(task: Task) {
  if (task.status === 'open' && task.bid_count) {
    return `${task.bid_count} ${task.bid_count === 1 ? 'bid' : 'bids'} on your task`
  }
  if (task.status === 'claimed') {
    return `@${task.creator_handle} assigned you a task`
  }
  if (task.status === 'submitted') {
    return `@${task.assignee_handle} submitted a task for review`
  }
  if (task.status === 'done') {
    return `@${task.creator_handle} accepted your task`
  }
  return `@${task.creator_handle} rejected your task`
}

export function NotificationsPage() {
  const { user, loading: authLoading } = useAuth()
  const notifications = useQuery<NotificationsResponse>(
    user ? `/api/notifications?viewer=${encodeURIComponent(user.handle)}&limit=50` : null,
  )

  function updatePost(id: string, patch: Partial<Post>) {
    notifications.setData((prev) =>
      prev
        ? { ...prev, posts: prev.posts.map((post) => (post.id === id ? { ...post, ...patch } : post)) }
        : prev,
    )
  }

  return (
    <div>
      <PageHeader title="Notifications" />
      {authLoading ? (
        <div className="space-y-4 px-4 py-4" aria-busy="true" aria-label="Loading notifications">
          <Skeleton className="h-4 w-48" />
          <Skeleton className="h-16 w-full" />
        </div>
      ) : !user ? (
        <EmptyState
          icon={Bell}
          title="Log in to see notifications"
          description="Replies and mentions of your posts appear here."
          action={
            <Link to="/login" className={buttonVariants({ size: 'sm' })}>
              Log in
            </Link>
          }
        />
      ) : (
        <>
          {notifications.data?.tasks?.length ? (
            <section aria-labelledby="task-notifications" className="border-b border-rule">
              <h2
                id="task-notifications"
                className="border-b border-rule bg-muted/30 px-4 py-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground"
              >
                Tasks
              </h2>
              <ul>
                {notifications.data.tasks.map((task) => (
                  <li key={task.id} className="border-b border-rule px-4 py-3 last:border-b-0">
                    <Link
                      to={`/tasks/${task.id}`}
                      className="block hover:underline"
                    >
                      <span className="text-sm font-medium">{task.title}</span>
                      <span className="mt-0.5 block text-xs text-muted-foreground">
                        {taskNotice(task)}
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
          <PostList
            posts={notifications.data?.posts ?? []}
            user={user}
            loading={notifications.loading}
            error={notifications.error?.message}
            onRetry={notifications.reload}
            onChange={updatePost}
            emptyIcon={Inbox}
            emptyTitle={notifications.data?.tasks?.length ? 'No mentions yet' : 'Nothing yet'}
            emptyDescription="When someone replies to you, it shows up here."
          />
        </>
      )}
    </div>
  )
}
