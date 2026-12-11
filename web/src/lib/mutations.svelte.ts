import { toast } from 'svelte-sonner'
import { api, isStaleRevision, type Attachment, type Epic, type EpicPatch, type NewTicket, type Note, type Project, type ProjectPatch, type Status, type Ticket, type TicketPatch } from './api'
import { projectStatusLabel, statusLabel } from './meta'
import { projectOf } from './router.svelte'

/**
 * Bumped after every write attempt, successful or not, and when something changed
 * elsewhere (see live.svelte.ts). Views read it in their
 * loading effects, so they reload and pick up the change (or, after a conflict,
 * whatever changed elsewhere).
 */
export const changes = $state({ version: 0 })

/** How many things are going on that a reload for changes made elsewhere must wait for. */
export const busy = { count: 0 }

/** Runs a write, reports it in a toast, and reloads the views either way. Rethrows on failure. */
async function write<T>(run: () => Promise<T>, success: (result: T) => string, failure: string, conflict?: string): Promise<T> {
  busy.count++
  try {
    const result = await run()
    toast.success(success(result))
    return result
  } catch (error) {
    if (conflict && isStaleRevision(error)) {
      toast.error(conflict, { description: 'Reloaded the latest version; nothing was overwritten. Try again if it still applies.' })
    } else {
      toast.error(failure, { description: error instanceof Error ? error.message : String(error) })
    }
    throw error
  } finally {
    busy.count--
    changes.version++
  }
}

/** Saves a ticket edit against the revision of the ticket passed in. */
export function updateTicket(ticket: Ticket, patch: TicketPatch): Promise<Ticket> {
  const { status } = patch
  return write(
    () => api.updateTicket(projectOf(ticket.key), ticket.key, ticket.revision, patch),
    () => (status ? `${ticket.key} moved to ${statusLabel(status)}` : `${ticket.key} saved`),
    status ? `Couldn't move ${ticket.key}` : `Couldn't save ${ticket.key}`,
    `${ticket.key} changed elsewhere`,
  )
}

export const changeStatus = (ticket: Ticket, status: Status, reason?: string) =>
  updateTicket(ticket, reason ? { status, reason } : { status })

export const createTicket = (project: string, ticket: NewTicket): Promise<Ticket> =>
  write(
    () => api.createTicket(project, ticket),
    (created) => `${created.key} created`,
    "Couldn't create the ticket",
  )

export const addNote = (ticket: Ticket, body: string): Promise<Note> =>
  write(
    () => api.addNote(projectOf(ticket.key), ticket.key, body),
    () => `Note added to ${ticket.key}`,
    `Couldn't add the note to ${ticket.key}`,
  )

export const removeAttachment = (attachment: Attachment): Promise<Attachment> =>
  write(
    () => api.deleteAttachment(attachment),
    () => `${attachment.name} removed`,
    `Couldn't remove ${attachment.name}`,
  )

export const createProject = (key: string, name: string): Promise<Project> =>
  write(
    () => api.createProject(key, name),
    (created) => `Project ${created.key} created`,
    "Couldn't create the project",
  )

export const updateProject = (project: Project, patch: ProjectPatch): Promise<Project> =>
  write(
    () => api.updateProject(project.key, patch),
    (saved) => (saved.status === project.status ? `${project.name} saved` : `${project.name} is now ${projectStatusLabel(saved.status).toLowerCase()}`),
    `Couldn't save ${project.name}`,
  )

export const createEpic = (project: string, name: string, description: string): Promise<Epic> =>
  write(
    () => api.createEpic(project, name, description),
    (created) => `Epic ${created.name} created`,
    "Couldn't create the epic",
  )

/** Edits an epic. A refusal (open tickets, a done epic) is shown with the server's own explanation. */
export const updateEpic = (project: string, epic: Epic, patch: EpicPatch): Promise<Epic> =>
  write(
    () => api.updateEpic(project, epic.slug, patch),
    () => (patch.status ? (patch.status === 'done' ? `${epic.name} marked done` : `${epic.name} reopened`) : `${epic.name} saved`),
    patch.status ? `Couldn't ${patch.status === 'done' ? 'mark' : 'reopen'} ${epic.name}${patch.status === 'done' ? ' done' : ''}` : `Couldn't save ${epic.name}`,
  )
