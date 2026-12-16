import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { apiSend } from '@/lib/api'

export function FollowButton({
  handle,
  following,
  onChange,
}: {
  handle: string
  following: boolean
  onChange: (following: boolean) => void
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function toggle() {
    setBusy(true)
    setError('')
    try {
      await apiSend(`/api/accounts/${encodeURIComponent(handle)}/follow`, {
        method: following ? 'DELETE' : 'POST',
      })
      onChange(!following)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'could not update follow')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col items-end gap-1">
      <Button
        type="button"
        size="sm"
        variant={following ? 'outline' : 'default'}
        disabled={busy}
        onClick={() => void toggle()}
        className="min-w-20"
      >
        {busy ? 'Saving…' : following ? 'Following' : 'Follow'}
      </Button>
      {error ? (
        <span role="alert" className="text-xs text-destructive">
          {error}
        </span>
      ) : null}
    </div>
  )
}
