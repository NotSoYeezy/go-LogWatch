import { Fragment, useState } from 'react'
import { formatDistanceToNowStrict, format } from 'date-fns'
import type { LogEntry } from '../../api/logs'
import LogRow from './LogRow'

interface Props {
  logs: LogEntry[]
  loading?: boolean
}

type LevelStyle = {
  badge: string
  row: string
}

const LEVEL_STYLES: Record<string, LevelStyle> = {
  DEBUG: {
    badge: 'bg-gray-700 text-gray-400 border border-gray-600',
    row: '',
  },
  INFO: {
    badge: 'bg-blue-900/50 text-blue-300 border border-blue-700/40',
    row: '',
  },
  WARN: {
    badge: 'bg-yellow-900/50 text-yellow-300 border border-yellow-700/40',
    row: 'bg-yellow-950/10',
  },
  ERROR: {
    badge: 'bg-red-900/50 text-red-300 border border-red-700/40',
    row: 'bg-red-950/10',
  },
  FATAL: {
    badge: 'bg-red-950 text-red-200 border border-red-800/50',
    row: 'bg-red-950/20',
  },
}

function levelStyle(level: string): LevelStyle {
  return LEVEL_STYLES[level?.toUpperCase()] ?? {
    badge: 'bg-gray-700 text-gray-400 border border-gray-600',
    row: '',
  }
}

function formatTs(ts: string): { relative: string; absolute: string } {
  try {
    const d = new Date(ts)
    return {
      relative: formatDistanceToNowStrict(d, { addSuffix: true }),
      absolute: format(d, 'yyyy-MM-dd HH:mm:ss'),
    }
  } catch {
    return { relative: ts, absolute: ts }
  }
}

function truncate(str: string, maxLen: number): string {
  if (str.length <= maxLen) return str
  return str.slice(0, maxLen) + '…'
}

export default function LogTable({ logs, loading }: Props) {
  const [expandedKey, setExpandedKey] = useState<string | null>(null)

  if (!loading && logs.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center py-20 text-center">
        <div className="w-16 h-16 rounded-full bg-[#1a1d27] border border-[#2a2d3e] flex items-center justify-center mb-4">
          <svg
            className="w-8 h-8 text-gray-600"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            strokeWidth={1.5}
          >
            <path
              strokeLinecap="round"
              strokeLinejoin="round"
              d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"
            />
          </svg>
        </div>
        <p className="text-gray-500 text-sm">No logs found</p>
        <p className="text-gray-600 text-xs mt-1">Try adjusting your filters or time range</p>
      </div>
    )
  }

  return (
    <div className="overflow-x-auto">
      <table className="w-full text-sm border-separate border-spacing-0">
        <thead>
          <tr className="sticky top-0 z-10">
            <th className="px-3 py-2.5 text-left text-xs font-medium text-gray-500 uppercase tracking-wider bg-[#0f1117] border-b border-[#2a2d3e] w-40">
              Time
            </th>
            <th className="px-3 py-2.5 text-left text-xs font-medium text-gray-500 uppercase tracking-wider bg-[#0f1117] border-b border-[#2a2d3e] w-20">
              Level
            </th>
            <th className="px-3 py-2.5 text-left text-xs font-medium text-gray-500 uppercase tracking-wider bg-[#0f1117] border-b border-[#2a2d3e] w-32">
              Host
            </th>
            <th className="px-3 py-2.5 text-left text-xs font-medium text-gray-500 uppercase tracking-wider bg-[#0f1117] border-b border-[#2a2d3e] w-28">
              Source
            </th>
            <th className="px-3 py-2.5 text-left text-xs font-medium text-gray-500 uppercase tracking-wider bg-[#0f1117] border-b border-[#2a2d3e]">
              Message
            </th>
          </tr>
        </thead>
        <tbody>
          {loading && logs.length === 0 && (
            <tr>
              <td colSpan={5} className="py-12 text-center text-gray-600 text-sm">
                <div className="inline-flex items-center gap-2">
                  <svg className="animate-spin w-4 h-4 text-blue-500" viewBox="0 0 24 24" fill="none">
                    <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" />
                    <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
                  </svg>
                  Loading…
                </div>
              </td>
            </tr>
          )}

          {logs.map((log, idx) => {
            const key = `${log.ts}-${log.host_id}-${idx}`
            const isExpanded = expandedKey === key
            const { badge, row } = levelStyle(log.level)
            const { relative, absolute } = formatTs(log.ts)

            return (
              <Fragment key={key}>
                <tr
                  onClick={() => setExpandedKey(isExpanded ? null : key)}
                  className={`
                    group cursor-pointer
                    border-b border-[#1e2130]
                    hover:bg-[#1a1d27]
                    ${row}
                    ${isExpanded ? 'bg-[#1a1d27]' : ''}
                    transition-colors
                  `}
                >
                  {/* Time */}
                  <td className="px-3 py-2 font-mono text-xs text-gray-500 whitespace-nowrap">
                    <span title={absolute}>{relative}</span>
                  </td>

                  {/* Level */}
                  <td className="px-3 py-2">
                    <span className={`inline-block px-1.5 py-0.5 rounded text-xs font-medium font-mono ${badge}`}>
                      {log.level?.toUpperCase() ?? '?'}
                    </span>
                  </td>

                  {/* Host */}
                  <td className="px-3 py-2 text-gray-400 text-xs font-mono truncate max-w-[8rem]">
                    <span title={log.host_name}>{truncate(log.host_name || log.host_id, 18)}</span>
                  </td>

                  {/* Source */}
                  <td className="px-3 py-2 text-gray-500 text-xs font-mono truncate max-w-[7rem]">
                    <span title={log.source}>{truncate(log.source, 16)}</span>
                  </td>

                  {/* Message */}
                  <td className="px-3 py-2 text-gray-300 font-mono text-xs">
                    <span className="line-clamp-1">{truncate(log.message, 200)}</span>
                  </td>
                </tr>

                {isExpanded && (
                  <LogRow
                    log={log}
                    onClose={() => setExpandedKey(null)}
                  />
                )}
              </Fragment>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
