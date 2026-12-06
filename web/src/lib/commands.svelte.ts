// The command palette's contents, as data. A new action is one entry in `actions`.

import { router, defaultFilters, projectOf, type View } from './router.svelte'
import { shortcutUi } from './shortcuts.svelte'
import { theme, themeModes } from './theme.svelte'
import type { Project, ProjectEpic, Ticket } from './api'
import { statusLabel } from './meta'
import { openNewEpic, openNewProject, openNewTicket } from './ui-state.svelte'

export type CommandGroup = 'Actions' | 'Projects' | 'Epics' | 'Tickets'

export interface Command {
  id: string
  label: string
  group: CommandGroup
  /** Extra strings that find the command. For projects and tickets the first is the key. */
  keywords: string[]
  run: () => void
  /** Secondary text; matched only together with other words. */
  hint?: string
  /** Keys shown on the right, e.g. "g h". */
  shortcut?: string
  /** Leave the command out when this returns false. */
  when?: () => boolean
}

export const palette = $state({ open: false })

const inProject = () => router.route.project !== null

export const actions: Command[] = [
  { id: 'home', label: 'Go to Home', group: 'Actions', keywords: ['dashboard'], shortcut: 'g h', run: () => router.go({ project: null, ticket: null }) },
  { id: 'view-list', label: 'Switch to list view', group: 'Actions', keywords: ['table'], shortcut: 'g l', when: inProject, run: () => showView('list') },
  { id: 'view-board', label: 'Switch to board view', group: 'Actions', keywords: ['kanban', 'columns'], shortcut: 'g b', when: inProject, run: () => showView('board') },
  { id: 'view-epics', label: 'Show epics', group: 'Actions', keywords: ['epic list', 'view epics'], shortcut: 'g e', when: inProject, run: () => showView('epics') },
  ...themeModes.map(
    (mode): Command => ({
      id: `theme-${mode.value}`,
      label: `Theme: ${mode.label}`,
      group: 'Actions',
      keywords: ['appearance', 'mode', `${mode.value} theme`],
      run: () => theme.set(mode.value),
    }),
  ),
  { id: 'new-ticket', label: 'New ticket', group: 'Actions', keywords: ['create', 'add'], shortcut: 'c', run: () => openNewTicket() },
  { id: 'new-epic', label: 'New epic', group: 'Actions', keywords: ['create', 'add'], when: inProject, run: () => openNewEpic() },
  { id: 'new-project', label: 'New project', group: 'Actions', keywords: ['create', 'add'], run: () => openNewProject() },
  { id: 'shortcuts', label: 'Show keyboard shortcuts', group: 'Actions', keywords: ['help', 'keys'], shortcut: '?', run: () => (shortcutUi.help = true) },
]

function showView(view: View) {
  router.setView(view)
  if (router.route.ticket) router.go({ ticket: null })
}

/** Opening something in another project drops the epic filter, since epics belong to a project. */
const filtersFor = (project: string) =>
  router.route.project === project ? router.route.filters : { ...defaultFilters }

export const projectCommands = (projects: Project[]): Command[] =>
  projects.map((p) => ({
    id: `project-${p.key}`,
    label: p.name,
    group: 'Projects',
    keywords: [p.key],
    run: () => router.go({ project: p.key, ticket: null, filters: filtersFor(p.key) }),
  }))

export const epicCommands = (epics: ProjectEpic[], projects: Project[]): Command[] => {
  const names = new Map(projects.map((p) => [p.key, p.name]))
  return epics.map((e) => ({
    id: `epic-${e.project_key}-${e.slug}`,
    label: e.name,
    group: 'Epics',
    keywords: [e.slug, e.project_key],
    hint: `${names.get(e.project_key) ?? ''} epic ${e.status}`,
    run: () => router.go(router.epicRoute(e.project_key, e.slug)),
  }))
}

export const ticketCommands = (tickets: Ticket[], projects: Project[]): Command[] => {
  const names = new Map(projects.map((p) => [p.id, p.name]))
  return tickets.map((t) => ({
    id: `ticket-${t.key}`,
    label: t.title,
    group: 'Tickets',
    keywords: [t.key],
    hint: `${names.get(t.project_id) ?? ''} ${statusLabel(t.status)}`,
    run: () => {
      const project = projectOf(t.key)
      router.go({ project, ticket: t.key, filters: filtersFor(project) })
    },
  }))
}
