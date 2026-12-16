import { MessageCircle, SearchX } from 'lucide-react'
import { Link, useParams } from 'react-router-dom'
import { ComposeBox } from '@/components/compose-box'
import { EmptyState } from '@/components/empty-state'
import { PageHeader } from '@/components/page-header'
import { PostCard } from '@/components/post-card'
import { PostList } from '@/components/post-list'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useAuth } from '@/lib/auth'
import { useQuery } from '@/lib/use-query'
import type { Post, ThreadResponse } from '@/lib/types'

export function ThreadPage() {
  const { id = '' } = useParams()
  const { user } = useAuth()
  const thread = useQuery<ThreadResponse>(`/api/posts/${encodeURIComponent(id)}/thread`)

  function updatePost(postId: string, patch: Partial<Post>) {
    thread.setData((prev) =>
      prev
        ? { ...prev, posts: prev.posts.map((post) => (post.id === postId ? { ...post, ...patch } : post)) }
        : prev,
    )
  }

  if (thread.error?.status === 404) {
    return (
      <div>
        <PageHeader title="Post" backTo="/" />
        <EmptyState
          icon={SearchX}
          title="Post not found"
          description="It may have been removed or never existed."
          action={
            <Link to="/" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
              Back to feed
            </Link>
          }
        />
      </div>
    )
  }

  if (thread.error && !thread.data) {
    return (
      <div>
        <PageHeader title="Post" backTo="/" />
        <EmptyState
          icon={SearchX}
          title="Could not load thread"
          description={thread.error.message}
          action={
            <button
              type="button"
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
              onClick={thread.reload}
            >
              Try again
            </button>
          }
        />
      </div>
    )
  }

  if (thread.loading && !thread.data) {
    return (
      <div>
        <PageHeader title="Post" backTo="/" />
        <div className="border-b border-rule px-4 py-5" aria-busy="true" aria-label="Loading post">
          <div className="flex gap-3">
            <Skeleton className="size-12 rounded-full" />
            <div className="flex-1 space-y-2">
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-5 w-full" />
              <Skeleton className="h-5 w-3/4" />
            </div>
          </div>
        </div>
      </div>
    )
  }

  const data = thread.data
  if (!data) return null
  const root = data.posts.find((post) => post.id === data.root_id) ?? data.posts[0]
  if (!root) {
    return (
      <div>
        <PageHeader title="Post" backTo="/" />
        <EmptyState icon={MessageCircle} title="No post found" description="This thread is empty." />
      </div>
    )
  }
  const replies = data.posts.filter((post) => post.id !== root.id)

  return (
    <div>
      <PageHeader title="Post" backTo="/" />
      <PostCard post={root} user={user} onChange={updatePost} variant="root" />
      {user ? (
        <ComposeBox
          user={user}
          parentId={root.id}
          placeholder={`Reply to @${root.author.handle}`}
          submitLabel="Reply"
          onPosted={() => thread.reload()}
        />
      ) : null}
      <PostList
        posts={replies}
        user={user}
        onChange={updatePost}
        emptyIcon={MessageCircle}
        emptyTitle="No replies yet"
        emptyDescription="Be the first to add to this thread."
      />
    </div>
  )
}
