import type { Priority, Status, TicketType } from './api'

// Hash routes keep the Go side a plain static file server:
//   #/                       Home, across all projects
//   #/_/KARYA-6              Home with ticket KARYA-6 open
//   #/KARYA                  project tickets (list or board)
//   #/KARYA/KARYA-6          the same with ticket KARYA-6 open
//   #/KARYA/epics            the project's epics
//   #/KARYA/epic/ui          one epic and its tickets (list or board)
//   #/KARYA/epic/ui/KARYA-6  the same with ticket KARYA-6 open
//   ...?view=board&status=all&epic=ui
//                            layout and filters live in the query, so any view can be linked
// "_" cannot be a project key (keys are uppercase letters and digits). A ticket key always
// has a "-", so it can't be mistaken for the words "epics" or "epic".

export type StatusFilter = Status | 'open' | 'all'
/** list and board lay out tickets; epics lists the project's epics (not a layout, so never remembered). */
export type View = 'list' | 'board' | 'epics'

export interface Filters {
  status: StatusFilter
  epic: string
  type: TicketType | ''
  priority: Priority | ''
  flagged: '' | 'true' | 'false'
  search: string
}

export const defaultFilters: Filters = {
  status: 'open',
  epic: '',
  type: '',
  priority: '',
  flagged: '',
  search: '',
}

/**
 * What a filter set looks like when nothing is chosen. An epic's page shows all of the
 * epic's tickets, finished ones included: they are its progress.
 */
export const defaultsFor = (epic: string | null): Filters => ({ ...defaultFilters, status: epic ? 'all' : 'open' })

export interface Route {
  /** null is Home. */
  project: string | null
  /** Slug of the epic whose page is open; only with a project. */
  epic: string | null
  ticket: string | null
  view: View
  filters: Filters
}

const HOME = '_'
const VIEW_KEY = 'karya:view'

export const storedView = (): 'list' | 'board' => (localStorage.getItem(VIEW_KEY) === 'board' ? 'board' : 'list')

function parse(hash: string): Route {
  const [path, query = ''] = hash.replace(/^#\/?/, '').split('?')
  const parts = path.split('/').map((part) => decodeURIComponent(part))
  const params = new URLSearchParams(query)
  const project = parts[0] && parts[0] !== HOME ? parts[0].toUpperCase() : null
  let epic: string | null = null
  let rest = parts.slice(1)
  let view: View
  const layout = params.get('view')
  const chosen = layout === 'board' || layout === 'list' ? layout : storedView()
  if (project && rest[0] === 'epic' && rest[1]) {
    epic = rest[1]
    rest = rest.slice(2)
    view = chosen
  } else if (project && rest[0] === 'epics') {
    rest = rest.slice(1)
    view = 'epics'
  } else {
    view = chosen
  }
  const filters = defaultsFor(epic)
  for (const key of Object.keys(defaultFilters) as (keyof Filters)[]) {
    const value = params.get(key)
    if (value !== null) (filters as unknown as Record<string, string>)[key] = value
  }
  return { project, epic, ticket: rest[0]?.toUpperCase() || null, view, filters }
}

function format(route: Route): string {
  let hash = '#/'
  if (route.project || route.ticket) {
    hash += encodeURIComponent(route.project ?? HOME)
    if (route.project && route.epic) hash += '/epic/' + encodeURIComponent(route.epic)
    else if (route.project && route.view === 'epics') hash += '/epics'
    if (route.ticket) hash += '/' + encodeURIComponent(route.ticket)
  }
  const params = new URLSearchParams()
  if (route.project && route.view !== 'list' && route.view !== 'epics') params.set('view', route.view)
  const defaults = defaultsFor(route.project ? route.epic : null)
  for (const [key, value] of Object.entries(route.filters)) {
    if (value !== defaults[key as keyof Filters]) params.set(key, value)
  }
  const query = params.toString()
  return query ? `${hash}?${query}` : hash
}

/** An epic page belongs to one project, so moving to another project leaves it. */
function resolve(current: Route, next: Partial<Route>): Route {
  const route = { ...current, ...next }
  if (next.project !== undefined && next.project !== current.project && next.epic === undefined) route.epic = null
  if (!route.project) route.epic = null
  // Entering or leaving an epic's page starts its filters over: they differ in their defaults.
  if (route.epic !== current.epic) route.filters = defaultsFor(route.epic)
  // An epic page lays its tickets out as a list or board.
  if (route.epic && route.view === 'epics') route.view = storedView()
  return route
}

class Router {
  route = $state<Route>(parse(location.hash))

  constructor() {
    window.addEventListener('hashchange', () => (this.route = parse(location.hash)))
  }

  /** Navigate with a history entry (opening a project or a ticket). */
  go(next: Partial<Route>) {
    location.hash = format(resolve(this.route, next))
  }

  /** Replace the current entry, e.g. a filter change. */
  replace(next: Partial<Route>) {
    const route = resolve(this.route, next)
    history.replaceState(null, '', format(route))
    this.route = route
  }

  setFilters(patch: Partial<Filters>) {
    this.replace({ filters: { ...this.route.filters, ...patch } })
  }

  /** On an epic page the layout applies to that epic's tickets; "epics" always leaves it. */
  setView(view: View) {
    if (view === 'epics') {
      this.replace({ view, epic: null })
    } else {
      localStorage.setItem(VIEW_KEY, view)
      this.replace({ view })
    }
  }

  href(next: Partial<Route>) {
    return format(resolve(this.route, next))
  }

  /** Link to a project's epic page, or its Epics view with no slug. Starts from a clean slate. */
  epicRoute(project: string, slug: string | null): Partial<Route> {
    return {
      project,
      epic: slug,
      ticket: null,
      view: slug ? storedView() : 'epics',
      filters: defaultsFor(slug),
    }
  }
}

export const router = new Router()

/** The project a ticket key belongs to, e.g. KARYA for KARYA-42. */
export const projectOf = (ticketKey: string) => ticketKey.slice(0, ticketKey.lastIndexOf('-'))
