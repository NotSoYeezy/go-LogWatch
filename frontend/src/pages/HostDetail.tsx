import { useQuery } from '@tanstack/react-query'
import { useParams, Link } from 'react-router-dom'
import { formatDistanceToNow } from 'date-fns'
import {
  LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid,
} from 'recharts'
import Layout from '../components/Layout'
import { hostsApi } from '../api/hosts'
import { metricsApi, type MetricSeries } from '../api/metrics'
import { checksApi, type CheckResult } from '../api/checks'

const METRIC_COLORS = ['#60a5fa', '#34d399', '#f59e0b', '#f472b6', '#a78bfa']

function SparkCard({ series, label, unit = '' }: { series: MetricSeries | undefined; label: string; unit?: string }) {
  if (!series || series.points.length === 0) {
    return (
      <div className="bg-gray-900 border border-gray-800 rounded-lg p-4">
        <div className="text-xs text-gray-500 mb-1">{label}</div>
        <div className="text-2xl font-bold text-gray-600">—</div>
      </div>
    )
  }

  const latest = series.points[series.points.length - 1]?.value ?? 0
  const data = series.points.slice(-60).map((p) => ({
    t: new Date(p.ts).getTime(),
    v: +p.value.toFixed(2),
  }))

  return (
    <div className="bg-gray-900 border border-gray-800 rounded-lg p-4">
      <div className="text-xs text-gray-500 mb-1">{label}</div>
      <div className="text-2xl font-bold">
        {latest.toFixed(1)}{unit}
      </div>
      <div className="mt-2 h-16">
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={data}>
            <Line type="monotone" dataKey="v" stroke="#60a5fa" dot={false} strokeWidth={1.5} />
            <Tooltip
              contentStyle={{ background: '#1f2937', border: '1px solid #374151', borderRadius: 6 }}
              labelStyle={{ display: 'none' }}
              formatter={(v) => [`${v}${unit}`, '']}
            />
          </LineChart>
        </ResponsiveContainer>
      </div>
    </div>
  )
}

const checkStatusColor: Record<string, string> = {
  ok: 'text-green-400',
  warn: 'text-yellow-400',
  fail: 'text-red-400',
}

export default function HostDetail() {
  const { id } = useParams<{ id: string }>()

  const { data: hostsData } = useQuery({
    queryKey: ['hosts'],
    queryFn: () => hostsApi.list(),
  })
  const host = hostsData?.hosts.find((h) => h.id === id)

  // Stable ref so the query key doesn't change on every render.
  // The actual from/to are recomputed inside queryFn on each refetch.
  const RANGE_MINUTES = 30

  const { data: metricsData } = useQuery({
    queryKey: ['metrics-range', id, RANGE_MINUTES],
    queryFn: () =>
      metricsApi.range({
        host: host?.name,
        names: 'cpu.usage_percent,mem.usage_percent,disk.usage_percent,load.1m',
        from: new Date(Date.now() - RANGE_MINUTES * 60 * 1000).toISOString(),
        to: new Date().toISOString(),
      }),
    enabled: !!host,
    refetchInterval: 10000,
  })

  const { data: checksData } = useQuery({
    queryKey: ['checks', id],
    queryFn: () => checksApi.results(id),
    enabled: !!host,
    refetchInterval: 30000,
  })

  const findSeries = (name: string) =>
    metricsData?.series.find((s) => s.name === name && s.host_name === host?.name)

  const checks: CheckResult[] = checksData?.results ?? []

  if (!host) {
    return (
      <Layout>
        <div className="p-6 text-gray-500 text-sm">
          {hostsData ? 'Host not found.' : 'Loading...'}
        </div>
      </Layout>
    )
  }

  const statusColor: Record<string, string> = {
    ACTIVE: 'text-green-400',
    WARNING: 'text-yellow-400',
    DEAD: 'text-red-400',
    DISABLED: 'text-gray-400',
    NEW: 'text-blue-400',
  }

  return (
    <Layout>
      <div className="p-6 overflow-auto flex-1 space-y-6">
        {/* Header */}
        <div className="flex items-start justify-between">
          <div>
            <div className="flex items-center gap-2">
              <Link to="/hosts" className="text-gray-500 hover:text-gray-300 text-sm">
                ← Hosts
              </Link>
            </div>
            <h1 className="text-xl font-semibold mt-1">{host.name}</h1>
            <div className="flex items-center gap-4 mt-1 text-sm text-gray-400">
              <span className={statusColor[host.status] ?? 'text-gray-400'}>{host.status}</span>
              {host.ip && <span>{host.ip}</span>}
              {host.last_seen && (
                <span>Last seen {formatDistanceToNow(new Date(host.last_seen), { addSuffix: true })}</span>
              )}
            </div>
          </div>
        </div>

        {/* Metric sparklines */}
        <div>
          <h2 className="text-sm font-medium text-gray-400 mb-3">Metrics (last 30 min)</h2>
          <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
            <SparkCard series={findSeries('cpu.usage_percent')} label="CPU Usage" unit="%" />
            <SparkCard series={findSeries('mem.usage_percent')} label="Memory Usage" unit="%" />
            <SparkCard series={findSeries('disk.usage_percent')} label="Disk Usage" unit="%" />
            <SparkCard series={findSeries('load.1m')} label="Load Avg (1m)" />
          </div>
        </div>

        {/* Time series chart */}
        {metricsData && metricsData.series.length > 0 && (() => {
          const allTs = metricsData.series.flatMap((s) => s.points.map((p) => new Date(p.ts).getTime()))
          const xDomain: [number, number] = [Math.min(...allTs), Math.max(...allTs)]
          return (
            <div className="bg-gray-900 border border-gray-800 rounded-lg p-4">
              <h2 className="text-sm font-medium text-gray-400 mb-3">Time Series</h2>
              <ResponsiveContainer width="100%" height={200}>
                <LineChart>
                  <CartesianGrid strokeDasharray="3 3" stroke="#374151" />
                  <XAxis
                    dataKey="t"
                    type="number"
                    domain={xDomain}
                    scale="time"
                    tickFormatter={(v) => new Date(v).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
                    stroke="#6b7280"
                    tick={{ fontSize: 11 }}
                  />
                  <YAxis stroke="#6b7280" tick={{ fontSize: 11 }} />
                  <Tooltip
                    contentStyle={{ background: '#1f2937', border: '1px solid #374151', borderRadius: 6 }}
                    labelFormatter={(v) => new Date(v as number).toLocaleTimeString()}
                  />
                  {metricsData.series.map((s, i) => {
                    const pts = s.points.map((p) => ({ t: new Date(p.ts).getTime(), v: +p.value.toFixed(2) }))
                    return (
                      <Line
                        key={`${s.name}-${s.host_name}`}
                        data={pts}
                        type="monotone"
                        dataKey="v"
                        name={s.name}
                        stroke={METRIC_COLORS[i % METRIC_COLORS.length]}
                        dot={false}
                        strokeWidth={1.5}
                      />
                    )
                  })}
                </LineChart>
              </ResponsiveContainer>
            </div>
          )
        })()}

        {/* Health checks */}
        <div>
          <h2 className="text-sm font-medium text-gray-400 mb-3">Health Checks</h2>
          {checks.length === 0 ? (
            <div className="text-sm text-gray-600">No checks configured for this host.</div>
          ) : (
            <div className="rounded-lg border border-gray-800 overflow-hidden">
              <table className="w-full text-sm">
                <thead className="bg-gray-900 text-gray-500 text-xs uppercase">
                  <tr>
                    <th className="px-4 py-2 text-left">Check</th>
                    <th className="px-4 py-2 text-left">Status</th>
                    <th className="px-4 py-2 text-left">Duration</th>
                    <th className="px-4 py-2 text-left">Message</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-800">
                  {checks.map((c, i) => (
                    <tr key={i} className="hover:bg-gray-800/30">
                      <td className="px-4 py-2 font-medium">{c.check_name}</td>
                      <td className={`px-4 py-2 font-medium ${checkStatusColor[c.status] ?? 'text-gray-400'}`}>
                        {c.status.toUpperCase()}
                      </td>
                      <td className="px-4 py-2 text-gray-400">{c.duration_ms}ms</td>
                      <td className="px-4 py-2 text-gray-400 text-xs truncate max-w-xs">{c.message}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        {/* Tags */}
        {Object.keys(host.tags ?? {}).length > 0 && (
          <div>
            <h2 className="text-sm font-medium text-gray-400 mb-2">Tags</h2>
            <div className="flex flex-wrap gap-2">
              {Object.entries(host.tags).map(([k, v]) => (
                <span key={k} className="px-2 py-1 bg-gray-800 rounded text-xs text-gray-300">
                  {k}={v}
                </span>
              ))}
            </div>
          </div>
        )}
      </div>
    </Layout>
  )
}
