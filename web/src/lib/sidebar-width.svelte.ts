// The desktop sidebar's width, dragged by the user and kept in the browser.

const KEY = 'karya:sidebar-width'

export const MIN = 200
export const MAX = 480
const DEFAULT = 256
/** Dragged narrower than this, the sidebar closes. */
export const CLOSE_BELOW = 130

export const clampWidth = (width: number) => Math.round(Math.min(MAX, Math.max(MIN, width)))

function stored(): number {
  try {
    const value = Number(localStorage.getItem(KEY))
    return value > 0 ? clampWidth(value) : DEFAULT
  } catch {
    return DEFAULT
  }
}

export const sidebarWidth = $state({ value: stored(), dragging: false })

/** Remembers the current width. */
export function saveWidth() {
  try {
    localStorage.setItem(KEY, String(sidebarWidth.value))
  } catch {
    // Storage is blocked: the width lasts until the page is reloaded.
  }
}

export function resetWidth() {
  sidebarWidth.value = DEFAULT
  saveWidth()
}
