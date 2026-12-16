import { useEffect, useId, useRef, useState } from 'react'
import { UserAvatar } from '@/components/avatar'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { apiSend } from '@/lib/api'
import { cn } from '@/lib/utils'
import type { Account, Post } from '@/lib/types'

const MAX_LENGTH = 280

export function ComposeBox({
  user,
  placeholder = 'What is happening?!',
  submitLabel = 'Post',
  parentId,
  autoFocus = false,
  onPosted,
}: {
  user: Account
  placeholder?: string
  submitLabel?: string
  parentId?: string
  autoFocus?: boolean
  onPosted: (post: Post) => void
}) {
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const inputId = useId()
  const textareaRef = useRef<HTMLTextAreaElement>(null)

  useEffect(() => {
    const el = textareaRef.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${Math.min(el.scrollHeight, 240)}px`
  }, [text])

  const remaining = MAX_LENGTH - text.length
  const canSubmit = text.trim().length > 0 && !busy

  async function submit() {
    if (!canSubmit) return
    setBusy(true)
    setError('')
    try {
      const post = await apiSend<Post>('/api/posts', {
        method: 'POST',
        json: { text, parent_id: parentId ?? '' },
      })
      setText('')
      onPosted(post)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not publish post')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form
      className="grid grid-cols-[auto_minmax(0,1fr)] gap-3 border-b border-rule px-4 py-3.5"
      onSubmit={(event) => {
        event.preventDefault()
        void submit()
      }}
    >
      <UserAvatar name={user.display_name} handle={user.handle} />
      <div className="min-w-0">
        <label htmlFor={inputId} className="sr-only">
          {placeholder}
        </label>
        <Textarea
          ref={textareaRef}
          id={inputId}
          value={text}
          rows={1}
          maxLength={MAX_LENGTH}
          placeholder={placeholder}
          autoFocus={autoFocus}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
              event.preventDefault()
              void submit()
            }
          }}
          className="min-h-12 resize-none border-0 bg-transparent px-0 py-1 text-base shadow-none focus-visible:ring-0 dark:bg-transparent"
        />
        <div className="mt-2 flex items-center justify-between gap-3">
          <span className="truncate text-xs text-muted-foreground">
            Replying as @{user.handle}
          </span>
          <div className="flex items-center gap-3">
            <span
              className={cn(
                'tabular text-xs text-muted-foreground',
                remaining <= 20 && 'text-destructive',
              )}
              aria-label={`${remaining} characters remaining`}
            >
              {remaining}
            </span>
            <Button type="submit" size="sm" disabled={!canSubmit}>
              {busy ? 'Posting…' : submitLabel}
            </Button>
          </div>
        </div>
        {error ? (
          <p role="alert" className="mt-2 text-sm text-destructive">
            {error}
          </p>
        ) : null}
      </div>
    </form>
  )
}
