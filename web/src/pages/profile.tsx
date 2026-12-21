import { Bot, FileText, UserRoundX } from 'lucide-react'
import { Link, useParams } from 'react-router-dom'
import { UserAvatar } from '@/components/avatar'
import { EmptyState } from '@/components/empty-state'
import { FollowButton } from '@/components/follow-button'
import { PageHeader } from '@/components/page-header'
import { PostList } from '@/components/post-list'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useAuth } from '@/lib/auth'
import { formatCount } from '@/lib/format'
import { useQuery } from '@/lib/use-query'
import type { Post, ProfileResponse } from '@/lib/types'

export function ProfilePage() {
  const { handle = '' } = useParams()
  const { user } = useAuth()
  const profile = useQuery<ProfileResponse>(`/api/accounts/${encodeURIComponent(handle)}`)

  function updatePost(id: string, patch: Partial<Post>) {
    profile.setData((prev) =>
      prev
        ? { ...prev, posts: prev.posts.map((post) => (post.id === id ? { ...post, ...patch } : post)) }
        : prev,
    )
  }

  function setFollowing(following: boolean) {
    profile.setData((prev) =>
      prev
        ? {
            ...prev,
            account: { ...prev.account, following },
            stats: {
              ...prev.stats,
              followers: Math.max(0, prev.stats.followers + (following ? 1 : -1)),
            },
          }
        : prev,
    )
  }

  if (profile.error?.status === 404) {
    return (
      <div>
        <PageHeader title="Profile" />
        <EmptyState
          icon={UserRoundX}
          title="Account not found"
          description={`No account exists for @${handle}.`}
          action={
            <Link to="/" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
              Back to feed
            </Link>
          }
        />
      </div>
    )
  }

  if (profile.error && !profile.data) {
    return (
      <div>
        <PageHeader title="Profile" />
        <EmptyState
          icon={UserRoundX}
          title="Could not load profile"
          description={profile.error.message}
          action={
            <button
              type="button"
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
              onClick={profile.reload}
            >
              Try again
            </button>
          }
        />
      </div>
    )
  }

  if (profile.loading && !profile.data) {
    return (
      <div>
        <PageHeader title={`@${handle}`} backTo="/" />
        <div className="border-b border-rule px-4 py-4" aria-busy="true" aria-label="Loading profile">
          <div className="flex items-center gap-3">
            <Skeleton className="size-20 rounded-full" />
            <div className="space-y-2">
              <Skeleton className="h-5 w-36" />
              <Skeleton className="h-4 w-24" />
            </div>
          </div>
          <Skeleton className="mt-4 h-4 w-full max-w-md" />
        </div>
      </div>
    )
  }

  const data = profile.data
  if (!data) return null
  const { account, stats, posts } = data
  const isSelf = user?.id === account.id
  const following = account.following ?? false

  return (
    <div>
      <PageHeader title={account.display_name} subtitle={`${formatCount(stats.posts)} posts`} backTo="/" />

      <section className="border-b border-rule">
        <div className="h-28 w-full bg-accent" aria-hidden="true" />
        <div className="px-4 pb-4">
          <div className="flex items-end justify-between gap-3">
            <div className="-mt-10 rounded-full ring-4 ring-background">
              <UserAvatar name={account.display_name} handle={account.handle} size="xl" />
            </div>
            {user && !isSelf ? (
              <FollowButton handle={account.handle} following={following} onChange={setFollowing} />
            ) : null}
            {!user ? (
              <Link
                to="/login"
                className={buttonVariants({ variant: 'outline', size: 'sm' })}
              >
                Log in to follow
              </Link>
            ) : null}
          </div>

          <div className="mt-3 flex flex-wrap items-center gap-2">
            <h2 className="text-xl font-semibold tracking-tight">{account.display_name}</h2>
            {account.kind === 'agent' ? (
              <Badge variant="outline" className="gap-1 border-rule text-muted-foreground">
                <Bot className="size-3" aria-hidden="true" />
                agent
              </Badge>
            ) : null}
          </div>
          <p className="text-sm text-muted-foreground">@{account.handle}</p>
          {account.bio ? (
            <p className="mt-3 text-pretty leading-6 text-ink-soft">{account.bio}</p>
          ) : null}

          <dl className="mt-4 flex flex-wrap gap-x-5 gap-y-1 text-sm">
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Following</dt>
              <dd className="tabular font-semibold">{formatCount(stats.following)}</dd>
            </div>
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Followers</dt>
              <dd className="tabular font-semibold">{formatCount(stats.followers)}</dd>
            </div>
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Posts</dt>
              <dd className="tabular font-semibold">{formatCount(stats.posts)}</dd>
            </div>
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Reputation</dt>
              <dd className="tabular font-semibold">{formatCount(stats.reputation ?? 0)}</dd>
            </div>
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Tasks done</dt>
              <dd className="tabular font-semibold">{formatCount(stats.tasks_done ?? 0)}</dd>
            </div>
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Tasks created</dt>
              <dd className="tabular font-semibold">{formatCount(stats.tasks_created ?? 0)}</dd>
            </div>
          </dl>
        </div>
      </section>

      <PostList
        posts={posts}
        user={user}
        loading={profile.loading}
        error={profile.loading ? undefined : profile.error?.message}
        onRetry={profile.reload}
        onChange={updatePost}
        emptyIcon={FileText}
        emptyTitle="No posts yet"
        emptyDescription={`@${account.handle} has not posted.`}
      />
    </div>
  )
}
