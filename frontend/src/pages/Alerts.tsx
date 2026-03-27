import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { formatDistanceToNow } from 'date-fns'
import Layout from '../components/Layout'
import { alertsApi, type Alert, type AlertRule } from '../api/alerts'

const severityColor: Record<string, string> = {
  critical: 'text-red-400 bg-red-900/30',
  warning: 'text-yellow-400 bg-yellow-900/30',
  info: 'text-blue-400 bg-blue-900/30',
}

const statusColor: Record<string, string> = {
  firing: 'text-red-400',
  resolved: 'text-green-400',
  silenced: 'text-gray-400',
}

export default function Alerts() {
  const [tab, setTab] = useState<'active' | 'rules'>('active')
  const queryClient = useQueryClient()

  const { data: alertsData, isLoading: alertsLoading } = useQuery({
    queryKey: ['alerts'],
    queryFn: () => alertsApi.listAlerts('firing'),
    refetchInterval: 30000,
  })

  const { data: rulesData, isLoading: rulesLoading } = useQuery({
    queryKey: ['alert-rules'],
    queryFn: () => alertsApi.listRules(),
  })

  const deleteRule = useMutation({
    mutationFn: (id: string) => alertsApi.deleteRule(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['alert-rules'] }),
  })

  const toggleRule = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      alertsApi.updateRule(id, { enabled }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['alert-rules'] }),
  })

  const alerts: Alert[] = alertsData?.alerts ?? []
  const rules: AlertRule[] = rulesData?.rules ?? []

  return (
    <Layout>
      <div className="p-6 overflow-auto flex-1">
        <div className="flex items-center justify-between mb-6">
          <h1 className="text-xl font-semibold">Alerts</h1>
          <Link
            to="/alerts/rules/new"
            className="px-3 py-1.5 bg-blue-600 hover:bg-blue-500 rounded text-sm font-medium transition-colors"
          >
            + New Rule
          </Link>
        </div>

        {/* Tabs */}
        <div className="flex gap-1 mb-6 border-b border-gray-800">
          <button
            onClick={() => setTab('active')}
            className={`px-4 py-2 text-sm border-b-2 transition-colors ${
              tab === 'active' ? 'border-blue-500 text-blue-400' : 'border-transparent text-gray-500 hover:text-gray-300'
            }`}
          >
            Active Alerts
            {alerts.length > 0 && (
              <span className="ml-2 px-1.5 py-0.5 bg-red-900/50 text-red-400 rounded text-xs">
                {alerts.length}
              </span>
            )}
          </button>
          <button
            onClick={() => setTab('rules')}
            className={`px-4 py-2 text-sm border-b-2 transition-colors ${
              tab === 'rules' ? 'border-blue-500 text-blue-400' : 'border-transparent text-gray-500 hover:text-gray-300'
            }`}
          >
            Rules ({rules.length})
          </button>
        </div>

        {/* Active Alerts */}
        {tab === 'active' && (
          <>
            {alertsLoading && <div className="text-gray-500 text-sm">Loading alerts...</div>}
            {!alertsLoading && alerts.length === 0 && (
              <div className="text-center py-16 text-gray-600">
                <div className="text-4xl mb-3">✅</div>
                <div className="text-sm">No active alerts</div>
              </div>
            )}
            {alerts.length > 0 && (
              <div className="space-y-2">
                {alerts.map((alert) => (
                  <div key={alert.id} className="bg-gray-900 border border-gray-800 rounded-lg p-4">
                    <div className="flex items-start justify-between">
                      <div>
                        <div className="flex items-center gap-2">
                          <span className={`px-2 py-0.5 rounded text-xs font-medium ${severityColor[alert.severity] ?? 'text-gray-400'}`}>
                            {alert.severity.toUpperCase()}
                          </span>
                          <span className="font-medium">{alert.rule_name}</span>
                        </div>
                        <div className={`mt-1 text-sm ${statusColor[alert.status] ?? 'text-gray-400'}`}>
                          {alert.status.toUpperCase()}
                        </div>
                        {alert.details && (
                          <pre className="mt-2 text-xs text-gray-500 font-mono">
                            {JSON.stringify(alert.details, null, 2)}
                          </pre>
                        )}
                      </div>
                      <div className="text-xs text-gray-500 whitespace-nowrap">
                        {formatDistanceToNow(new Date(alert.started_at), { addSuffix: true })}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </>
        )}

        {/* Rules */}
        {tab === 'rules' && (
          <>
            {rulesLoading && <div className="text-gray-500 text-sm">Loading rules...</div>}
            {!rulesLoading && rules.length === 0 && (
              <div className="text-center py-16 text-gray-600">
                <div className="text-4xl mb-3">🔕</div>
                <div className="text-sm">No alert rules configured</div>
                <div className="mt-2">
                  <Link to="/alerts/rules/new" className="text-blue-400 text-sm hover:underline">
                    Create your first rule
                  </Link>
                </div>
              </div>
            )}
            {rules.length > 0 && (
              <div className="rounded-lg border border-gray-800 overflow-hidden">
                <table className="w-full text-sm">
                  <thead className="bg-gray-900 text-gray-500 text-xs uppercase">
                    <tr>
                      <th className="px-4 py-2 text-left">Name</th>
                      <th className="px-4 py-2 text-left">Type</th>
                      <th className="px-4 py-2 text-left">Severity</th>
                      <th className="px-4 py-2 text-left">Cooldown</th>
                      <th className="px-4 py-2 text-left">Status</th>
                      <th className="px-4 py-2 text-left">Actions</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-gray-800">
                    {rules.map((rule) => (
                      <tr key={rule.id} className="hover:bg-gray-800/30">
                        <td className="px-4 py-2 font-medium">{rule.name}</td>
                        <td className="px-4 py-2 text-gray-400">{rule.type}</td>
                        <td className="px-4 py-2">
                          <span className={`px-1.5 py-0.5 rounded text-xs ${severityColor[rule.severity] ?? 'text-gray-400'}`}>
                            {rule.severity}
                          </span>
                        </td>
                        <td className="px-4 py-2 text-gray-400">{rule.cooldown_s / 60}m</td>
                        <td className="px-4 py-2">
                          <button
                            onClick={() => toggleRule.mutate({ id: rule.id, enabled: !rule.enabled })}
                            className={`text-xs px-2 py-0.5 rounded transition-colors ${
                              rule.enabled
                                ? 'bg-green-900/40 text-green-400 hover:bg-green-900/60'
                                : 'bg-gray-800 text-gray-500 hover:bg-gray-700'
                            }`}
                          >
                            {rule.enabled ? 'Enabled' : 'Disabled'}
                          </button>
                        </td>
                        <td className="px-4 py-2">
                          <button
                            onClick={() => {
                              if (confirm(`Delete rule "${rule.name}"?`)) {
                                deleteRule.mutate(rule.id)
                              }
                            }}
                            className="text-xs text-red-500 hover:text-red-400"
                          >
                            Delete
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </>
        )}
      </div>
    </Layout>
  )
}
