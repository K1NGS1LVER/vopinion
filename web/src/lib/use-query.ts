import { useCallback, useEffect, useRef, useState } from 'react'
import { apiGet, ApiError } from './api'

interface QueryState<T> {
  data: T | null
  error: ApiError | null
  loading: boolean
}

export function useQuery<T>(path: string | null) {
  const [state, setState] = useState<QueryState<T>>({
    data: null,
    error: null,
    loading: path !== null,
  })
  const [version, setVersion] = useState(0)
  const lastPath = useRef<string | null>(path)

  useEffect(() => {
    if (lastPath.current !== path) {
      lastPath.current = path
      setState({ data: null, error: null, loading: path !== null })
    }
    if (!path) return
    const controller = new AbortController()
    setState((prev) => ({ ...prev, loading: true, error: null }))
    apiGet<T>(path, controller.signal)
      .then((data) => {
        if (!controller.signal.aborted) {
          setState({ data, error: null, loading: false })
        }
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return
        const error =
          err instanceof ApiError
            ? err
            : new ApiError(0, err instanceof Error ? err.message : 'request failed')
        setState((prev) => ({ ...prev, error, loading: false }))
      })
    return () => controller.abort()
  }, [path, version])

  const reload = useCallback(() => setVersion((v) => v + 1), [])
  const setData = useCallback((updater: (prev: T | null) => T | null) => {
    setState((prev) => ({ ...prev, data: updater(prev.data) }))
  }, [])

  return { ...state, reload, setData }
}
