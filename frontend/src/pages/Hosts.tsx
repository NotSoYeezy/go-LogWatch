import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { formatDistanceToNow } from 'date-fns'
import Layout from '../components/Layout'
import { hostsApi, type Host } from '../api/hosts'

const statusColor: Record<string, string> = {
  ACTIVE: 'bg-green-500',
  WARNING: 'bg-yellow-500',
  DEAD: 'bg-red-500',
  DISABLED: 'bg-gray-500',
  NEW: 'bg-blue-500',
}

const statusLabel: Record<string, string> = {
  ACTIVE: 'Active',
  WARNING: 'Warning',
  DEAD: 'Dead',
  DISABLED: 'Disabled',
  NEW: 'New',
}

function StatusBadge({ status }: { status: string }) {
  const color = statusColor[status] ?? 'bg-gray-500'
  return (
    <span className="flex items-center gap-1.5">
      <span className={`w-2 h-2 rounded-full ${color}`} />
      <span className="text-sm">{statusLabel[status] ?? status}</span>
    </span>
  )
}

export default function Hosts() {
  const { data, isLoading, error } = useQuery({
    queryKey: ['hosts'],
    queryFn: () => hostsApi.list(),
    refetchInterval: 15000,
  })

  const hosts: Host[] = data?.hosts ?? []

  return (
    <Layout>
      <div className="p-6 overflow-auto flex-1">
        <div className="mb-6">
          <h1 className="text-xl font-semibold">Hosts</h1>
          <p className="text-sm text-gray-400 mt-1">
            {hosts.length} host{hosts.length !== 1 ? 's' : ''} registered
          </p>
        </div>

        {isLoading && (
          <div className="text-gray-500 text-sm">Loading hosts...</div>
        )}
        {error && (
          <div className="text-red-400 text-sm">Failed to load hosts</div>
        )}

        {!isLoading && hosts.length === 0 && (
          <div className="text-center py-16 text-gray-500">
            <div className="text-4xl mb-3">🖥️</div>
            <div className="text-sm">No hosts registered yet.</div>
            <div className="text-xs mt-1">Start a LogWatch agent to see hosts here.</div>
          </div>
        )}

        {hosts.length > 0 && (
          <div className="rounded-lg border border-gray-800 overflow-hidden">
            <table className="w-full text-sm">
              <thead className="bg-gray-900 text-gray-400 text-xs uppercase tracking-wide">
                <tr>
                  <th className="px-4 py-3 text-left">Host</th>
                  <th className="px-4 py-3 text-left">Status</th>
                  <th className="px-4 py-3 text-left">IP</th>
                  <th className="px-4 py-3 text-left">Tags</th>
                  <th className="px-4 py-3 text-left">Last seen</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-800">
                {hosts.map((host) => (
                  <tr key={host.id} className="hover:bg-gray-800/40 transition-colors">
                    <td className="px-4 py-3">
                      <Link
                        to={`/hosts/${host.id}`}
                        className="font-medium text-blue-400 hover:text-blue-300"
                      >
                        {host.name}
                      </Link>
                      {host.agent_version && (
                        <div className="text-xs text-gray-500 mt-0.5">v{host.agent_version}</div>
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <StatusBadge status={host.status} />
                    </td>
                    <td className="px-4 py-3 text-gray-400 font-mono text-xs">
                      {host.ip || '—'}
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex flex-wrap gap-1">
                        {Object.entries(host.tags ?? {}).map(([k, v]) => (
                          <span
                            key={k}
                            className="px-1.5 py-0.5 rounded bg-gray-700 text-gray-300 text-xs"
                          >
                            {k}={v}
                          </span>
                        ))}
                      </div>
                    </td>
                    <td className="px-4 py-3 text-gray-400 text-xs">
                      {host.last_seen
                        ? formatDistanceToNow(new Date(host.last_seen), { addSuffix: true })
                        : '—'}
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
