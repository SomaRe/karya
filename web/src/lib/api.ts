// Typed client for Karya's read-only HTTP API (/api/v1, internal/api/handler.go).

export type Status = 'backlog' | 'in-progress' | 'review' | 'done' | 'cancelled'
export type Priority = 'low' | 'medium' | 'high'
export type TicketType = 'task' | 'bug' | 'spike'

export interface Project {
  id: number
  key: string
  name: string
}

export interface Area {
  id: number
  project_id: number
  name: string
  slug: string
}

export interface Ticket {
  id: number
  project_id: number
  area_id: number | null
  parent_key: string | null
  number: number
  key: string
  title: string
  description: string
  type: TicketType
  status: Status
  cancellation_reason: string | null
  priority: Priority
  flagged: boolean
  revision: number
  created_at: string
  updated_at: string
}

export interface Note {
  id: number
  ticket_id: number
  kind: 'note' | 'cancellation'
  body: string
  actor: string | null
  created_at: string
}

export interface TicketQuery {
  project: string
  area?: string
  parent?: string
  status?: Status
  type?: TicketType
  priority?: Priority
  search?: string
  flagged?: boolean
}

export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

async function get<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, { signal, headers: { Accept: 'application/json' } })
  const body = await response.json().catch(() => null)
  if (!response.ok) {
    const message = body?.error?.message ?? `Request failed (${response.status})`
    throw new ApiError(message, response.status)
  }
  return body as T
}

const enc = encodeURIComponent

export const api = {
  projects: (signal?: AbortSignal) => get<Project[]>('/api/v1/projects', signal),
  areas: (project: string, signal?: AbortSignal) =>
    get<Area[]>(`/api/v1/projects/${enc(project)}/areas`, signal),
  tickets(query: TicketQuery, signal?: AbortSignal) {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries(query)) {
      if (value !== undefined && value !== '') params.set(key, String(value))
    }
    return get<Ticket[]>(`/api/v1/tickets?${params}`, signal)
  },
  ticket: (project: string, key: string, signal?: AbortSignal) =>
    get<Ticket>(`/api/v1/tickets/${enc(key)}?project=${enc(project)}`, signal),
  notes: (project: string, key: string, signal?: AbortSignal) =>
    get<Note[]>(`/api/v1/tickets/${enc(key)}/notes?project=${enc(project)}`, signal),

  /** The one write route: a revision-checked status change. A stale revision fails with status 409. */
  async setStatus(project: string, key: string, revision: number, status: Status, reason?: string) {
    const response = await fetch(`/api/v1/tickets/${enc(key)}?project=${enc(project)}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(reason ? { revision, status, reason } : { revision, status }),
    })
    const body = await response.json().catch(() => null)
    if (!response.ok) {
      throw new ApiError(body?.error?.message ?? `Request failed (${response.status})`, response.status)
    }
    return body as Ticket
  },
}

export const isAbort = (error: unknown) => error instanceof DOMException && error.name === 'AbortError'
