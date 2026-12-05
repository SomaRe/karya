// Unsaved text typed into the ticket panel. It lives outside the components so
// that closing the panel or following a link doesn't throw it away; it is gone
// on page reload.
import { SvelteMap } from 'svelte/reactivity'

export interface Draft {
  /** What the user has typed. */
  text: string
  /** The saved value the edit started from; if the ticket no longer has it, someone else changed it. */
  base: string
}

export const drafts = new SvelteMap<string, Draft>()
