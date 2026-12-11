// Picks up changes made elsewhere: by agents, the CLI and other devices. The page
// asks the server for its change marker and, when that differs, reloads what it shows.

import { api, ApiError } from './api'
import { palette } from './commands.svelte'
import { busy, changes } from './mutations.svelte'

const INTERVAL_MS = 5_000
/** A phone that slept in the middle of a request may never get its answer. */
const TIMEOUT_MS = 10_000

/** The marker that what is on screen is at least as new as. */
let seen: string | null = null
/** A reload failed in a way that may pass, so it is due another try. */
let retry = false
let checking = false
let timer: ReturnType<typeof setTimeout> | undefined

/** Reloading now would get in the way: a drag, an unfinished save, or a list being picked from. */
const paused = () => busy.count > 0 || palette.open

async function check() {
  if (checking) return
  checking = true
  clearTimeout(timer)
  try {
    const { marker } = await api.changes(AbortSignal.timeout(TIMEOUT_MS))
    const reload = retry || (seen !== null && marker !== seen)
    if (reload && paused()) return // noticed again by a later check
    seen = marker
    retry = false
    if (reload) changes.version++
  } catch {
    // Out of reach; what is on screen stays, and the next check tries again.
  } finally {
    checking = false
    if (document.visibilityState === 'visible') timer = setTimeout(check, INTERVAL_MS)
  }
}

/** Starts checking, while the page is visible. Returns a function that stops it. */
export function startLiveUpdates(): () => void {
  const resume = () => document.visibilityState === 'visible' && void check()
  // Checked at once even in a background tab, so that changes made before it is first looked at are seen.
  void check()
  document.addEventListener('visibilitychange', resume)
  window.addEventListener('focus', resume)
  return () => {
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', resume)
    window.removeEventListener('focus', resume)
  }
}

/**
 * What to say about a failed load, or null to say nothing and leave the screen
 * as it is. `shown` is whether the screen already has an earlier copy of it.
 */
export function loadFailed(error: unknown, shown: boolean): string | null {
  const passing = !(error instanceof ApiError) || error.status >= 500
  if (passing) retry = true
  if (passing && shown) return null
  return error instanceof Error ? error.message : String(error)
}
