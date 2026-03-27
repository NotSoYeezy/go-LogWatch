import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { logsApi } from '../../api/logs'
import { subMinutes, subHours, subDays, formatISO } from 'date-fns'

export type Level = 'ALL' | 'DEBUG' | 'INFO' | 'WARN' | 'ERROR' | 'FATAL'

export interface FilterState {
  q: string
  level: Level
  host: string
  from: string
  to: string
}

interface Props {
  filters: FilterState
  onChange: (filters: FilterState) => void
}

const LEVELS: Level[] = ['ALL', 'DEBUG', 'INFO', 'WARN', 'ERROR', 'FATAL']

const LEVEL_STYLES: Record<Level, string> = {
  ALL: 'bg-gray-700 text-gray-200 border-gray-600 hover:bg-gray-600',
  DEBUG: 'bg-gray-700 text-gray-300 border-gray-600 hover:bg-gray-600',
  INFO: 'bg-blue-900/60 text-blue-300 border-blue-700/50 hover:bg-blue-800/60',
  WARN: 'bg-yellow-900/50 text-yellow-300 border-yellow-700/50 hover:bg-yellow-800/50',
  ERROR: 'bg-red-900/50 text-red-300 border-red-700/50 hover:bg-red-800/50',
  FATAL: 'bg-red-950 text-red-200 border-red-800/50 hover:bg-red-900',
}

const LEVEL_ACTIVE: Record<Level, string> = {
  ALL: 'bg-gray-500 text-white border-gray-400',
  DEBUG: 'bg-gray-500 text-white border-gray-400',
  INFO: 'bg-blue-600 text-white border-blue-500',
  WARN: 'bg-yellow-600 text-white border-yellow-500',
  ERROR: 'bg-red-600 text-white border-red-500',
  FATAL: 'bg-red-800 text-white border-red-700',
}

type TimeRange = '15m' | '1h' | '6h' | '24h' | '7d' | 'custom'

const TIME_RANGES: { label: string; value: TimeRange }[] = [
  { label: 'Last 15m', value: '15m' },
  { label: 'Last 1h', value: '1h' },
  { label: 'Last 6h', value: '6h' },
  { label: 'Last 24h', value: '24h' },
  { label: 'Last 7d', value: '7d' },
]

function getRange(range: TimeRange): { from: string; to: string } {
  const now = new Date()
  const to = formatISO(now)
  switch (range) {
    case '15m': return { from: formatISO(subMinutes(now, 15)), to }
    case '1h':  return { from: formatISO(subHours(now, 1)), to }
    case '6h':  return { from: formatISO(subHours(now, 6)), to }
    case '24h': return { from: formatISO(subHours(now, 24)), to }
    case '7d':  return { from: formatISO(subDays(now, 7)), to }
    default:    return { from: '', to: '' }
  }
}

export default function LogFilters({ filters, onChange }: Props) {
  const [selectedRange, setSelectedRange] = useState<TimeRange>('1h')

  const { data: hostsData } = useQuery({
    queryKey: ['hosts'],
    queryFn: () => logsApi.listHosts(),
    staleTime: 60_000,
  })

  // Apply initial time range on mount
  useEffect(() => {
    const range = getRange('1h')
    onChange({ ...filters, from: range.from, to: range.to })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  function handleRangeClick(range: TimeRange) {
    setSelectedRange(range)
    const { from, to } = getRange(range)
    onChange({ ...filters, from, to })
  }

  function handleLevelClick(level: Level) {
    onChange({ ...filters, level })
  }

  return (
    <div className="space-y-3">
      {/* Row 1: Search input + Host dropdown */}
      <div className="flex gap-2 flex-wrap">
        {/* Search */}
        <div className="relative flex-1 min-w-[200px]">
          <div className="absolute inset-y-0 left-3 flex items-center pointer-events-none text-gray-500">
            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
            </svg>
          </div>
          <input
            type="text"
            placeholder="Search logs…"
            value={filters.q}
            onChange={(e) => onChange({ ...filters, q: e.target.value })}
            className="
              w-full pl-9 pr-3.5 py-2 rounded-lg text-sm
              bg-[#1a1d27] border border-[#2a2d3e]
              text-gray-100 placeholder-gray-600
              focus:outline-none focus:ring-2 focus:ring-blue-600/40 focus:border-blue-600
              transition-colors
            "
          />
        </div>

        {/* Host dropdown */}
        <select
          value={filters.host}
          onChange={(e) => onChange({ ...filters, host: e.target.value })}
          className="
            px-3 py-2 rounded-lg text-sm min-w-[140px]
            bg-[#1a1d27] border border-[#2a2d3e]
            text-gray-300
            focus:outline-none focus:ring-2 focus:ring-blue-600/40 focus:border-blue-600
            transition-colors
          "
        >
          <option value="">All hosts</option>
          {hostsData?.hosts.map((h) => (
            <option key={h.id} value={h.name}>
              {h.name}
            </option>
          ))}
        </select>
      </div>

      {/* Row 2: Level chips + Time range */}
      <div className="flex flex-wrap gap-2 items-center">
        {/* Level chips */}
        <div className="flex gap-1 flex-wrap">
          {LEVELS.map((lvl) => {
            const isActive = filters.level === lvl
            return (
              <button
                key={lvl}
                onClick={() => handleLevelClick(lvl)}
                className={`
                  px-2.5 py-1 rounded-md text-xs font-medium border transition-colors
                  ${isActive ? LEVEL_ACTIVE[lvl] : LEVEL_STYLES[lvl]}
                `}
              >
                {lvl}
              </button>
            )
          })}
        </div>

        <div className="w-px h-5 bg-[#2a2d3e] mx-1 hidden sm:block" />

        {/* Time range buttons */}
        <div className="flex gap-1 flex-wrap">
          {TIME_RANGES.map(({ label, value }) => (
            <button
              key={value}
              onClick={() => handleRangeClick(value)}
              className={`
                px-2.5 py-1 rounded-md text-xs font-medium border transition-colors
                ${
                  selectedRange === value
                    ? 'bg-blue-600 text-white border-blue-500'
                    : 'bg-[#1a1d27] text-gray-400 border-[#2a2d3e] hover:bg-[#252840] hover:text-gray-200'
                }
              `}
            >
              {label}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
