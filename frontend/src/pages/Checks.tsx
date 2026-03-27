import { useQuery } from '@tanstack/react-query'
import Layout from '../components/Layout'
import { checksApi, type CheckResult } from '../api/checks'
import { hostsApi } from '../api/hosts'
import { useState } from 'react'
import { formatDistanceToNow } from 'date-fns'

const statusColor: Record<string, string> = {
  ok: 'text-green-400',
  warn: 'text-yellow-400',
  fail: 'text-red-400',
}

const statusBg: Record<string, string> = {
  ok: 'bg-green-900/30',
  warn: 'bg-yellow-900/30',
  fail: 'bg-red-900/30',
}

export default function Checks() {
  const [selectedHost, setSelectedHost] = useState('')

  const { data: hostsData } = useQuery({
    queryKey: ['hosts'],
    queryFn: () => hostsApi.list(),
  })

  const { data: checksData, isLoading } = useQuery({
    queryKey: ['checks-results', selectedHost],
    queryFn: () => checksApi.results(selectedHost || undefined),
    refetchInterval: 30000,
  })

  const results: CheckResult[] = checksData?.results ?? []

  const summary = {
    ok: results.filter((r) => r.status === 'ok').length,
    warn: results.filter((r) => r.status === 'warn').length,
    fail: results.filter((r) => r.status === 'fail').length,
  }

  return (
    <Layout>
      <div className="p-6 overflow-auto flex-1">
        <div className="mb-6">
          <h1 className="text-xl font-semibold">Health Checks</h1>
          <p className="text-sm text-gray-400 mt-1">Latest check result per host and check name</p>
        </div>

        {/* Summary */}
        {results.length > 0 && (
          <div className="flex gap-4 mb-6">
            {[
              { label: 'Passing', count: summary.ok, color: 'text-green-400' },
              { label: 'Warning', count: summary.warn, color: 'text-yellow-400' },
              { label: 'Failing', count: summary.fail, color: 'text-red-400' },
            ].map((s) => (
              <div key={s.label} className="bg-gray-900 border border-gray-800 rounded-lg px-4 py-3">
                <div className={`text-2xl font-bold ${s.color}`}>{s.count}</div>
                <div className="text-xs text-gray-500">{s.label}</div>
              </div>
            ))}
          </div>
        )}

        {/* Filter */}
        <div className="mb-4">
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

        {isLoading && <div className="text-gray-500 text-sm">Loading checks...</div>}

        {!isLoading && results.length === 0 && (
          <div className="text-center py-16 text-gray-600">
            <div className="text-4xl mb-3">✅</div>
            <div className="text-sm">No health check results yet.</div>
            <div className="text-xs mt-1">Configure checks in your agent YAML config.</div>
          </div>
        )}

        {results.length > 0 && (
          <div className="rounded-lg border border-gray-800 overflow-hidden">
            <table className="w-full text-sm">
              <thead className="bg-gray-900 text-gray-500 text-xs uppercase">
                <tr>
                  <th className="px-4 py-2 text-left">Check</th>
                  <th className="px-4 py-2 text-left">Host</th>
                  <th className="px-4 py-2 text-left">Status</th>
                  <th className="px-4 py-2 text-left">Duration</th>
                  <th className="px-4 py-2 text-left">Message</th>
                  <th className="px-4 py-2 text-left">Last checked</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-800">
                {results.map((r, i) => (
                  <tr key={i} className="hover:bg-gray-800/30">
                    <td className="px-4 py-3 font-medium">{r.check_name}</td>
                    <td className="px-4 py-3 text-gray-400">{r.host_name || r.host_id}</td>
                    <td className="px-4 py-3">
                      <span className={`px-2 py-0.5 rounded text-xs font-medium ${statusColor[r.status] ?? 'text-gray-400'} ${statusBg[r.status] ?? ''}`}>
                        {r.status.toUpperCase()}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-gray-400">{r.duration_ms}ms</td>
                    <td className="px-4 py-3 text-gray-400 text-xs max-w-xs truncate">{r.message}</td>
                    <td className="px-4 py-3 text-gray-500 text-xs">
                      {formatDistanceToNow(new Date(r.ts), { addSuffix: true })}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Layout>
  )
}
