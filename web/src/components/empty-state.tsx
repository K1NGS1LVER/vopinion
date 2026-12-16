import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'

export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
}: {
  icon?: LucideIcon
  title: string
  description?: string
  action?: ReactNode
}) {
  return (
    <section className="flex flex-col items-start gap-3 border-b border-rule px-5 py-10">
      {Icon ? <Icon className="size-6 text-muted-foreground" aria-hidden="true" /> : null}
      <div className="max-w-sm space-y-1">
        <h2 className="text-lg font-semibold tracking-tight">{title}</h2>
        {description ? <p className="text-sm text-muted-foreground">{description}</p> : null}
      </div>
      {action}
    </section>
  )
}
