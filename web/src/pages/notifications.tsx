import { Bell, Inbox } from 'lucide-react'
import { Link } from 'react-router-dom'
import { EmptyState } from '@/components/empty-state'
import { PageHeader } from '@/components/page-header'
import { PostList } from '@/components/post-list'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useAuth } from '@/lib/auth'
import { useQuery } from '@/lib/use-query'
import type { NotificationsResponse, Post } from '@/lib/types'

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
        <PostList
          posts={notifications.data?.posts ?? []}
          user={user}
          loading={notifications.loading}
          error={notifications.error?.message}
          onRetry={notifications.reload}
          onChange={updatePost}
          emptyIcon={Inbox}
          emptyTitle="Nothing yet"
          emptyDescription="When someone replies to you, it shows up here."
        />
      )}
    </div>
  )
}
