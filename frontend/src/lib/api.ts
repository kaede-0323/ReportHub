const BASE_URL = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'

export type Report = {
  id: number
  subject: string
  year: number
  mime_type: string
  original_filename: string
  file_size: number
  download_count: number
  uploader_id: number
  created_at: string
}

export type ListReportsResponse = {
  reports: Report[]
  total: number
  page: number
  limit: number
  total_pages: number
}

export type ApiError = {
  error: string
}

class HttpError extends Error {
  constructor(
    public readonly status: number,
    message: string,
  ) {
    super(message)
    this.name = 'HttpError'
  }
}

async function request<T>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const url = `${BASE_URL}${path}`
  const res = await fetch(url, {
    credentials: 'include',
    ...init,
  })

  if (res.status === 401) {
    if (typeof window !== 'undefined') {
      window.location.href = '/login'
    }
    throw new HttpError(401, 'Unauthorized')
  }

  if (!res.ok) {
    let message = `HTTP ${res.status}`
    try {
      const body: ApiError = await res.json()
      message = body.error ?? message
    } catch {
      // ignore JSON parse error
    }
    throw new HttpError(res.status, message)
  }

  // 204 No Content or empty body
  const text = await res.text()
  if (!text) return undefined as T
  return JSON.parse(text) as T
}

export type Me = {
  id: number
  is_admin: boolean
}

// Auth

export async function getMe(): Promise<Me> {
  return request<Me>('/api/auth/me')
}

export async function register(email: string, password: string): Promise<void> {
  await request('/api/auth/register', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  })
}

export async function login(email: string, password: string): Promise<void> {
  await request('/api/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  })
}

export async function logout(): Promise<void> {
  await request('/api/auth/logout', { method: 'POST' })
}

// Reports

export type ListReportsParams = {
  subject?: string
  year?: number
  page?: number
  limit?: number
}

export async function listReports(params: ListReportsParams = {}): Promise<ListReportsResponse> {
  const query = new URLSearchParams()
  if (params.subject) query.set('subject', params.subject)
  if (params.year) query.set('year', String(params.year))
  if (params.page) query.set('page', String(params.page))
  if (params.limit) query.set('limit', String(params.limit))
  const qs = query.toString()
  return request<ListReportsResponse>(`/api/reports${qs ? `?${qs}` : ''}`)
}

export async function uploadReport(
  file: File,
  subject: string,
  year: number,
): Promise<Report> {
  const form = new FormData()
  form.append('file', file)
  form.append('subject', subject)
  form.append('year', String(year))
  return request<Report>('/api/reports', { method: 'POST', body: form })
}

export function downloadReportUrl(id: number): string {
  return `${BASE_URL}/api/reports/${id}/download`
}

export async function deleteReport(id: number): Promise<void> {
  await request(`/api/reports/${id}`, { method: 'DELETE' })
}
