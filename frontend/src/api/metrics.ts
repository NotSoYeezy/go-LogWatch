import { apiClient } from './client'

export interface MetricPoint {
  ts: string
  host_id: string
  host_name: string
  name: string
  value: number
}

export interface MetricSeries {
  name: string
  host_name: string
  points: MetricPoint[]
}

export interface MetricQueryParams {
  host?: string
  names?: string
  from?: string
  to?: string
}

export interface MetricRangeParams extends MetricQueryParams {
  step?: string
}

export const metricsApi = {
  query(params: MetricQueryParams) {
    return apiClient.get<{ points: MetricPoint[] }>('/metrics/query', params as Record<string, string>)
  },

  range(params: MetricRangeParams) {
    return apiClient.get<{ series: MetricSeries[] }>('/metrics/range', params as Record<string, string>)
  },
}
