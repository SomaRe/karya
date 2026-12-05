import { toast } from 'svelte-sonner'
import { ApiError, api, type Status, type Ticket } from './api'
import { statusLabel } from './meta'
import { projectOf } from './router.svelte'

/**
 * Bumped after every write attempt, successful or not. Views that show tickets
 * read it in their loading effects, so they reload and pick up the change (or,
 * after a conflict, whatever changed elsewhere).
 */
export const changes = $state({ version: 0 })

export async function changeStatus(ticket: Ticket, status: Status, reason?: string): Promise<Ticket> {
  try {
    const updated = await api.setStatus(projectOf(ticket.key), ticket.key, ticket.revision, status, reason)
    toast.success(`${ticket.key} moved to ${statusLabel(status)}`)
    return updated
  } catch (error) {
    if (error instanceof ApiError && error.status === 409) {
      toast.error(`${ticket.key} changed elsewhere`, { description: 'Reloaded the latest version. Try again if it still applies.' })
    } else {
      toast.error(`Couldn't move ${ticket.key}`, { description: error instanceof Error ? error.message : String(error) })
    }
    throw error
  } finally {
    changes.version++
  }
}
