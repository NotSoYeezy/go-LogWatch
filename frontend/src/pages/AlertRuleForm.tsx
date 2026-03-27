import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import Layout from '../components/Layout'
import { alertsApi } from '../api/alerts'

const RULE_TYPES = ['log', 'metric', 'check', 'host'] as const
const SEVERITIES = ['info', 'warning', 'critical'] as const

export default function AlertRuleForm() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const [name, setName] = useState('')
  const [type, setType] = useState<typeof RULE_TYPES[number]>('log')
  const [severity, setSeverity] = useState<typeof SEVERITIES[number]>('warning')
  const [cooldownM, setCooldownM] = useState(15)
  const [configJson, setConfigJson] = useState('{\n  "level": "ERROR",\n  "count": 10,\n  "window_m": 5\n}')
  const [jsonError, setJsonError] = useState('')

  const CONFIG_TEMPLATES: Record<string, string> = {
    log: '{\n  "level": "ERROR",\n  "q": "",\n  "hosts": [],\n  "count": 10,\n  "window_m": 5\n}',
    metric: '{\n  "metric_name": "cpu.usage_percent",\n  "operator": ">",\n  "threshold": 90,\n  "window_m": 5,\n  "aggregation": "avg"\n}',
    check: '{\n  "check_name": "API health",\n  "hosts": [],\n  "fail_n": 3,\n  "of_last_m": 5\n}',
    host: '{}',
  }

  const createRule = useMutation({
    mutationFn: alertsApi.createRule,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['alert-rules'] })
      navigate('/alerts')
    },
  })

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setJsonError('')

    let config: Record<string, unknown>
    try {
      config = JSON.parse(configJson)
    } catch {
      setJsonError('Invalid JSON in config')
      return
    }

    createRule.mutate({
      name,
      type,
      severity,
      cooldown_s: cooldownM * 60,
      enabled: true,
      config,
    })
  }

  return (
    <Layout>
      <div className="p-6 overflow-auto flex-1 max-w-2xl">
        <div className="mb-6">
          <button onClick={() => navigate('/alerts')} className="text-gray-500 hover:text-gray-300 text-sm mb-2 block">
            ← Back to Alerts
          </button>
          <h1 className="text-xl font-semibold">New Alert Rule</h1>
        </div>

        <form onSubmit={handleSubmit} className="space-y-5">
          <div>
            <label className="text-sm text-gray-400 block mb-1">Name</label>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              required
              placeholder="e.g. High error rate"
              className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm focus:outline-none focus:border-blue-500"
            />
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div>
              <label className="text-sm text-gray-400 block mb-1">Type</label>
              <select
                value={type}
                onChange={(e) => {
                  const t = e.target.value as typeof RULE_TYPES[number]
                  setType(t)
                  setConfigJson(CONFIG_TEMPLATES[t])
                }}
                className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm focus:outline-none focus:border-blue-500"
              >
                {RULE_TYPES.map((t) => <option key={t} value={t}>{t}</option>)}
              </select>
            </div>

            <div>
              <label className="text-sm text-gray-400 block mb-1">Severity</label>
              <select
                value={severity}
                onChange={(e) => setSeverity(e.target.value as typeof SEVERITIES[number])}
                className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm focus:outline-none focus:border-blue-500"
              >
                {SEVERITIES.map((s) => <option key={s} value={s}>{s}</option>)}
              </select>
            </div>
          </div>

          <div>
            <label className="text-sm text-gray-400 block mb-1">Cooldown (minutes)</label>
            <input
              type="number"
              min={1}
              value={cooldownM}
              onChange={(e) => setCooldownM(+e.target.value)}
              className="w-32 bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm focus:outline-none focus:border-blue-500"
            />
            <div className="text-xs text-gray-600 mt-1">
              How long to wait before re-firing after resolution.
            </div>
          </div>

          <div>
            <label className="text-sm text-gray-400 block mb-1">Config (JSON)</label>
            <textarea
              value={configJson}
              onChange={(e) => setConfigJson(e.target.value)}
              rows={8}
              className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm font-mono focus:outline-none focus:border-blue-500 resize-y"
            />
            {jsonError && <div className="text-red-400 text-xs mt-1">{jsonError}</div>}
            <div className="text-xs text-gray-600 mt-1">
              Config depends on the rule type. See documentation for available fields.
            </div>
          </div>

          {createRule.error && (
            <div className="text-red-400 text-sm">
              Failed to create rule: {(createRule.error as Error).message}
            </div>
          )}

          <div className="flex gap-3">
            <button
              type="submit"
              disabled={createRule.isPending}
              className="px-4 py-2 bg-blue-600 hover:bg-blue-500 disabled:opacity-50 rounded text-sm font-medium transition-colors"
            >
              {createRule.isPending ? 'Creating...' : 'Create Rule'}
            </button>
            <button
              type="button"
              onClick={() => navigate('/alerts')}
              className="px-4 py-2 bg-gray-800 hover:bg-gray-700 rounded text-sm transition-colors"
            >
              Cancel
            </button>
          </div>
        </form>
      </div>
    </Layout>
  )
}
