import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuthStore } from '../stores/auth'
import { useLogs } from '../hooks/useLogs'
import { useLogStream } from '../hooks/useLogStream'
import LogFilters, { type FilterState } from '../components/logs/LogFilters'
import LogTable from '../components/logs/LogTable'
import { formatISO, subHours } from 'date-fns'

const PAGE_SIZE = 100

type Mode = 'search' | 'live'

const now = new Date()
const DEFAULT_FILTERS: FilterState = {
  q: '',
  level: 'ALL',
  host: '',
  from: formatISO(subHours(now, 1)),
  to: formatISO(now),
}

export default function LogExplorer() {
  const navigate = useNavigate()
  const { user, logout } = useAuthStore()

  const [mode, setMode] = useState<Mode>('search')
  const [filters, setFilters] = useState<FilterState>(DEFAULT_FILTERS)
  const [offset, setOffset] = useState(0)

  // ── Search mode ──────────────────────────────────────────────────────────
  const searchQuery = useLogs({
    q: filters.q || undefined,
    level: filters.level === 'ALL' ? undefined : filters.level,
    host: filters.host || undefined,
    from: filters.from || undefined,
    to: filters.to || undefined,
    limit: PAGE_SIZE,
    offset,
    order: 'desc',
    enabled: mode === 'search',
  })

  // ── Live mode ─────────────────────────────────────────────────────────────
  const stream = useLogStream()

  function handleLogout() {
    logout()
    navigate('/login', { replace: true })
  }

  function handleFiltersChange(f: FilterState) {
    setFilters(f)
    setOffset(0)
  }

  function handleModeChange(m: Mode) {
    setMode(m)
    setOffset(0)
  }

  const searchLogs = searchQuery.data?.logs ?? []
  const searchTotal = searchQuery.data?.total ?? 0
  const hasMore = searchQuery.data?.has_more ?? false
  const totalPages = Math.ceil(searchTotal / PAGE_SIZE)
  const currentPage = Math.floor(offset / PAGE_SIZE) + 1

  return (
    <div className="min-h-screen bg-[#0f1117] flex flex-col">
      {/* ── Top Bar ── */}
      <header className="bg-[#1a1d27] border-b border-[#2a2d3e] sticky top-0 z-20">
        <div className="flex items-center justify-between px-4 h-14">
          {/* Logo */}
          <div className="flex items-center gap-2.5">
            <div className="w-7 h-7 rounded-md bg-blue-600 flex items-center justify-center shrink-0">
              <svg
                className="w-4 h-4 text-white"
                fill="none"
                viewBox="0 0 24 24"
                stroke="currentColor"
                strokeWidth={2}
              >
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"
                />
              </svg>
            </div>
            <span className="font-bold text-white tracking-tight">LogWatch</span>
          </div>

          {/* Mode tabs */}
          <div className="flex items-center bg-[#0f1117] border border-[#2a2d3e] rounded-lg p-0.5 gap-0.5">
            <button
              onClick={() => handleModeChange('search')}
              className={`
                px-4 py-1.5 rounded-md text-sm font-medium transition-colors
                ${mode === 'search' ? 'bg-[#1a1d27] text-white' : 'text-gray-500 hover:text-gray-300'}
              `}
            >
              Search
            </button>
            <button
              onClick={() => handleModeChange('live')}
              className={`
                inline-flex items-center gap-2 px-4 py-1.5 rounded-md text-sm font-medium transition-colors
                ${mode === 'live' ? 'bg-[#1a1d27] text-white' : 'text-gray-500 hover:text-gray-300'}
              `}
            >
              Live
              {mode === 'live' && (
                <span className={`w-1.5 h-1.5 rounded-full ${stream.connected ? 'bg-green-400 animate-pulse' : 'bg-red-500'}`} />
              )}
            </button>
          </div>

          {/* User + Logout */}
          <div className="flex items-center gap-3">
            {user && (
              <span className="text-xs text-gray-500 hidden sm:block">
                {user.name || user.email}
              </span>
            )}
            <button
              onClick={handleLogout}
              className="
                px-3 py-1.5 rounded-md text-xs font-medium
                text-gray-400 border border-[#2a2d3e]
                hover:text-white hover:border-gray-500
                transition-colors
              "
            >
              Logout
            </button>
          </div>
        </div>
      </header>

      {/* ── Main Content ── */}
      <main className="flex-1 flex flex-col px-4 py-4 gap-4">

        {/* Filters — only shown in search mode */}
        {mode === 'search' && (
          <div className="bg-[#1a1d27] border border-[#2a2d3e] rounded-xl p-4">
            <LogFilters filters={filters} onChange={handleFiltersChange} />
          </div>
        )}

        {/* Live mode controls */}
        {mode === 'live' && (
          <div className="flex items-center gap-3 flex-wrap">
            {/* LIVE badge */}
            <div className={`
              inline-flex items-center gap-1.5 px-3 py-1.5 rounded-full text-xs font-bold border
              ${stream.connected
                ? 'bg-green-900/30 border-green-700/40 text-green-400'
                : 'bg-red-900/30 border-red-700/40 text-red-400'}
            `}>
              <span className={`w-1.5 h-1.5 rounded-full ${stream.connected ? 'bg-green-400 animate-pulse' : 'bg-red-500'}`} />
              {stream.connected ? 'LIVE' : 'DISCONNECTED'}
            </div>

            {/* Pause/Resume */}
            <button
              onClick={stream.paused ? stream.resume : stream.pause}
              className="
                inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium
                bg-[#1a1d27] border border-[#2a2d3e] text-gray-400
                hover:text-white hover:bg-[#252840] transition-colors
              "
            >
              {stream.paused ? (
                <>
                  <svg className="w-3.5 h-3.5" fill="currentColor" viewBox="0 0 24 24">
                    <path d="M8 5v14l11-7z" />
                  </svg>
                  Resume
                </>
              ) : (
                <>
                  <svg className="w-3.5 h-3.5" fill="currentColor" viewBox="0 0 24 24">
                    <path d="M6 19h4V5H6v14zm8-14v14h4V5h-4z" />
                  </svg>
                  Pause
                </>
              )}
            </button>

            {/* Clear */}
            <button
              onClick={stream.clear}
              className="
                inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium
                bg-[#1a1d27] border border-[#2a2d3e] text-gray-400
                hover:text-white hover:bg-[#252840] transition-colors
              "
            >
              <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
              </svg>
              Clear
            </button>

            <span className="text-xs text-gray-600 ml-auto">
              {stream.logs.length} events (capped at 1,000)
              {stream.paused && ' · Paused'}
            </span>
          </div>
        )}

        {/* Table */}
        <div className="bg-[#1a1d27] border border-[#2a2d3e] rounded-xl overflow-hidden flex-1 min-h-0">
          {mode === 'search' ? (
            <>
              <LogTable logs={searchLogs} loading={searchQuery.isLoading} />

              {/* Pagination footer */}
              {searchTotal > 0 && (
                <div className="flex items-center justify-between px-4 py-3 border-t border-[#2a2d3e]">
                  <span className="text-xs text-gray-600">
                    {searchTotal.toLocaleString()} total logs · Page {currentPage}
                    {totalPages > 1 && ` of ${totalPages}`}
                  </span>
                  <div className="flex gap-2">
                    <button
                      onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
                      disabled={offset === 0}
                      className="
                        px-3 py-1.5 rounded-md text-xs font-medium
                        bg-[#0f1117] border border-[#2a2d3e] text-gray-400
                        hover:text-white hover:bg-[#1a1d27]
                        disabled:opacity-40 disabled:cursor-not-allowed
                        transition-colors
                      "
                    >
                      Prev
                    </button>
                    <button
                      onClick={() => setOffset(offset + PAGE_SIZE)}
                      disabled={!hasMore}
                      className="
                        px-3 py-1.5 rounded-md text-xs font-medium
                        bg-[#0f1117] border border-[#2a2d3e] text-gray-400
                        hover:text-white hover:bg-[#1a1d27]
                        disabled:opacity-40 disabled:cursor-not-allowed
                        transition-colors
                      "
                    >
                      Next
                    </button>
                  </div>
                </div>
              )}

              {searchQuery.isError && (
                <div className="px-4 py-3 border-t border-[#2a2d3e] text-xs text-red-400">
                  Error loading logs: {(searchQuery.error as Error).message}
                </div>
              )}
            </>
          ) : (
            <LogTable logs={stream.logs} />
          )}
        </div>
      </main>
    </div>
  )
}
