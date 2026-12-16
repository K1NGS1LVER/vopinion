import { act, renderHook, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { useQuery } from './use-query'

function stubFetch(
  handler: (url: string, signal?: AbortSignal | null) => Promise<Response> | Response,
) {

  const fn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    return handler(url, init?.signal)
  })
  vi.stubGlobal('fetch', fn)
  return fn
}

describe('useQuery', () => {
  it('loads data and reloads on demand', async () => {
    let n = 0
    const fn = stubFetch(() => {
      n += 1
      return new Response(JSON.stringify({ n }), { status: 200 })
    })
    const { result } = renderHook(() => useQuery<{ n: number }>('/api/one'))
    expect(result.current.loading).toBe(true)
    await waitFor(() => expect(result.current.data).toEqual({ n: 1 }))
    expect(result.current.loading).toBe(false)
    expect(result.current.error).toBeNull()
    act(() => result.current.reload())
    await waitFor(() => expect(result.current.data).toEqual({ n: 2 }))
    expect(fn).toHaveBeenCalledTimes(2)
  })

  it('does not fetch when the path is null', () => {
    const fn = stubFetch(() => new Response(JSON.stringify({ ok: true }), { status: 200 }))
    const { result } = renderHook(() => useQuery<{ ok: boolean }>(null))
    expect(result.current.loading).toBe(false)
    expect(result.current.data).toBeNull()
    expect(fn).not.toHaveBeenCalled()
  })

  it('maps errors to ApiError and keeps prior data on reload failure', async () => {
    let calls = 0
    stubFetch(() => {
      calls += 1
      if (calls === 1) return new Response(JSON.stringify({ ok: true }), { status: 200 })
      return new Response(JSON.stringify({ error: 'gone' }), { status: 500 })
    })
    const { result } = renderHook(() => useQuery<{ ok: boolean }>('/api/one'))
    await waitFor(() => expect(result.current.data).toEqual({ ok: true }))
    act(() => result.current.reload())
    await waitFor(() => expect(result.current.error?.message).toBe('gone'))
    expect(result.current.error?.status).toBe(500)
    expect(result.current.data).toEqual({ ok: true })
  })

  it('aborts the previous request and clears data when the path changes', async () => {
    const captured = { signal: null as AbortSignal | null }
    stubFetch((url, signal) => {
      if (url === '/api/one') {
        captured.signal = signal ?? null
        return new Promise<Response>(() => {})
      }
      return new Response(JSON.stringify({ path: url }), { status: 200 })
    })
    const { result, rerender } = renderHook(
      ({ path }: { path: string }) => useQuery<{ path: string }>(path),
      { initialProps: { path: '/api/one' } },
    )
    await waitFor(() => expect(captured.signal).not.toBeNull())
    rerender({ path: '/api/two' })
    await waitFor(() => expect(result.current.data).toEqual({ path: '/api/two' }))
    expect(captured.signal?.aborted).toBe(true)
  })

  it('updates data through setData', async () => {
    stubFetch(() => new Response(JSON.stringify({ value: 1 }), { status: 200 }))
    const { result } = renderHook(() => useQuery<{ value: number }>('/api/one'))
    await waitFor(() => expect(result.current.data).toEqual({ value: 1 }))
    act(() => result.current.setData((prev) => ({ value: (prev?.value ?? 0) + 1 })))
    expect(result.current.data).toEqual({ value: 2 })
  })

  it('wraps non-ApiError failures', async () => {
    stubFetch(() => Promise.reject(new Error('offline')))
    const { result } = renderHook(() => useQuery('/api/one'))
    await waitFor(() => expect(result.current.error?.message).toBe('offline'))
    expect(result.current.error?.status).toBe(0)
  })
})
