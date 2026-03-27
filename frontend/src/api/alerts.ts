import { apiClient } from './client'

export interface AlertRule {
  id: string
  name: string
  type: 'log' | 'metric' | 'check' | 'host'
  config: Record<string, unknown>
  severity: 'info' | 'warning' | 'critical'
  cooldown_s: number
  enabled: boolean
  created_by: string
  created_at: string
}

export interface Alert {
  id: string
  rule_id: string
  rule_name: string
  severity: string
  status: 'firing' | 'resolved' | 'silenced'
  started_at: string
  resolved_at?: string
  details?: Record<string, unknown>
}

export interface NotificationChannel {
  id: string
  name: string
  type: 'email' | 'webhook' | 'slack' | 'discord' | 'pagerduty' | 'telegram'
  config: Record<string, unknown>
  enabled: boolean
  created_at: string
}

export const alertsApi = {
  listAlerts(status?: string) {
    return apiClient.get<{ alerts: Alert[] }>('/alerts', { status })
  },

  listRules() {
    return apiClient.get<{ rules: AlertRule[] }>('/alerts/rules')
  },

  createRule(rule: Omit<AlertRule, 'id' | 'created_by' | 'created_at'>) {
    return apiClient.post<AlertRule>('/alerts/rules', rule)
  },

  updateRule(id: string, rule: Partial<AlertRule>) {
    return apiClient.put<AlertRule>(`/alerts/rules/${id}`, rule)
  },

  deleteRule(id: string) {
    return apiClient.delete(`/alerts/rules/${id}`)
  },

  setRuleChannels(ruleId: string, channelIds: string[]) {
    return apiClient.put(`/alerts/rules/${ruleId}/channels`, { channel_ids: channelIds })
  },

  listChannels() {
    return apiClient.get<{ channels: NotificationChannel[] }>('/alerts/channels')
  },

  createChannel(channel: Omit<NotificationChannel, 'id' | 'created_at'>) {
    return apiClient.post<NotificationChannel>('/alerts/channels', channel)
  },

  deleteChannel(id: string) {
    return apiClient.delete(`/alerts/channels/${id}`)
  },
}
