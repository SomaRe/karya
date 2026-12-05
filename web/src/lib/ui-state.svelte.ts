// Open/close state of the app-level dialogs, so that any part of the UI (header
// button, sidebar, command palette, shortcuts) can trigger them.
import { projectOf, router } from './router.svelte'

export const ui = $state({
  /** The open "New ticket" dialog. project is null when it still has to be picked. */
  newTicket: null as { project: string | null } | null,
  newProject: false,
})

/** Opens the "New ticket" dialog, by default for the project on screen. */
export function openNewTicket(projectKey?: string) {
  const { project, ticket } = router.route
  ui.newTicket = { project: projectKey ?? project ?? (ticket ? projectOf(ticket) : null) }
}

export function openNewProject() {
  ui.newProject = true
}
