const ADMIN_KEY = import.meta.env.VITE_ADMIN_KEY || 'dev-admin-secret-change-me'

export interface ApiEnvelope<T> {
  code: number
  msg: string
  server_time: number
  data?: T
}

async function request<T>(path: string, init?: RequestInit): Promise<ApiEnvelope<T>> {
  const res = await fetch(path, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      'X-Admin-Key': ADMIN_KEY,
      ...(init?.headers || {}),
    },
  })
  return res.json()
}

export function fetchDashboard() {
  return request<{ server_id: number; status: string; config_summary: Record<string, number> }>(
    '/api/admin/v1/dashboard',
  )
}

export function reloadConfigs() {
  return request<{ reloaded: boolean; summary: Record<string, number> }>(
    '/api/admin/v1/config.reload',
    { method: 'POST' },
  )
}
