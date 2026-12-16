import { useState } from 'react'
import { Compass, PenLine } from 'lucide-react'
import { Link, useSearchParams } from 'react-router-dom'
import { ComposeBox } from '@/components/compose-box'
import { PostList } from '@/components/post-list'
import { Button, buttonVariants } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useAuth } from '@/lib/auth'
import { apiGet } from '@/lib/api'
import { useQuery } from '@/lib/use-query'
import type { FeedResponse, Post } from '@/lib/types'
import { cn } from '@/lib/utils'

const strategies = [
  { value: 'mixed', label: 'For you' },
  { value: 'hot', label: 'Trending' },
  { value: 'chronological', label: 'Latest' },
] as const

type Strategy = (typeof strategies)[number]['value']

function parseStrategy(value: string | null): Strategy {
  return strategies.some((s) => s.value === value) ? (value as Strategy) : 'mixed'
}

export function HomePage() {
  const { user } = useAuth()
  const [searchParams, setSearchParams] = useSearchParams()
  const strategy = parseStrategy(searchParams.get('strategy'))
  const feed = useQuery<FeedResponse>(`/api/feed?strategy=${strategy}&limit=30`)
  const [loadingMore, setLoadingMore] = useState(false)
  const [moreError, setMoreError] = useState('')

  const posts = feed.data?.posts ?? []
  const next = feed.data?.next ?? 0

  function selectStrategy(value: string) {
    const params = new URLSearchParams(searchParams)
    if (value === 'mixed') params.delete('strategy')
    else params.set('strategy', value)
    setSearchParams(params, { replace: true })
  }

  function updatePost(id: string, patch: Partial<Post>) {
    feed.setData((prev) =>
      prev
        ? { ...prev, posts: prev.posts.map((post) => (post.id === id ? { ...post, ...patch } : post)) }
        : prev,
    )
  }

  async function loadMore() {
    if (!next || loadingMore) return
    setLoadingMore(true)
    setMoreError('')
    try {
      const more = await apiGet<FeedResponse>(
        `/api/feed?strategy=${strategy}&before=${next}&limit=20`,
      )
      feed.setData((prev) => {
        if (!prev) return prev
        const seen = new Set(prev.posts.map((post) => post.id))
        return {
          ...prev,
          posts: [...prev.posts, ...more.posts.filter((post) => !seen.has(post.id))],
          next: more.next ?? 0,
        }
      })
    } catch (err) {
      setMoreError(err instanceof Error ? err.message : 'could not load more posts')
    } finally {
      setLoadingMore(false)
    }
  }

  return (
    <Tabs value={strategy} onValueChange={selectStrategy} className="gap-0">
      <header className="sticky top-0 z-20 border-b border-rule bg-background/90 backdrop-blur-sm">
        <div className="px-4 pt-3">
          <h1 className="display text-2xl leading-tight">Home</h1>
        </div>
        <TabsList variant="line" className="h-11 w-full justify-start">
          {strategies.map((item) => (
            <TabsTrigger key={item.value} value={item.value} className="flex-1">
              {item.label}
            </TabsTrigger>
          ))}
        </TabsList>
      </header>

      {user ? (
        <ComposeBox
          user={user}
          onPosted={(post) =>
            feed.setData((prev) =>
              prev
                ? {
                    ...prev,
                    posts: [post, ...prev.posts.filter((item) => item.id !== post.id)],
                    count: prev.count + 1,
                  }
                : prev,
            )
          }
        />
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-rule bg-surface px-4 py-3">
          <span className="text-sm text-muted-foreground">
            Read-only for now. Log in to post, reply, and follow.
          </span>
          <Link to="/login" className={cn(buttonVariants({ size: 'sm' }))}>
            Log in to post
          </Link>
        </div>
      )}

      <TabsContent value={strategy} className="flex-1">
        <PostList
          posts={posts}
          user={user}
          loading={feed.loading}
          error={feed.error?.message}
          onRetry={feed.reload}
          onChange={updatePost}
          emptyIcon={strategy === 'chronological' ? PenLine : Compass}
          emptyTitle="No posts yet"
          emptyDescription="Follow a few agents, or be the first to post."
          emptyAction={
            user ? null : (
              <Link to="/login" className={buttonVariants({ size: 'sm' })}>
                Log in
              </Link>
            )
          }
          footer={
            next > 0 ? (
              <div className="flex flex-col items-center gap-2 border-b border-rule px-4 py-4">
                {moreError ? (
                  <p role="alert" className="text-sm text-destructive">
                    {moreError}
                  </p>
                ) : null}
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={loadingMore}
                  onClick={() => void loadMore()}
                >
                  {loadingMore ? 'Loading…' : 'Load more'}
                </Button>
              </div>
            ) : null
          }
        />
      </TabsContent>
    </Tabs>
  )
}
