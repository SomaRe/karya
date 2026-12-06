// j/k selection and [ ] stepping. Both follow what is on screen: any element
// with data-ticket-key inside the main region (list rows, board cards), in page order.

import { router } from './router.svelte'

const SELECTED = 'data-kbd-selected'

let current: HTMLElement | null = null
let lastIndex = -1

const items = () => [...document.querySelectorAll<HTMLElement>('[data-slot=sidebar-inset] [data-ticket-key]')]

export const selected = () => (current?.isConnected && current.hasAttribute(SELECTED) ? current : null)

function select(element: HTMLElement, index: number) {
  current?.removeAttribute(SELECTED)
  current = element
  lastIndex = index
  element.setAttribute(SELECTED, '')
  element.scrollIntoView({ block: 'nearest', inline: 'nearest' })
}

export function clearSelection() {
  current?.removeAttribute(SELECTED)
  current = null
  lastIndex = -1
}

export function moveSelection(delta: 1 | -1) {
  const list = items()
  if (!list.length) return
  // A focused button would otherwise take the following Enter.
  if (document.activeElement instanceof HTMLElement) document.activeElement.blur()
  const at = selected() ? list.indexOf(current!) : -1
  let next: number
  if (at >= 0) next = at + delta
  else if (lastIndex >= 0) next = lastIndex // the selected element was replaced by a reload
  else next = delta > 0 ? 0 : list.length - 1
  next = Math.max(0, Math.min(list.length - 1, next))
  select(list[next], next)
}

/** Returns false when nothing is selected, so Enter keeps its normal meaning. */
export function openSelection(): boolean {
  const key = selected()?.dataset.ticketKey
  if (!key) return false
  router.go({ ticket: key })
  return true
}

/** Show the previous or next ticket of the list behind the panel. */
export function stepTicket(delta: 1 | -1) {
  const list = items()
  const keys = [...new Set(list.map((el) => el.dataset.ticketKey!))]
  const at = keys.indexOf(router.route.ticket ?? '')
  const key = at < 0 ? undefined : keys[at + delta]
  if (!key) return
  const index = list.findIndex((el) => el.dataset.ticketKey === key)
  select(list[index], index)
  // Replace, so Back closes the panel instead of walking through every ticket seen.
  router.replace({ ticket: key })
}
