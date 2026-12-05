import type { Priority, Status, TicketType } from './api'

// Hash routes keep the Go side a plain static file server:
//   #/                       Home, across all projects
//   #/_/KARYA-6              Home with ticket KARYA-6 open
//   #/KARYA                  project tickets (list or board)
//   #/KARYA/KARYA-6          the same with ticket KARYA-6 open
//   ...?view=board&status=all&area=ui
//                            view and filters live in the query, so any view can be linked
// "_" cannot be a project key (keys are uppercase letters and digits).

export type StatusFilter = Status | 'open' | 'all'
export type View = 'list' | 'board'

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
  /** null is Home. */
  project: string | null
  ticket: string | null
  view: View
  filters: Filters
}

const HOME = '_'
const VIEW_KEY = 'karya:view'

const storedView = (): View => (localStorage.getItem(VIEW_KEY) === 'board' ? 'board' : 'list')

function parse(hash: string): Route {
  const [path, query = ''] = hash.replace(/^#\/?/, '').split('?')
  const [first = '', second = ''] = path.split('/').map((part) => decodeURIComponent(part))
  const params = new URLSearchParams(query)
  const filters: Filters = { ...defaultFilters }
  for (const key of Object.keys(defaultFilters) as (keyof Filters)[]) {
    const value = params.get(key)
    if (value !== null) (filters as unknown as Record<string, string>)[key] = value
  }
  const view = params.get('view')
  return {
    project: first && first !== HOME ? first.toUpperCase() : null,
    ticket: second.toUpperCase() || null,
    view: view === 'board' || view === 'list' ? view : storedView(),
    filters,
  }
}

function format(route: Route): string {
  let hash = '#/'
  if (route.project || route.ticket) {
    hash += encodeURIComponent(route.project ?? HOME)
    if (route.ticket) hash += '/' + encodeURIComponent(route.ticket)
  }
  const params = new URLSearchParams()
  if (route.project && route.view !== 'list') params.set('view', route.view)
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

  /** Replace the current entry, e.g. a filter change. */
  replace(next: Partial<Route>) {
    const route = { ...this.route, ...next }
    history.replaceState(null, '', format(route))
    this.route = route
  }

  setFilters(patch: Partial<Filters>) {
    this.replace({ filters: { ...this.route.filters, ...patch } })
  }

  setView(view: View) {
    localStorage.setItem(VIEW_KEY, view)
    this.replace({ view })
  }

  href(next: Partial<Route>) {
    return format({ ...this.route, ...next })
  }
}

export const router = new Router()

/** The project a ticket key belongs to, e.g. KARYA for KARYA-42. */
export const projectOf = (ticketKey: string) => ticketKey.slice(0, ticketKey.lastIndexOf('-'))
