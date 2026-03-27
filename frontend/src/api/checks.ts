import { apiClient } from './client'

export interface CheckResult {
  ts: string
  host_id: string
  host_name: string
  check_name: string
  status: 'ok' | 'warn' | 'fail'
  duration_ms: number
  message: string
}

export const checksApi = {
  results(hostId?: string) {
    return apiClient.get<{ results: CheckResult[] }>('/checks/results', hostId ? { host_id: hostId } : undefined)
  },

  history(params: { host_id?: string; check_name?: string; limit?: number }) {
    return apiClient.get<{ results: CheckResult[] }>('/checks/history', params as Record<string, string | number>)
  },
}
