import { ArrowLeft } from 'lucide-react'
import { Link } from 'react-router-dom'
import type { ReactNode } from 'react'

export function PageHeader({
  title,
  subtitle,
  backTo = '/',
  children,
}: {
  title: string
  subtitle?: ReactNode
  backTo?: string | null
  children?: ReactNode
}) {
  return (
    <header className="sticky top-0 z-20 border-b border-rule bg-background/90 backdrop-blur-sm">
      <div className="flex items-start gap-3 px-4 py-3">
        {backTo ? (
          <Link
            to={backTo}
            aria-label="Back to feed"
            className="mt-1 inline-flex size-9 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <ArrowLeft className="size-5" aria-hidden="true" />
          </Link>
        ) : null}
        <div className="min-w-0 flex-1">
          <h1 className="display text-2xl leading-tight">{title}</h1>
          {subtitle ? <div className="mt-1 text-sm text-muted-foreground">{subtitle}</div> : null}
        </div>
        {children}
      </div>
    </header>
  )
}
