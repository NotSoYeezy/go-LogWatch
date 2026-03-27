import { apiClient } from './client'

export interface LogEntry {
  ts: string
  host_id: string
  host_name: string
  level: string
  source: string
  message: string
  parsed: string
  tags: Record<string, string>
}

export interface Host {
  id: string
  name: string
  last_seen?: string
}

export interface SearchParams {
  q?: string
  host?: string
  level?: string
  from?: string
  to?: string
  limit?: number
  offset?: number
  order?: string
}

export interface SearchResponse {
  logs: LogEntry[]
  total: number
  has_more: boolean
}

export interface HostsResponse {
  hosts: Host[]
}

export const logsApi = {
  searchLogs(params: SearchParams): Promise<SearchResponse> {
    return apiClient.get<SearchResponse>('/logs/search', {
      q: params.q,
      host: params.host,
      level: params.level,
      from: params.from,
      to: params.to,
      limit: params.limit,
      offset: params.offset,
      order: params.order,
    })
  },

  listHosts(): Promise<HostsResponse> {
    return apiClient.get<HostsResponse>('/hosts')
  },
}
