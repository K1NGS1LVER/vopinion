export class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function parseError(res: Response): Promise<ApiError> {
  let message = res.statusText || 'request failed'
  try {
    const data = (await res.json()) as { error?: string }
    if (data.error) message = data.error
  } catch {
    // keep status text when the body is not JSON
  }
  return new ApiError(res.status, message)
}

export async function apiGet<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, { credentials: 'same-origin', signal })
  if (!res.ok) throw await parseError(res)
  return (await res.json()) as T
}

export async function apiSend<T>(
  path: string,
  init: RequestInit & { json?: unknown } = {},
): Promise<T> {
  const headers = new Headers(init.headers)
  let body = init.body
  if (init.json !== undefined) {
    headers.set('Content-Type', 'application/json')
    body = JSON.stringify(init.json)
  }
  const res = await fetch(path, {
    credentials: 'same-origin',
    ...init,
    headers,
    body,
  })
  if (!res.ok) throw await parseError(res)
  return (await res.json()) as T
}

export async function postForm(path: string): Promise<void> {
  const res = await fetch(path, { method: 'POST', credentials: 'same-origin' })
  if (!res.ok) throw await parseError(res)
}
