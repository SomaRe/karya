// Keyboard shortcuts: one registry drives both the key handler and the help overlay.

import { palette } from './commands.svelte'
import { clearSelection, moveSelection, openSelection, stepTicket } from './keyboard-nav'
import { router, type View } from './router.svelte'
import { openNewTicket } from './ui-state.svelte'

export const shortcutUi = $state({ help: false })

/** 'page' is no overlay open; 'panel' is only the ticket panel open. */
type Scope = 'page' | 'panel'

export interface Shortcut {
  /** Key presses in order, as KeyboardEvent.key values. */
  keys: string[]
  label: string
  group: 'General' | 'Go to' | 'Tickets'
  scopes: Scope[]
  /** Return false to leave the key to the browser. */
  run: () => void | boolean
}

const setView = (view: View) => {
  if (!router.route.project) return
  clearSelection()
  router.setView(view)
}

function focusSearch() {
  const input = document.querySelector<HTMLInputElement>('[data-shortcut-search]')
  if (input) {
    input.focus()
    input.select()
  } else {
    palette.open = true // Home has no filter box
  }
}

export const shortcuts: Shortcut[] = [
  { keys: ['/'], label: 'Search the list (the palette on Home)', group: 'General', scopes: ['page'], run: focusSearch },
  { keys: ['?'], label: 'Show keyboard shortcuts', group: 'General', scopes: ['page', 'panel'], run: () => void (shortcutUi.help = true) },
  { keys: ['g', 'h'], label: 'Home', group: 'Go to', scopes: ['page'], run: () => router.go({ project: null, ticket: null }) },
  { keys: ['g', 'l'], label: 'List view', group: 'Go to', scopes: ['page'], run: () => setView('list') },
  { keys: ['g', 'b'], label: 'Board view', group: 'Go to', scopes: ['page'], run: () => setView('board') },
  { keys: ['g', 'e'], label: 'Epics', group: 'Go to', scopes: ['page'], run: () => setView('epics') },
  { keys: ['c'], label: 'New ticket', group: 'Tickets', scopes: ['page'], run: () => openNewTicket() },
  { keys: ['j'], label: 'Select next ticket', group: 'Tickets', scopes: ['page'], run: () => moveSelection(1) },
  { keys: ['k'], label: 'Select previous ticket', group: 'Tickets', scopes: ['page'], run: () => moveSelection(-1) },
  { keys: ['Enter'], label: 'Open selected ticket', group: 'Tickets', scopes: ['page'], run: openSelection },
  { keys: ['['], label: 'Previous ticket in the panel', group: 'Tickets', scopes: ['panel'], run: () => stepTicket(-1) },
  { keys: [']'], label: 'Next ticket in the panel', group: 'Tickets', scopes: ['panel'], run: () => stepTicket(1) },
]

/** Handled outside the registry (they also work while typing), listed for the help overlay. */
export const builtins = [
  { keys: [navigator.platform.startsWith('Mac') ? '⌘K' : 'Ctrl K'], label: 'Command palette', group: 'General' },
  { keys: ['Esc'], label: 'Close, or clear the selection', group: 'General' },
]

const SEQUENCE_MS = 1500
let pending: string[] = []
let pendingAt = 0

const isTyping = (target: Element | null) =>
  !!target?.closest('input, textarea, select, [contenteditable]:not([contenteditable=false]), [role=combobox]')

/** What is in front of the page, judged from the DOM so that any new dialog counts. */
function currentScope(): Scope | null {
  const overlays = [...document.querySelectorAll('[role=dialog], [role=alertdialog], [role=listbox], [role=menu]')].filter(
    (el) => el.getAttribute('data-state') !== 'closed',
  )
  if (!overlays.length) return 'page'
  const panelOnly = overlays.length === 1 && overlays[0].matches('[data-slot=sheet-content][data-side=right]')
  return panelOnly && router.route.ticket ? 'panel' : null
}

/** ⌘K / Ctrl+K. Listened for in the capture phase so no field or list can swallow it. */
export function handlePaletteKey(event: KeyboardEvent) {
  if (event.key.toLowerCase() !== 'k' || !(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey) return
  event.preventDefault()
  event.stopPropagation()
  if (event.repeat) return
  shortcutUi.help = false
  palette.open = !palette.open
}

export function handleShortcutKey(event: KeyboardEvent) {
  const target = event.target instanceof Element ? event.target : null

  // Leave the filter box with Enter, or Esc once it is empty, to carry on with j/k.
  if (target instanceof HTMLInputElement && target.matches('[data-shortcut-search]')) {
    if (event.key === 'Enter' || (event.key === 'Escape' && !target.value)) target.blur()
    return
  }

  if (event.defaultPrevented || event.isComposing || isTyping(target)) return
  // AltGr is how some layouts type [ and ].
  if (!event.getModifierState('AltGraph') && (event.metaKey || event.ctrlKey || event.altKey)) return
  if (event.key === 'Shift') return

  const scope = currentScope()
  if (event.key === 'Escape') {
    pending = []
    if (scope === 'page') clearSelection()
    return
  }
  if (!scope) return
  // Enter on a focused link or button belongs to that control.
  if (event.key === 'Enter' && target?.closest('a, button, summary, [role=button]')) return

  if (Date.now() - pendingAt > SEQUENCE_MS) pending = []
  const available = shortcuts.filter((s) => s.scopes.includes(scope))
  const startsWith = (s: Shortcut, keys: string[]) => keys.every((key, i) => s.keys[i] === key)

  let keys = [...pending, event.key]
  if (!available.some((s) => startsWith(s, keys))) keys = [event.key]
  const match = available.find((s) => s.keys.length === keys.length && startsWith(s, keys))
  if (match) {
    pending = []
    if (match.run() !== false) event.preventDefault()
  } else if (available.some((s) => startsWith(s, keys))) {
    pending = keys
    pendingAt = Date.now()
    event.preventDefault()
  } else {
    pending = []
  }
}
