// Typed client for Karya's HTTP API (/api/v1; reads in internal/api/handler.go, writes in write.go).

export type Status = 'backlog' | 'in-progress' | 'review' | 'done' | 'cancelled'
export type Priority = 'low' | 'medium' | 'high'
export type TicketType = 'task' | 'bug' | 'spike'

export type ProjectStatus = 'active' | 'experiment' | 'stable' | 'paused' | 'abandoned'

export interface Project {
  id: number
  key: string
  name: string
  status: ProjectStatus
  /** Why it has this status; may be empty. */
  status_note: string
  /** When the status last changed; null if it never has. */
  status_changed_at: string | null
}

/** Fields of a project edit; only those present change. */
export interface ProjectPatch {
  status?: ProjectStatus
  status_note?: string
}

export type EpicStatus = 'open' | 'done'

export interface EpicProgress {
  total: number
  done: number
  cancelled: number
  /** backlog + in-progress + review */
  open: number
}

export interface Epic {
  id: number
  project_id: number
  name: string
  slug: string
  /** Markdown: the goal and what finished means. */
  description: string
  status: EpicStatus
  created_at: string
  updated_at: string
  progress: EpicProgress
}

/** An epic from the cross-project list. */
export interface ProjectEpic extends Epic {
  project_key: string
}

export interface Ticket {
  id: number
  project_id: number
  epic_id: number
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

/** An image on a ticket. Text shows it with ![alt](attachment:NAME). */
export interface Attachment {
  id: number
  ticket_id: number
  /** Unique within the ticket. */
  name: string
  /** The stored file; never reused, so its address can be cached for good. */
  file: string
  mime_type: string
  size: number
  actor: string | null
  created_at: string
}

export interface TicketQuery {
  project: string
  epic?: string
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
  /** Slug of the open epic to move to. */
  epic?: string
  type?: TicketType
  priority?: Priority
  flagged?: boolean
  status?: Status
  /** Required, and only accepted, when status is cancelled. */
  reason?: string
}

/** Fields of an epic edit; only those present change. The slug is fixed. */
export interface EpicPatch {
  name?: string
  description?: string
  status?: EpicStatus
}

export interface NewTicket {
  title: string
  description?: string
  /** Required: slug of an open epic. */
  epic: string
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
  if (!response.ok) {
    const body = await response.json().catch(() => null)
    const message = body?.error?.message ?? `Request failed (${response.status})`
    throw new ApiError(message, response.status)
  }
  // Let this fail: a request cancelled while its answer arrives must not pass for an empty one.
  return (await response.json()) as T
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
  /** A string that differs after any change to the data, whoever made it. */
  changes: (signal?: AbortSignal) => get<{ marker: string }>('/api/v1/changes', signal),
  projects: (signal?: AbortSignal) => get<Project[]>('/api/v1/projects', signal),
  epics: (project: string, signal?: AbortSignal) =>
    get<Epic[]>(`/api/v1/projects/${enc(project)}/epics`, signal),
  epic: (project: string, slug: string, signal?: AbortSignal) =>
    get<Epic>(`/api/v1/projects/${enc(project)}/epics/${enc(slug)}`, signal),
  /** Every project's epics, optionally only open or done ones. */
  allEpics: (status?: EpicStatus, signal?: AbortSignal) =>
    get<ProjectEpic[]>(`/api/v1/epics${status ? `?status=${status}` : ''}`, signal),
  tickets(query: TicketQuery, signal?: AbortSignal) {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries(query)) {
      if (value !== undefined && value !== '') params.set(key, String(value))
    }
    return get<Ticket[] | null>(`/api/v1/tickets?${params}`, signal).then((list) => list ?? [])
  },
  ticket: (project: string, key: string, signal?: AbortSignal) =>
    get<Ticket>(`/api/v1/tickets/${enc(key)}?project=${enc(project)}`, signal),
  notes: (project: string, key: string, signal?: AbortSignal) =>
    get<Note[] | null>(`/api/v1/tickets/${enc(key)}/notes?project=${enc(project)}`, signal).then((list) => list ?? []),

  /** A revision-checked edit. A stale revision fails with status 409. */
  updateTicket: (project: string, key: string, revision: number, patch: TicketPatch) =>
    send<Ticket>('PATCH', `/api/v1/tickets/${enc(key)}?project=${enc(project)}`, { ...patch, revision }),
  createTicket: (project: string, ticket: NewTicket) =>
    send<Ticket>('POST', `/api/v1/tickets?project=${enc(project)}`, ticket),
  addNote: (project: string, key: string, body: string) =>
    send<Note>('POST', `/api/v1/tickets/${enc(key)}/notes?project=${enc(project)}`, { body }),
  attachments: (project: string, key: string, signal?: AbortSignal) =>
    get<Attachment[]>(`/api/v1/tickets/${enc(key)}/attachments?project=${enc(project)}`, signal),
  fileUrl: (attachment: Attachment) => `/api/v1/files/${enc(attachment.file)}`,
  addAttachment: (project: string, key: string, name: string, image: Blob) =>
    request<Attachment>(`/api/v1/tickets/${enc(key)}/attachments?project=${enc(project)}&name=${enc(name)}`, {
      method: 'POST',
      headers: { 'Content-Type': image.type, Accept: 'application/json' },
      body: image,
    }),
  deleteAttachment: (attachment: Attachment) => request<Attachment>(`/api/v1/files/${enc(attachment.file)}`, { method: 'DELETE' }),
  createProject: (key: string, name: string) => send<Project>('POST', '/api/v1/projects', { key, name }),
  updateProject: (key: string, patch: ProjectPatch) => send<Project>('PATCH', `/api/v1/projects/${enc(key)}`, patch),
  createEpic: (project: string, name: string, description: string) =>
    send<Epic>('POST', `/api/v1/projects/${enc(project)}/epics`, { name, description }),
  updateEpic: (project: string, slug: string, patch: EpicPatch) =>
    send<Epic>('PATCH', `/api/v1/projects/${enc(project)}/epics/${enc(slug)}`, patch),
}

/** A ticket edit refused because someone else saved first (other 409s are epic rules with their own message). */
export const isStaleRevision = (error: unknown) =>
  error instanceof ApiError && error.status === 409 && error.message.includes('changed since it was read')

export const isAbort = (error: unknown) => error instanceof DOMException && error.name === 'AbortError'
