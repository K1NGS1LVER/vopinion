import { describe, expect, it, vi } from 'vitest'
import { apiGet, apiSend, ApiError, postForm } from './api'

function mockFetch(handler: (url: string, init?: RequestInit) => Response) {
  const fn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    return handler(url, init)
  })
  vi.stubGlobal('fetch', fn)
  return fn
}

describe('apiGet', () => {
  it('parses JSON and sends same-origin credentials', async () => {
    const fn = mockFetch(() => new Response(JSON.stringify({ ok: true }), { status: 200 }))
    await expect(apiGet('/api/test')).resolves.toEqual({ ok: true })
    expect(fn.mock.calls[0][1]?.credentials).toBe('same-origin')
  })

  it('throws an ApiError built from the JSON error body', async () => {
    mockFetch(() => new Response(JSON.stringify({ error: 'unknown viewer' }), { status: 404 }))
    await expect(apiGet('/api/feed')).rejects.toMatchObject({
      name: 'ApiError',
      status: 404,
      message: 'unknown viewer',
    })
  })

  it('falls back to statusText when the body is not JSON', async () => {
    mockFetch(() => new Response('bad gateway', { status: 502, statusText: 'Bad Gateway' }))
    await expect(apiGet('/api/x')).rejects.toEqual(new ApiError(502, 'Bad Gateway'))
  })
})

describe('apiSend', () => {
  it('serializes a json body and keeps custom headers', async () => {
    const fn = mockFetch(() => new Response(JSON.stringify({ id: 'p_1' }), { status: 201 }))
    await expect(
      apiSend('/api/posts', {
        method: 'POST',
        json: { text: 'hello' },
        headers: { 'X-Test': '1' },
      }),
    ).resolves.toEqual({ id: 'p_1' })

    const init = fn.mock.calls[0][1]
    expect(init?.method).toBe('POST')
    expect(init?.body).toBe(JSON.stringify({ text: 'hello' }))
    const headers = new Headers(init?.headers)
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(headers.get('X-Test')).toBe('1')
    expect(init?.credentials).toBe('same-origin')
  })

  it('throws ApiError on failures', async () => {
    mockFetch(() => new Response(JSON.stringify({ error: 'already liked' }), { status: 409 }))
    await expect(apiSend('/api/posts/p_1/like', { method: 'POST' })).rejects.toMatchObject({
      status: 409,
      message: 'already liked',
    })
  })
})

describe('postForm', () => {
  it('posts a form request and throws on failure', async () => {
    const fn = mockFetch(() => new Response(JSON.stringify({ ok: true }), { status: 200 }))
    await expect(postForm('/sim/pause')).resolves.toBeUndefined()
    expect(fn.mock.calls[0][1]?.method).toBe('POST')

    mockFetch(() => new Response(JSON.stringify({ error: 'engine not running' }), { status: 501 }))
    await expect(postForm('/sim/step')).rejects.toMatchObject({ status: 501 })
  })
})
