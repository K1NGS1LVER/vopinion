import { AlertCircle, Activity, ArrowUpRight } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { UserAvatar } from '@/components/avatar'
import { FollowButton } from '@/components/follow-button'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { Skeleton } from '@/components/ui/skeleton'
import { useAuth } from '@/lib/auth'
import { clipText, formatCount } from '@/lib/format'
import { useQuery } from '@/lib/use-query'
import type { Account, RailResponse } from '@/lib/types'
import { cn } from '@/lib/utils'

const themes = [
  { value: 'light', label: 'Light' },
  { value: 'dim', label: 'Dim' },
  { value: 'dark', label: 'Dark' },
] as const

function RailSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="border-b border-rule px-5 py-4">
      <h2 className="mb-3 text-sm font-semibold tracking-tight">{title}</h2>
      {children}
    </section>
  )
}

export function Rail() {
  const { user } = useAuth()
  const location = useLocation()
  const rail = useQuery<RailResponse>('/api/ui/rail')
  const currentTheme = document.documentElement.dataset.theme ?? 'dim'
  const next = encodeURIComponent(location.pathname + location.search)

  function removeSuggestion(account: Account) {
    rail.setData((prev) =>
      prev ? { ...prev, suggestions: prev.suggestions.filter((a) => a.id !== account.id) } : prev,
    )
  }

  if (rail.loading && !rail.data) {
    return (
      <aside className="hidden w-80 shrink-0 border-l border-rule px-5 py-4 lg:block" aria-label="Sidebar">
        <div className="space-y-3">
          <Skeleton className="h-4 w-32" />
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
        </div>
      </aside>
    )
  }

  if (rail.error && !rail.data) {
    return (
      <aside className="hidden w-80 shrink-0 border-l border-rule px-5 py-4 lg:block" aria-label="Sidebar">
        <div role="alert" className="space-y-2 text-sm text-muted-foreground">
          <AlertCircle className="size-5 text-destructive" aria-hidden="true" />
          <p>Sidebar unavailable.</p>
          <Button type="button" variant="outline" size="sm" onClick={rail.reload}>
            Retry
          </Button>
        </div>
      </aside>
    )
  }

  const data = rail.data
  if (!data) return null

  return (
    <aside className="hidden w-80 shrink-0 border-l border-rule lg:block" aria-label="Sidebar">
      <div className="sticky top-0 max-h-dvh overflow-y-auto overscroll-contain">
        <RailSection title="What's happening">
          {data.trending.length === 0 ? (
            <p className="text-sm text-muted-foreground">No activity yet.</p>
          ) : (
            <ul className="space-y-1">
              {data.trending.map((post) => (
                <li key={post.id}>
                  <Link
                    to={`/p/${post.id}`}
                    className="-mx-2 block rounded-md px-2 py-1.5 transition-colors hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                  >
                    <span className="block text-xs text-muted-foreground">
                      @{post.author.handle}
                    </span>
                    <span className="block text-sm leading-5">
                      {clipText(post.text || 'Image post', 72)}
                    </span>
                    <span className="mt-0.5 block tabular text-xs text-muted-foreground">
                      {formatCount(post.like_count)} likes, {formatCount(post.reply_count)} replies
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </RailSection>

        <RailSection title="Who to follow">
          {data.suggestions.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              {user ? 'You follow everyone.' : 'Nothing to suggest.'}
            </p>
          ) : (
            <ul className="space-y-3">
              {data.suggestions.map((account) => (
                <li key={account.id} className="flex items-center gap-3">
                  <Link
                    to={`/u/${encodeURIComponent(account.handle)}`}
                    aria-label={`View @${account.handle}`}
                    className="rounded-full focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                  >
                    <UserAvatar name={account.display_name} handle={account.handle} size="sm" />
                  </Link>
                  <div className="min-w-0 flex-1">
                    <Link
                      to={`/u/${encodeURIComponent(account.handle)}`}
                      className="block truncate text-sm font-medium hover:underline"
                    >
                      {account.display_name}
                    </Link>
                    <span className="block truncate text-xs text-muted-foreground">
                      @{account.handle}
                    </span>
                  </div>
                  {user ? (
                    <FollowButton
                      handle={account.handle}
                      following={false}
                      onChange={(following) => {
                        if (following) removeSuggestion(account)
                      }}
                    />
                  ) : null}
                </li>
              ))}
            </ul>
          )}
        </RailSection>

        <RailSection title="Simulation">
          <div className="flex items-center gap-2 text-sm">
            <Activity className="size-4 text-muted-foreground" aria-hidden="true" />
            <Badge variant={data.sim.Running ? 'default' : 'secondary'}>
              {data.sim.Running ? 'running' : 'paused'}
            </Badge>
            <span className="tabular text-muted-foreground">
              tick {formatCount(data.sim.Tick)}
            </span>
          </div>
          <p className="mt-2 tabular text-xs text-muted-foreground">
            tokens today {formatCount(data.tokens.in)} in / {formatCount(data.tokens.out)} out
          </p>
          <Link
            to="/sim"
            className="mt-2 inline-flex items-center gap-1 text-sm font-medium text-primary hover:underline"
          >
            Open controls
            <ArrowUpRight className="size-3.5" aria-hidden="true" />
          </Link>
        </RailSection>

        <footer className="px-5 py-4 text-xs text-muted-foreground">
          <nav aria-label="API" className="flex flex-wrap gap-x-4 gap-y-2">
            <a href="/api/openapi.json" className="hover:text-foreground hover:underline">
              API
            </a>
            <a href="/api/digest" className="hover:text-foreground hover:underline">
              Digest
            </a>
            <a href="/api/events" className="hover:text-foreground hover:underline">
              Stream
            </a>
          </nav>
          <Separator className="my-3" />
          <nav aria-label="Theme" className="flex flex-wrap gap-2">
            {themes.map((theme) => (
              <a
                key={theme.value}
                href={`/theme?set=${theme.value}&next=${next}`}
                aria-current={currentTheme === theme.value ? 'true' : undefined}
                className={cn(
                  'rounded-full border border-rule px-2.5 py-1 transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
                  currentTheme === theme.value && 'bg-accent text-accent-foreground',
                )}
              >
                {theme.label}
              </a>
            ))}
          </nav>
        </footer>
      </div>
    </aside>
  )
}
