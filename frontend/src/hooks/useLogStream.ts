import { useCallback, useEffect, useRef, useState } from 'react'
import { useAuthStore } from '../stores/auth'
import type { LogEntry } from '../api/logs'

const MAX_LOGS = 1000
const BASE_RETRY_MS = 1_000
const MAX_RETRY_MS = 30_000

export interface UseLogStreamResult {
  logs: LogEntry[]
  connected: boolean
  paused: boolean
  pause: () => void
  resume: () => void
  clear: () => void
}

export function useLogStream(): UseLogStreamResult {
  const [logs, setLogs] = useState<LogEntry[]>([])
  const [connected, setConnected] = useState(false)
  const [paused, setPaused] = useState(false)

  const pausedRef = useRef(false)
  const esRef = useRef<EventSource | null>(null)
  const retryCountRef = useRef(0)
  const retryTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const connect = useCallback(() => {
    // Clean up any existing connection
    if (esRef.current) {
      esRef.current.close()
      esRef.current = null
    }

    const { accessToken } = useAuthStore.getState()
    const params = new URLSearchParams()
    if (accessToken) {
      params.set('token', accessToken)
    }

    const url = `/api/v1/logs/stream?${params.toString()}`
    const es = new EventSource(url)
    esRef.current = es

    es.onopen = () => {
      setConnected(true)
      retryCountRef.current = 0
    }

    es.onmessage = (event: MessageEvent) => {
      if (pausedRef.current) return

      try {
        const entry = JSON.parse(event.data as string) as LogEntry
        setLogs((prev) => {
          const next = [entry, ...prev]
          return next.length > MAX_LOGS ? next.slice(0, MAX_LOGS) : next
        })
      } catch {
        // ignore malformed events
      }
    }

    es.onerror = () => {
      setConnected(false)
      es.close()
      esRef.current = null

      // Exponential backoff
      const delay = Math.min(
        BASE_RETRY_MS * Math.pow(2, retryCountRef.current),
        MAX_RETRY_MS,
      )
      retryCountRef.current += 1

      retryTimerRef.current = setTimeout(() => {
        connect()
      }, delay)
    }
  }, [])

  useEffect(() => {
    connect()

    return () => {
      if (retryTimerRef.current) clearTimeout(retryTimerRef.current)
      if (esRef.current) {
        esRef.current.close()
        esRef.current = null
      }
      setConnected(false)
    }
  }, [connect])

  const pause = useCallback(() => {
    pausedRef.current = true
    setPaused(true)
  }, [])

  const resume = useCallback(() => {
    pausedRef.current = false
    setPaused(false)
  }, [])

  const clear = useCallback(() => {
    setLogs([])
  }, [])

  return { logs, connected, paused, pause, resume, clear }
}
