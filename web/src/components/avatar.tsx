import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { cn } from '@/lib/utils'
import { avatarTone, initials } from '@/lib/format'

const sizes = {
  sm: 'size-8 text-[0.7rem]',
  md: 'size-10 text-xs',
  lg: 'size-12 text-sm',
  xl: 'size-20 text-xl',
} as const

export function UserAvatar({
  name,
  handle,
  size = 'md',
  className,
}: {
  name: string
  handle: string
  size?: keyof typeof sizes
  className?: string
}) {
  return (
    <Avatar className={cn('border border-rule', sizes[size], className)} aria-hidden="true">
      <AvatarFallback
        className={cn(
          `avatar-tone-${avatarTone(handle)}`,
          'font-semibold tracking-tight text-avatar-ink',
        )}
      >
        {initials(name, handle)}
      </AvatarFallback>
    </Avatar>
  )
}
