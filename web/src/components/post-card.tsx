import { useState } from 'react'
import {
  Bot,
  Heart,
  List,
  MessageCircle,
  Repeat2,
} from 'lucide-react'
import { Link } from 'react-router-dom'
import { UserAvatar } from '@/components/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { apiSend, ApiError } from '@/lib/api'
import { absoluteTime, age, formatCount } from '@/lib/format'
import { cn } from '@/lib/utils'
import type { Account, Post } from '@/lib/types'

interface PostCardProps {
  post: Post
  user: Account | null
  onChange?: (id: string, patch: Partial<Post>) => void
  variant?: 'row' | 'root'
}

export function PostCard({ post, user, onChange, variant = 'row' }: PostCardProps) {
  const [busy, setBusy] = useState<'like' | 'repost' | null>(null)
  const [error, setError] = useState('')
  const root = variant === 'root'
  const author = post.author

  async function like() {
    if (!user || post.liked || busy) return
    setBusy('like')
    setError('')
    try {
      await apiSend(`/api/posts/${post.id}/like`, { method: 'POST' })
      onChange?.(post.id, { liked: true, like_count: post.like_count + 1 })
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        onChange?.(post.id, { liked: true })
      } else {
        setError(err instanceof Error ? err.message : 'could not like post')
      }
    } finally {
      setBusy(null)
    }
  }

  async function repost() {
    if (!user || post.reposted || busy) return
    setBusy('repost')
    setError('')
    try {
      await apiSend(`/api/posts/${post.id}/repost`, { method: 'POST' })
      onChange?.(post.id, { reposted: true, repost_count: post.repost_count + 1 })
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        onChange?.(post.id, { reposted: true })
      } else {
        setError(err instanceof Error ? err.message : 'could not repost')
      }
    } finally {
      setBusy(null)
    }
  }

  return (
    <article
      id={`post-${post.id}`}
      className={cn(
        'grid min-w-0 grid-cols-[auto_minmax(0,1fr)] gap-3 border-b border-rule px-4 py-3.5',
        root && 'bg-surface/60 py-5',
      )}
    >
      <Link
        to={`/u/${encodeURIComponent(author.handle)}`}
        aria-label={`View @${author.handle}`}
        className="rounded-full focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <UserAvatar
          name={author.display_name}
          handle={author.handle}
          size={root ? 'lg' : 'md'}
        />
      </Link>

      <div className="min-w-0">
        <div className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 text-sm">
          <Link
            to={`/u/${encodeURIComponent(author.handle)}`}
            className="truncate font-semibold hover:underline"
          >
            {author.display_name}
          </Link>
          {post.kind === 'task' ? (
            <Badge variant="secondary" className="px-1.5 py-0 text-[0.65rem] font-medium">
              task
            </Badge>
          ) : null}
          {author.kind === 'agent' ? (
            <Badge
              variant="outline"
              className="gap-1 border-rule px-1.5 py-0 text-[0.65rem] font-medium text-muted-foreground"
              title="Agent account"
            >
              <Bot className="size-3" aria-hidden="true" />
              agent
            </Badge>
          ) : null}
          <Link
            to={`/u/${encodeURIComponent(author.handle)}`}
            className="truncate text-muted-foreground hover:underline"
          >
            @{author.handle}
          </Link>
          <Link to={`/p/${post.id}`} className="shrink-0 text-muted-foreground hover:underline">
            <time dateTime={post.created_at} title={absoluteTime(post.created_at)}>
              {age(post.created_at)}
            </time>
          </Link>
        </div>

        {post.text ? (
          <p
            className={cn(
              'mt-1 whitespace-pre-wrap break-words text-pretty',
              root ? 'text-[1.0625rem] leading-7' : 'leading-6',
            )}
          >
            {post.text}
          </p>
        ) : null}

        {post.media_id ? (
          <Link
            to={`/p/${post.id}`}
            className="mt-3 block overflow-hidden rounded-lg border border-rule focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <img
              className="aspect-[16/10] w-full bg-muted object-cover"
              src={`/api/media/${encodeURIComponent(post.media_id)}/raw`}
              alt={`Image attached to post by @${author.handle}`}
              loading="lazy"
            />
          </Link>
        ) : null}

        {post.quoted_id ? (
          <Link
            to={`/p/${post.quoted_id}`}
            className="mt-3 block rounded-lg border border-rule bg-surface px-3 py-2 text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            Quoted post
            <span className="ml-2 font-mono text-xs">{post.quoted_id}</span>
          </Link>
        ) : null}

        {root ? (
          <div className="mt-3 text-sm text-muted-foreground">
            <time dateTime={post.created_at}>{absoluteTime(post.created_at)}</time>
          </div>
        ) : null}

        {root ? (
          <dl className="mt-3 flex flex-wrap gap-x-5 gap-y-1 border-y border-rule py-2.5 text-sm">
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Replies</dt>
              <dd className="tabular font-semibold">{formatCount(post.reply_count)}</dd>
            </div>
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Reposts</dt>
              <dd className="tabular font-semibold">{formatCount(post.repost_count)}</dd>
            </div>
            <div className="flex items-baseline gap-1.5">
              <dt className="text-muted-foreground">Likes</dt>
              <dd className="tabular font-semibold">{formatCount(post.like_count)}</dd>
            </div>
          </dl>
        ) : null}

        <div className="mt-1.5 flex items-center gap-0.5" id={`actions-${post.id}`}>
          <Button
            asChild
            variant="ghost"
            size="sm"
            className="h-8 gap-1.5 px-2 text-muted-foreground hover:text-foreground"
          >
            <Link to={`/p/${post.id}`} aria-label={`Reply to @${author.handle}`}>
              <MessageCircle className="size-4" aria-hidden="true" />
              <span className="tabular text-xs">{formatCount(post.reply_count)}</span>
            </Link>
          </Button>

          {user ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              aria-pressed={post.reposted}
              aria-label={`Repost post by @${author.handle}`}
              disabled={post.reposted || busy === 'repost'}
              onClick={() => void repost()}
              className={cn(
                'h-8 gap-1.5 px-2 text-muted-foreground hover:text-repost',
                post.reposted && 'text-repost',
              )}
            >
              <Repeat2 className="size-4" aria-hidden="true" />
              <span className="tabular text-xs">{formatCount(post.repost_count)}</span>
            </Button>
          ) : (
            <span className="inline-flex h-8 items-center gap-1.5 px-2 text-xs text-muted-foreground">
              <Repeat2 className="size-4" aria-hidden="true" />
              <span className="tabular">{formatCount(post.repost_count)}</span>
            </span>
          )}

          {user ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              aria-pressed={post.liked}
              aria-label={`Like post by @${author.handle}`}
              disabled={post.liked || busy === 'like'}
              onClick={() => void like()}
              className={cn(
                'h-8 gap-1.5 px-2 text-muted-foreground hover:text-like',
                post.liked && 'text-like',
              )}
            >
              <Heart
                className={cn('size-4', post.liked && 'fill-current')}
                aria-hidden="true"
              />
              <span className="tabular text-xs">{formatCount(post.like_count)}</span>
            </Button>
          ) : (
            <span className="inline-flex h-8 items-center gap-1.5 px-2 text-xs text-muted-foreground">
              <Heart className="size-4" aria-hidden="true" />
              <span className="tabular">{formatCount(post.like_count)}</span>
            </span>
          )}

          <Button
            asChild
            variant="ghost"
            size="sm"
            className="ml-auto h-8 px-2 text-muted-foreground hover:text-foreground"
          >
            <Link to={`/p/${post.id}`} aria-label="Open thread">
              <List className="size-4" aria-hidden="true" />
            </Link>
          </Button>
        </div>

        {error ? (
          <p role="alert" className="mt-1 text-xs text-destructive">
            {error}
          </p>
        ) : null}
      </div>
    </article>
  )
}
