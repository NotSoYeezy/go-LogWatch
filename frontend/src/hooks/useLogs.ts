import { useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { logsApi, type SearchParams } from '../api/logs'

function useDebounced<T>(value: T, delay: number): T {
  const [debounced, setDebounced] = useState<T>(value)

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delay)
    return () => clearTimeout(timer)
  }, [value, delay])

  return debounced
}

export interface UseLogsOptions extends SearchParams {
  enabled?: boolean
}

export function useLogs(params: UseLogsOptions) {
  const { enabled = true, ...searchParams } = params

  // Debounce the full params object (300ms) — primarily for the `q` text search
  const debouncedParams = useDebounced(searchParams, 300)

  const query = useQuery({
    queryKey: ['logs', debouncedParams],
    queryFn: ({ signal }) => {
      // React Query passes an AbortSignal; we honour it by wrapping in a
      // promise that rejects if the signal fires before the fetch resolves.
      const fetchPromise = logsApi.searchLogs(debouncedParams)

      if (!signal) return fetchPromise

      return new Promise<Awaited<typeof fetchPromise>>((resolve, reject) => {
        signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')))
        fetchPromise.then(resolve).catch(reject)
      })
    },
    enabled,
    placeholderData: (prev) => prev, // keep previous data while fetching
  })

  return query
}
