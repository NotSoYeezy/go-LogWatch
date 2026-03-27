import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import Layout from '../components/Layout'
import { alertsApi, type NotificationChannel } from '../api/alerts'

const CHANNEL_TYPES = ['email', 'webhook', 'slack', 'discord'] as const

const CONFIG_TEMPLATES: Record<string, string> = {
  email: '{\n  "to": ["admin@example.com"]\n}',
  webhook: '{\n  "url": "https://example.com/webhook",\n  "headers": {}\n}',
  slack: '{\n  "url": "https://hooks.slack.com/services/..."\n}',
  discord: '{\n  "url": "https://discord.com/api/webhooks/..."\n}',
}

export default function NotificationSettings() {
  const queryClient = useQueryClient()
  const [showForm, setShowForm] = useState(false)
  const [name, setName] = useState('')
  const [type, setType] = useState<typeof CHANNEL_TYPES[number]>('email')
  const [configJson, setConfigJson] = useState(CONFIG_TEMPLATES.email)
  const [jsonError, setJsonError] = useState('')

  const { data, isLoading } = useQuery({
    queryKey: ['notification-channels'],
    queryFn: () => alertsApi.listChannels(),
  })

  const createChannel = useMutation({
    mutationFn: alertsApi.createChannel,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['notification-channels'] })
      setShowForm(false)
      setName('')
      setConfigJson(CONFIG_TEMPLATES[type])
    },
  })

  const deleteChannel = useMutation({
    mutationFn: (id: string) => alertsApi.deleteChannel(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['notification-channels'] }),
  })

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setJsonError('')
    let config: Record<string, unknown>
    try {
      config = JSON.parse(configJson)
    } catch {
      setJsonError('Invalid JSON')
      return
    }
    createChannel.mutate({ name, type, config, enabled: true })
  }

  const channels: NotificationChannel[] = data?.channels ?? []

  return (
    <Layout>
      <div className="p-6 overflow-auto flex-1 max-w-2xl">
        <div className="flex items-center justify-between mb-6">
          <h1 className="text-xl font-semibold">Notification Channels</h1>
          <button
            onClick={() => setShowForm(!showForm)}
            className="px-3 py-1.5 bg-blue-600 hover:bg-blue-500 rounded text-sm font-medium transition-colors"
          >
            + Add Channel
          </button>
        </div>

        {/* Create form */}
        {showForm && (
          <form onSubmit={handleSubmit} className="bg-gray-900 border border-gray-800 rounded-lg p-4 mb-6 space-y-4">
            <h2 className="text-sm font-medium">New Notification Channel</h2>

            <div>
              <label className="text-xs text-gray-500 block mb-1">Name</label>
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
                placeholder="e.g. Ops Team Email"
                className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm focus:outline-none focus:border-blue-500"
              />
            </div>

            <div>
              <label className="text-xs text-gray-500 block mb-1">Type</label>
              <select
                value={type}
                onChange={(e) => {
                  const t = e.target.value as typeof CHANNEL_TYPES[number]
                  setType(t)
                  setConfigJson(CONFIG_TEMPLATES[t])
                }}
                className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm focus:outline-none focus:border-blue-500"
              >
                {CHANNEL_TYPES.map((t) => <option key={t} value={t}>{t}</option>)}
              </select>
            </div>

            <div>
              <label className="text-xs text-gray-500 block mb-1">Config (JSON)</label>
              <textarea
                value={configJson}
                onChange={(e) => setConfigJson(e.target.value)}
                rows={5}
                className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm font-mono focus:outline-none focus:border-blue-500 resize-y"
              />
              {jsonError && <div className="text-red-400 text-xs mt-1">{jsonError}</div>}
            </div>

            {createChannel.error && (
              <div className="text-red-400 text-sm">{(createChannel.error as Error).message}</div>
            )}

            <div className="flex gap-2">
              <button
                type="submit"
                disabled={createChannel.isPending}
                className="px-3 py-1.5 bg-blue-600 hover:bg-blue-500 disabled:opacity-50 rounded text-sm font-medium"
              >
                {createChannel.isPending ? 'Creating...' : 'Create'}
              </button>
              <button
                type="button"
                onClick={() => setShowForm(false)}
                className="px-3 py-1.5 bg-gray-800 hover:bg-gray-700 rounded text-sm"
              >
                Cancel
              </button>
            </div>
          </form>
        )}

        {isLoading && <div className="text-gray-500 text-sm">Loading channels...</div>}

        {!isLoading && channels.length === 0 && !showForm && (
          <div className="text-center py-12 text-gray-600">
            <div className="text-3xl mb-3">📣</div>
            <div className="text-sm">No notification channels configured.</div>
            <div className="text-xs mt-1">Add a channel to receive alert notifications.</div>
          </div>
        )}

        {channels.length > 0 && (
          <div className="space-y-2">
            {channels.map((ch) => (
              <div key={ch.id} className="bg-gray-900 border border-gray-800 rounded-lg p-4 flex items-center justify-between">
                <div>
                  <div className="font-medium">{ch.name}</div>
                  <div className="flex items-center gap-2 mt-0.5">
                    <span className="text-xs text-gray-500 bg-gray-800 px-1.5 py-0.5 rounded">{ch.type}</span>
                    {ch.enabled ? (
                      <span className="text-xs text-green-500">enabled</span>
                    ) : (
                      <span className="text-xs text-gray-500">disabled</span>
                    )}
                  </div>
                </div>
                <button
                  onClick={() => {
                    if (confirm(`Delete channel "${ch.name}"?`)) {
                      deleteChannel.mutate(ch.id)
                    }
                  }}
                  className="text-xs text-red-500 hover:text-red-400"
                >
                  Delete
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    </Layout>
  )
}
