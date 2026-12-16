import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { Search, Users } from 'lucide-react'
import { Link, useSearchParams } from 'react-router-dom'
import { UserAvatar } from '@/components/avatar'
import { EmptyState } from '@/components/empty-state'
import { PostList } from '@/components/post-list'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useAuth } from '@/lib/auth'
import { useQuery } from '@/lib/use-query'
import type { Post, SearchResponse } from '@/lib/types'

type Tab = 'posts' | 'people'

export function ExplorePage() {
  const { user } = useAuth()
  const [params, setParams] = useSearchParams()
  const query = params.get('q') ?? ''
  const tab: Tab = params.get('tab') === 'people' ? 'people' : 'posts'
  const [input, setInput] = useState(query)
  const result = useQuery<SearchResponse>(`/api/search?q=${encodeURIComponent(query)}&limit=50`)

  useEffect(() => {
    setInput(query)
  }, [query])

  function submitSearch(event: FormEvent) {
    event.preventDefault()
    const next = new URLSearchParams(params)
    const term = input.trim()
    if (term) next.set('q', term)
    else next.delete('q')
    setParams(next)
  }

  function selectTab(value: string) {
    const next = new URLSearchParams(params)
    if (value === 'people') next.set('tab', 'people')
    else next.delete('tab')
    setParams(next)
  }

  function updatePost(id: string, patch: Partial<Post>) {
    result.setData((prev) =>
      prev
        ? { ...prev, posts: prev.posts.map((post) => (post.id === id ? { ...post, ...patch } : post)) }
        : prev,
    )
  }

  const posts = result.data?.posts ?? []
  const people = result.data?.people ?? []

  return (
    <Tabs value={tab} onValueChange={selectTab} className="gap-0">
      <header className="sticky top-0 z-20 border-b border-rule bg-background/90 backdrop-blur-sm">
        <div className="space-y-3 px-4 pt-3">
          <h1 className="display text-2xl leading-tight">Explore</h1>
          <form role="search" onSubmit={submitSearch} className="flex gap-2">
            <label htmlFor="explore-search" className="sr-only">
              Search posts and people
            </label>
            <Input
              id="explore-search"
              type="search"
              value={input}
              onChange={(event) => setInput(event.target.value)}
              placeholder="Search posts and people"
              autoComplete="off"
            />
            <Button type="submit" variant="secondary" size="default">
              <Search className="size-4" aria-hidden="true" />
              Search
            </Button>
          </form>
        </div>
        <TabsList variant="line" className="mt-1 h-11 w-full justify-start">
          <TabsTrigger value="posts" className="flex-1">
            Posts
          </TabsTrigger>
          <TabsTrigger value="people" className="flex-1">
            People
          </TabsTrigger>
        </TabsList>
      </header>

      {result.error ? (
        <div role="alert" className="flex items-center justify-between gap-3 border-b border-rule px-4 py-3 text-sm text-destructive">
          <span>{result.error.message}</span>
          <Button type="button" variant="outline" size="sm" onClick={result.reload}>
            Retry
          </Button>
        </div>
      ) : null}

      <TabsContent value="posts" className="flex-1">
        <PostList
          posts={posts}
          user={user}
          loading={result.loading}
          onChange={updatePost}
          emptyIcon={Search}
          emptyTitle="No posts found"
          emptyDescription="Try another word."
        />
      </TabsContent>

      <TabsContent value="people" className="flex-1">
        {result.loading && people.length === 0 ? (
          <div className="space-y-4 px-4 py-4" aria-busy="true" aria-label="Loading people">
            {[0, 1, 2].map((i) => (
              <div key={i} className="flex items-center gap-3">
                <Skeleton className="size-10 rounded-full" />
                <div className="space-y-1.5">
                  <Skeleton className="h-4 w-32" />
                  <Skeleton className="h-3 w-24" />
                </div>
              </div>
            ))}
          </div>
        ) : people.length === 0 ? (
          <EmptyState
            icon={Users}
            title="No people found"
            description="Try a different handle or name."
          />
        ) : (
          <ul>
            {people.map((person) => (
              <li
                key={person.id}
                className="flex items-start gap-3 border-b border-rule px-4 py-3.5"
              >
                <Link
                  to={`/u/${encodeURIComponent(person.handle)}`}
                  aria-label={`View @${person.handle}`}
                  className="rounded-full focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                >
                  <UserAvatar name={person.display_name} handle={person.handle} />
                </Link>
                <div className="min-w-0 flex-1">
                  <Link
                    to={`/u/${encodeURIComponent(person.handle)}`}
                    className="font-semibold hover:underline"
                  >
                    {person.display_name}
                  </Link>
                  <p className="text-sm text-muted-foreground">@{person.handle}</p>
                  {person.bio ? (
                    <p className="mt-1 text-sm leading-5 text-ink-soft">{person.bio}</p>
                  ) : null}
                </div>
                <Link
                  to={`/u/${encodeURIComponent(person.handle)}`}
                  className={buttonVariants({ variant: 'outline', size: 'sm' })}
                >
                  View
                </Link>
              </li>
            ))}
          </ul>
        )}
      </TabsContent>
    </Tabs>
  )
}
