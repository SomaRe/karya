import { toast } from 'svelte-sonner'
import { ApiError, api, type Area, type NewTicket, type Note, type Project, type Status, type Ticket, type TicketPatch } from './api'
import { statusLabel } from './meta'
import { projectOf } from './router.svelte'

/**
 * Bumped after every write attempt, successful or not. Views read it in their
 * loading effects, so they reload and pick up the change (or, after a conflict,
 * whatever changed elsewhere).
 */
export const changes = $state({ version: 0 })

/** Runs a write, reports it in a toast, and reloads the views either way. Rethrows on failure. */
async function write<T>(run: () => Promise<T>, success: (result: T) => string, failure: string, conflict?: string): Promise<T> {
  try {
    const result = await run()
    toast.success(success(result))
    return result
  } catch (error) {
    if (conflict && error instanceof ApiError && error.status === 409) {
      toast.error(conflict, { description: 'Reloaded the latest version; nothing was overwritten. Try again if it still applies.' })
    } else {
      toast.error(failure, { description: error instanceof Error ? error.message : String(error) })
    }
    throw error
  } finally {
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

export const createProject = (key: string, name: string): Promise<Project> =>
  write(
    () => api.createProject(key, name),
    (created) => `Project ${created.key} created`,
    "Couldn't create the project",
  )

export const createArea = (project: string, name: string): Promise<Area> =>
  write(
    () => api.createArea(project, name),
    (created) => `Area ${created.name} created`,
    "Couldn't create the area",
  )
