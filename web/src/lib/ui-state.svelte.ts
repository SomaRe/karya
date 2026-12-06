// Open/close state of the app-level dialogs, so that any part of the UI (header
// button, sidebar, command palette, shortcuts) can trigger them.
import { projectOf, router } from './router.svelte'

export const ui = $state({
  /**
   * The open "New ticket" dialog. project is null when it still has to be picked;
   * epic is the slug of the epic on screen, if any (the dialog falls back to Misc).
   */
  newTicket: null as { project: string | null; epic: string } | null,
  newProject: false,
  /** The open "New epic" dialog. */
  newEpic: null as { project: string } | null,
})

/** Opens the "New ticket" dialog, by default for the project on screen. */
export function openNewTicket(projectKey?: string) {
  const { project, ticket, epic, filters } = router.route
  const target = projectKey ?? project ?? (ticket ? projectOf(ticket) : null)
  // The epic being viewed or filtered, when the ticket goes into that same project.
  const current = target === project ? (epic ?? filters.epic) : ''
  ui.newTicket = { project: target, epic: current }
}

/** Opens the "New epic" dialog for the project on screen (it needs one). */
export function openNewEpic(projectKey?: string) {
  const { project, ticket } = router.route
  const target = projectKey ?? project ?? (ticket ? projectOf(ticket) : null)
  if (target) ui.newEpic = { project: target }
}

export function openNewProject() {
  ui.newProject = true
}
