// Every project's tickets and epics, for the command palette. Loaded when first asked for,
// kept afterwards, and reloaded after a change made here or noticed elsewhere.

import { api, type Project, type ProjectEpic, type Ticket } from './api'

/** The CLI and other devices write too, so an older copy is refreshed behind the scenes. */
const STALE_MS = 30_000

class TicketIndex {
  tickets = $state.raw<Ticket[]>([])
  epics = $state.raw<ProjectEpic[]>([])
  loading = $state(false)
  error = $state<string | null>(null)
  #stamp = ''
  #loadedAt = 0
  #request = 0

  /** `version` is `changes.version`: a new value means the cached copy is out of date. */
  load(projects: Project[], version: number) {
    if (!projects.length) return
    const stamp = `${version}:${projects.map((p) => p.key).join(',')}`
    if (stamp === this.#stamp && (this.loading || Date.now() - this.#loadedAt < STALE_MS)) return
    this.#stamp = stamp
    const request = ++this.#request
    this.loading = true
    // The API lists one project at a time; there are few enough projects to ask each in parallel.
    Promise.all([Promise.all(projects.map((p) => api.tickets({ project: p.key }))), api.allEpics()])
      .then(([lists, epics]) => {
        if (request !== this.#request) return
        const finished = (t: Ticket) => Number(t.status === 'done' || t.status === 'cancelled')
        // Open tickets first, newest first: the order equally good matches are shown in.
        this.tickets = lists.flat().sort((a, b) => finished(a) - finished(b) || b.updated_at.localeCompare(a.updated_at))
        this.epics = epics
        this.error = null
        this.#loadedAt = Date.now()
      })
      .catch((e) => {
        if (request !== this.#request) return
        this.error = e instanceof Error ? e.message : String(e)
        this.#stamp = ''
      })
      .finally(() => {
        if (request === this.#request) this.loading = false
      })
  }
}

export const ticketIndex = new TicketIndex()
