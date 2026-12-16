import { useState } from 'react'
import { Activity, Play, RotateCcw, StepForward } from 'lucide-react'
import { PageHeader } from '@/components/page-header'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { postForm } from '@/lib/api'
import { formatCount } from '@/lib/format'
import { useQuery } from '@/lib/use-query'
import type { SimState, UsageResponse } from '@/lib/types'

export function SimPage() {
  const sim = useQuery<SimState>('/api/sim')
  const usage = useQuery<UsageResponse>('/api/sim/usage')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function control(path: string) {
    setBusy(true)
    setError('')
    try {
      await postForm(path)
      sim.reload()
      usage.reload()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'simulation control failed')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <PageHeader title="Simulation" />

      <section className="border-b border-rule px-4 py-5" aria-labelledby="sim-state-heading">
        <div className="flex flex-wrap items-center gap-3">
          <Activity className="size-5 text-muted-foreground" aria-hidden="true" />
          <h2 id="sim-state-heading" className="sr-only">
            Engine state
          </h2>
          {sim.loading && !sim.data ? (
            <Skeleton className="h-6 w-24" />
          ) : sim.data ? (
            <Badge variant={sim.data.Running ? 'default' : 'secondary'}>
              {sim.data.Running ? 'running' : 'paused'}
            </Badge>
          ) : null}
          {sim.data ? (
            <p className="tabular flex flex-wrap gap-x-3 text-sm text-muted-foreground">
              <span>tick {formatCount(sim.data.Tick)}</span>
              <span>seed {sim.data.RNGSeed}</span>
            </p>
          ) : null}
        </div>

        {sim.error && !sim.data ? (
          <p role="alert" className="mt-3 text-sm text-destructive">
            {sim.error.message}
          </p>
        ) : null}

        <div className="mt-4 flex flex-wrap gap-2">
          {sim.data?.Running ? (
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={() => void control('/sim/pause')}
            >
              <Play className="size-4 rotate-180" aria-hidden="true" />
              Pause
            </Button>
          ) : (
            <Button
              type="button"
              disabled={busy || !sim.data}
              onClick={() => void control('/sim/resume')}
            >
              <Play className="size-4" aria-hidden="true" />
              Resume
            </Button>
          )}
          <Button
            type="button"
            variant="outline"
            disabled={busy || !sim.data}
            onClick={() => void control('/sim/step')}
          >
            <StepForward className="size-4" aria-hidden="true" />
            Step +1
          </Button>
        </div>

        {error ? (
          <p role="alert" className="mt-3 text-sm text-destructive">
            {error}
          </p>
        ) : null}

        <p className="mt-4 max-w-lg text-sm leading-6 text-muted-foreground">
          With <code className="rounded bg-muted px-1 py-0.5 font-mono text-xs">serve --sim</code>{' '}
          these drive the live engine; otherwise they change persisted state for{' '}
          <code className="rounded bg-muted px-1 py-0.5 font-mono text-xs">vopinion run</code>.
        </p>
      </section>

      <section className="px-4 py-5" aria-labelledby="token-ledger-heading">
        <div className="mb-3 flex items-center justify-between gap-3">
          <h2 id="token-ledger-heading" className="text-base font-semibold tracking-tight">
            Token ledger today
          </h2>
          {usage.data ? (
            <span className="tabular text-xs text-muted-foreground">
              {formatCount(usage.data.in)} in, {formatCount(usage.data.out)} out,{' '}
              {formatCount(usage.data.calls)} calls
            </span>
          ) : null}
        </div>

        {usage.loading && !usage.data ? (
          <div className="space-y-2" aria-busy="true" aria-label="Loading token ledger">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : usage.error && !usage.data ? (
          <div role="alert" className="flex items-center gap-3 text-sm text-destructive">
            <span>{usage.error.message}</span>
            <Button type="button" variant="outline" size="sm" onClick={usage.reload}>
              <RotateCcw className="size-3.5" aria-hidden="true" />
              Retry
            </Button>
          </div>
        ) : !usage.data || usage.data.rows.length === 0 ? (
          <p className="text-sm text-muted-foreground">No usage recorded today.</p>
        ) : (
          <div className="overflow-x-auto rounded-lg border border-rule">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>provider / model</TableHead>
                  <TableHead className="text-right">in</TableHead>
                  <TableHead className="text-right">out</TableHead>
                  <TableHead className="text-right">calls</TableHead>
                  <TableHead className="text-right">limit hits</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {usage.data.rows.map((row) => (
                  <TableRow key={row.key}>
                    <TableCell className="font-mono text-xs">{row.key}</TableCell>
                    <TableCell className="tabular text-right">{formatCount(row.in)}</TableCell>
                    <TableCell className="tabular text-right">{formatCount(row.out)}</TableCell>
                    <TableCell className="tabular text-right">{formatCount(row.calls)}</TableCell>
                    <TableCell className="tabular text-right">{formatCount(row.hits)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </section>
    </div>
  )
}
