// Typed client for Karya's HTTP API (/api/v1; reads in internal/api/handler.go, writes in write.go).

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

/** Fields of a ticket edit; only those present change. */
export interface TicketPatch {
  title?: string
  description?: string
  /** Area slug; "" clears it. */
  area?: string
  type?: TicketType
  priority?: Priority
  flagged?: boolean
  status?: Status
  /** Required, and only accepted, when status is cancelled. */
  reason?: string
}

export interface NewTicket {
  title: string
  description?: string
  area?: string
  parent?: string
  type?: TicketType
  priority?: Priority
}

export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

async function request<T>(path: string, init: RequestInit): Promise<T> {
  const response = await fetch(path, init)
  const body = await response.json().catch(() => null)
  if (!response.ok) {
    const message = body?.error?.message ?? `Request failed (${response.status})`
    throw new ApiError(message, response.status)
  }
  return body as T
}

const get = <T>(path: string, signal?: AbortSignal) =>
  request<T>(path, { signal, headers: { Accept: 'application/json' } })

// The server only accepts same-origin JSON writes.
const send = <T>(method: 'POST' | 'PATCH', path: string, payload: object) =>
  request<T>(path, {
    method,
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify(payload),
  })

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

  /** A revision-checked edit. A stale revision fails with status 409. */
  updateTicket: (project: string, key: string, revision: number, patch: TicketPatch) =>
    send<Ticket>('PATCH', `/api/v1/tickets/${enc(key)}?project=${enc(project)}`, { ...patch, revision }),
  createTicket: (project: string, ticket: NewTicket) =>
    send<Ticket>('POST', `/api/v1/tickets?project=${enc(project)}`, ticket),
  addNote: (project: string, key: string, body: string) =>
    send<Note>('POST', `/api/v1/tickets/${enc(key)}/notes?project=${enc(project)}`, { body }),
  createProject: (key: string, name: string) => send<Project>('POST', '/api/v1/projects', { key, name }),
  createArea: (project: string, name: string) =>
    send<Area>('POST', `/api/v1/projects/${enc(project)}/areas`, { name }),
}

export const isAbort = (error: unknown) => error instanceof DOMException && error.name === 'AbortError'
