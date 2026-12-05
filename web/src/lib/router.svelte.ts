import type { Priority, Status, TicketType } from './api'

// Hash routes keep the Go side a plain static file server:
//   #/KARYA                  project ticket list
//   #/KARYA/KARYA-6          the same list with ticket KARYA-6 open
//   ...?status=all&area=ui   filters live in the query, so any view can be linked

export type StatusFilter = Status | 'open' | 'all'

export interface Filters {
  status: StatusFilter
  area: string
  type: TicketType | ''
  priority: Priority | ''
  flagged: '' | 'true' | 'false'
  search: string
}

export const defaultFilters: Filters = {
  status: 'open',
  area: '',
  type: '',
  priority: '',
  flagged: '',
  search: '',
}

export interface Route {
  project: string | null
  ticket: string | null
  filters: Filters
}

function parse(hash: string): Route {
  const [path, query = ''] = hash.replace(/^#\/?/, '').split('?')
  const [project = '', ticket = ''] = path.split('/').map((part) => decodeURIComponent(part))
  const params = new URLSearchParams(query)
  const filters: Filters = { ...defaultFilters }
  for (const key of Object.keys(defaultFilters) as (keyof Filters)[]) {
    const value = params.get(key)
    if (value !== null) (filters as unknown as Record<string, string>)[key] = value
  }
  return { project: project.toUpperCase() || null, ticket: ticket.toUpperCase() || null, filters }
}

function format(route: Route): string {
  let hash = '#/'
  if (route.project) {
    hash += encodeURIComponent(route.project)
    if (route.ticket) hash += '/' + encodeURIComponent(route.ticket)
  }
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(route.filters)) {
    if (value !== defaultFilters[key as keyof Filters]) params.set(key, value)
  }
  const query = params.toString()
  return query ? `${hash}?${query}` : hash
}

class Router {
  route = $state<Route>(parse(location.hash))

  constructor() {
    window.addEventListener('hashchange', () => (this.route = parse(location.hash)))
  }

  /** Navigate with a history entry (opening a project or a ticket). */
  go(next: Partial<Route>) {
    location.hash = format({ ...this.route, ...next })
  }

  /** Replace the current entry, e.g. a first redirect or a filter change. */
  replace(next: Partial<Route>) {
    const route = { ...this.route, ...next }
    history.replaceState(null, '', format(route))
    this.route = route
  }

  setFilters(patch: Partial<Filters>) {
    this.replace({ filters: { ...this.route.filters, ...patch } })
  }

  href(next: Partial<Route>) {
    return format({ ...this.route, ...next })
  }
}

export const router = new Router()
