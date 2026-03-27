import { apiClient } from './client'

export interface Host {
  id: string
  name: string
  status: 'ACTIVE' | 'WARNING' | 'DEAD' | 'DISABLED' | 'NEW'
  ip: string
  agent_version: string
  tags: Record<string, string>
  last_seen: string | null
  created_at: string
}

export const hostsApi = {
  list() {
    return apiClient.get<{ hosts: Host[] }>('/hosts')
  },
}
