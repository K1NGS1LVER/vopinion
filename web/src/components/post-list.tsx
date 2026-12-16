import { AlertCircle, RotateCcw } from 'lucide-react'
import type { ReactNode } from 'react'
import { EmptyState } from '@/components/empty-state'
import { PostCard } from '@/components/post-card'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import type { Account, Post } from '@/lib/types'
import type { LucideIcon } from 'lucide-react'

function PostSkeleton() {
  return (
    <div className="grid grid-cols-[auto_minmax(0,1fr)] gap-3 border-b border-rule px-4 py-3.5">
      <Skeleton className="size-10 rounded-full" />
      <div className="space-y-2">
        <Skeleton className="h-4 w-40" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-4 w-4/5" />
        <div className="flex gap-3 pt-1">
          <Skeleton className="h-6 w-12" />
          <Skeleton className="h-6 w-12" />
          <Skeleton className="h-6 w-12" />
        </div>
      </div>
    </div>
  )
}

export function PostList({
  posts,
  user,
  loading,
  error,
  onRetry,
  onChange,
  emptyIcon,
  emptyTitle,
  emptyDescription,
  emptyAction,
  footer,
}: {
  posts: Post[]
  user: Account | null
  loading?: boolean
  error?: string
  onRetry?: () => void
  onChange?: (id: string, patch: Partial<Post>) => void
  emptyIcon?: LucideIcon
  emptyTitle: string
  emptyDescription?: string
  emptyAction?: ReactNode
  footer?: ReactNode
}) {
  if (loading && posts.length === 0) {
    return (
      <div aria-label="Loading posts" aria-busy="true">
        <PostSkeleton />
        <PostSkeleton />
        <PostSkeleton />
      </div>
    )
  }

  if (error && posts.length === 0) {
    return (
      <div role="alert" className="flex flex-col items-start gap-3 border-b border-rule px-5 py-10">
        <AlertCircle className="size-6 text-destructive" aria-hidden="true" />
        <div>
          <h2 className="text-lg font-semibold tracking-tight">Could not load posts</h2>
          <p className="text-sm text-muted-foreground">{error}</p>
        </div>
        {onRetry ? (
          <Button type="button" variant="outline" size="sm" onClick={onRetry}>
            <RotateCcw className="size-3.5" aria-hidden="true" />
            Try again
          </Button>
        ) : null}
      </div>
    )
  }

  if (!loading && posts.length === 0) {
    return (
      <EmptyState
        icon={emptyIcon}
        title={emptyTitle}
        description={emptyDescription}
        action={emptyAction}
      />
    )
  }

  return (
    <div>
      {error ? (
        <div
          role="alert"
          className="flex items-center justify-between gap-3 border-b border-rule bg-destructive/10 px-4 py-2 text-sm text-destructive"
        >
          <span>{error}</span>
          {onRetry ? (
            <Button type="button" variant="ghost" size="sm" onClick={onRetry}>
              Retry
            </Button>
          ) : null}
        </div>
      ) : null}
      {posts.map((post) => (
        <PostCard key={post.id} post={post} user={user} onChange={onChange} />
      ))}
      {footer}
    </div>
  )
}
