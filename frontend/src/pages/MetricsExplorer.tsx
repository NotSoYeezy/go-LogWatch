import { useState, useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid, Legend,
} from 'recharts'
import Layout from '../components/Layout'
import { metricsApi, type MetricSeries } from '../api/metrics'
import { hostsApi } from '../api/hosts'

const COMMON_METRICS = [
  'cpu.usage_percent',
  'mem.usage_percent',
  'mem.used_bytes',
  'disk.usage_percent',
  'load.1m',
  'load.5m',
  'net.bytes_sent',
  'net.bytes_recv',
]

const COLORS = ['#60a5fa', '#34d399', '#f59e0b', '#f472b6', '#a78bfa', '#fb923c', '#38bdf8', '#4ade80']

const TIME_RANGES = [
  { label: '15m', minutes: 15 },
  { label: '1h', minutes: 60 },
  { label: '6h', minutes: 360 },
  { label: '24h', minutes: 1440 },
  { label: '7d', minutes: 10080 },
]

function formatValue(v: number): string {
  if (Math.abs(v) > 1e9) return (v / 1e9).toFixed(2) + 'G'
  if (Math.abs(v) > 1e6) return (v / 1e6).toFixed(2) + 'M'
  if (Math.abs(v) > 1e3) return (v / 1e3).toFixed(2) + 'K'
  return v.toFixed(2)
}

export default function MetricsExplorer() {
  const [selectedHost, setSelectedHost] = useState('')
  const [selectedMetric, setSelectedMetric] = useState(COMMON_METRICS[0])
  const [rangeIdx, setRangeIdx] = useState(1)

  const { data: hostsData } = useQuery({
    queryKey: ['hosts'],
    queryFn: () => hostsApi.list(),
  })

  const range = TIME_RANGES[rangeIdx]
  const from = new Date(Date.now() - range.minutes * 60 * 1000).toISOString()
  const to = new Date().toISOString()

  const { data: metricsData, isLoading } = useQuery({
    queryKey: ['metrics-range-explorer', selectedHost, selectedMetric, rangeIdx],
    queryFn: () =>
      metricsApi.range({
        host: selectedHost || undefined,
        names: selectedMetric,
        from,
        to,
      }),
    refetchInterval: 30000,
  })

  const chartData = useMemo(() => {
    const series = metricsData?.series ?? []
    if (series.length === 0) return { series: [], timePoints: [] }

    // Merge all series into a flat structure for recharts
    return { series }
  }, [metricsData])

  const series: MetricSeries[] = chartData.series as MetricSeries[]

  return (
    <Layout>
      <div className="p-6 overflow-auto flex-1 space-y-4">
        <h1 className="text-xl font-semibold">Metrics Explorer</h1>

        {/* Controls */}
        <div className="flex flex-wrap gap-3 items-end">
          <div>
            <label className="text-xs text-gray-500 block mb-1">Host</label>
            <select
              value={selectedHost}
              onChange={(e) => setSelectedHost(e.target.value)}
              className="bg-gray-800 border border-gray-700 rounded px-2 py-1.5 text-sm focus:outline-none focus:border-blue-500"
            >
              <option value="">All hosts</option>
              {hostsData?.hosts.map((h) => (
                <option key={h.id} value={h.name}>{h.name}</option>
              ))}
            </select>
          </div>

          <div>
            <label className="text-xs text-gray-500 block mb-1">Metric</label>
            <select
              value={selectedMetric}
              onChange={(e) => setSelectedMetric(e.target.value)}
              className="bg-gray-800 border border-gray-700 rounded px-2 py-1.5 text-sm focus:outline-none focus:border-blue-500 min-w-48"
            >
              {COMMON_METRICS.map((m) => (
                <option key={m} value={m}>{m}</option>
              ))}
            </select>
          </div>

          <div>
            <label className="text-xs text-gray-500 block mb-1">Range</label>
            <div className="flex gap-1">
              {TIME_RANGES.map((r, i) => (
                <button
                  key={r.label}
                  onClick={() => setRangeIdx(i)}
                  className={`px-2.5 py-1.5 text-xs rounded transition-colors ${
                    i === rangeIdx
                      ? 'bg-blue-600 text-white'
                      : 'bg-gray-800 text-gray-400 hover:bg-gray-700'
                  }`}
                >
                  {r.label}
                </button>
              ))}
            </div>
          </div>
        </div>

        {/* Chart */}
        <div className="bg-gray-900 border border-gray-800 rounded-lg p-4">
          {isLoading && (
            <div className="h-64 flex items-center justify-center text-gray-600 text-sm">Loading...</div>
          )}
          {!isLoading && series.length === 0 && (
            <div className="h-64 flex flex-col items-center justify-center text-gray-600">
              <div className="text-3xl mb-2">📈</div>
              <div className="text-sm">No data for selected range</div>
            </div>
          )}
          {!isLoading && series.length > 0 && (() => {
            const allTs = series.flatMap((s) => s.points.map((p) => new Date(p.ts).getTime()))
            const xDomain: [number, number] = [Math.min(...allTs), Math.max(...allTs)]
            return (
              <ResponsiveContainer width="100%" height={320}>
                <LineChart>
                  <CartesianGrid strokeDasharray="3 3" stroke="#1f2937" />
                  <XAxis
                    dataKey="t"
                    type="number"
                    domain={xDomain}
                    scale="time"
                    tickFormatter={(v) => {
                      const d = new Date(v)
                      if (range.minutes <= 60) return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
                      return d.toLocaleDateString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
                    }}
                    stroke="#4b5563"
                    tick={{ fontSize: 11 }}
                  />
                  <YAxis
                    stroke="#4b5563"
                    tick={{ fontSize: 11 }}
                    tickFormatter={formatValue}
                    width={60}
                  />
                  <Tooltip
                    contentStyle={{ background: '#111827', border: '1px solid #374151', borderRadius: 6 }}
                    labelFormatter={(v) => new Date(v as number).toLocaleString()}
                    formatter={(v) => [formatValue(v as number), '']}
                  />
                  <Legend />
                  {series.map((s, i) => {
                    const pts = s.points.map((p) => ({ t: new Date(p.ts).getTime(), v: +p.value.toFixed(3) }))
                    return (
                      <Line
                        key={`${s.name}-${s.host_name}`}
                        data={pts}
                        type="monotone"
                        dataKey="v"
                        name={s.host_name ? `${s.name} (${s.host_name})` : s.name}
                        stroke={COLORS[i % COLORS.length]}
                        dot={false}
                        strokeWidth={1.5}
                      />
                    )
                  })}
                </LineChart>
              </ResponsiveContainer>
            )
          })()}
        </div>

        {/* Summary table */}
        {series.length > 0 && (
          <div className="rounded-lg border border-gray-800 overflow-hidden">
            <table className="w-full text-sm">
              <thead className="bg-gray-900 text-gray-500 text-xs uppercase">
                <tr>
                  <th className="px-4 py-2 text-left">Metric</th>
                  <th className="px-4 py-2 text-left">Host</th>
                  <th className="px-4 py-2 text-right">Min</th>
                  <th className="px-4 py-2 text-right">Max</th>
                  <th className="px-4 py-2 text-right">Avg</th>
                  <th className="px-4 py-2 text-right">Latest</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-800">
                {series.map((s, i) => {
                  const values = s.points.map((p) => p.value)
                  const min = Math.min(...values)
                  const max = Math.max(...values)
                  const avg = values.reduce((a, b) => a + b, 0) / values.length
                  const latest = values[values.length - 1]
                  return (
                    <tr key={i} className="hover:bg-gray-800/30">
                      <td className="px-4 py-2 font-mono text-xs" style={{ color: COLORS[i % COLORS.length] }}>
                        {s.name}
                      </td>
                      <td className="px-4 py-2 text-gray-400">{s.host_name || '—'}</td>
                      <td className="px-4 py-2 text-right text-gray-400">{formatValue(min)}</td>
                      <td className="px-4 py-2 text-right text-gray-400">{formatValue(max)}</td>
                      <td className="px-4 py-2 text-right text-gray-400">{formatValue(avg)}</td>
                      <td className="px-4 py-2 text-right font-medium">{formatValue(latest)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Layout>
  )
}
