import type { Epic, EpicProgress, Priority, Project, ProjectStatus, Status, TicketType } from './api'

export const statuses: { value: Status; label: string }[] = [
  { value: 'backlog', label: 'Backlog' },
  { value: 'in-progress', label: 'In progress' },
  { value: 'review', label: 'Review' },
  { value: 'done', label: 'Done' },
  { value: 'cancelled', label: 'Cancelled' },
]

export const priorities: { value: Priority; label: string }[] = [
  { value: 'high', label: 'High' },
  { value: 'medium', label: 'Medium' },
  { value: 'low', label: 'Low' },
]

export const types: { value: TicketType; label: string }[] = [
  { value: 'task', label: 'Task' },
  { value: 'bug', label: 'Bug' },
  { value: 'spike', label: 'Spike' },
]

export const statusLabel = (s: Status) => statuses.find((x) => x.value === s)?.label ?? s
export const priorityLabel = (p: Priority) => priorities.find((x) => x.value === p)?.label ?? p
export const typeLabel = (t: TicketType) => types.find((x) => x.value === t)?.label ?? t

/** Tailwind classes for the small coloured dot shown next to a status. */
export const statusDot: Record<Status, string> = {
  backlog: 'bg-zinc-400 dark:bg-zinc-500',
  'in-progress': 'bg-blue-500',
  review: 'bg-amber-500',
  done: 'bg-emerald-500',
  cancelled: 'bg-zinc-300 dark:bg-zinc-700',
}

export const priorityText: Record<Priority, string> = {
  high: 'text-red-600 dark:text-red-400',
  medium: 'text-foreground',
  low: 'text-muted-foreground',
}

const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })

export function formatDate(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.valueOf()) ? 'Unknown' : dateFormat.format(date)
}

const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })
const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 31536000],
  ['month', 2592000],
  ['week', 604800],
  ['day', 86400],
  ['hour', 3600],
  ['minute', 60],
]

export function timeAgo(value: string, now = Date.now()): string {
  const seconds = (new Date(value).valueOf() - now) / 1000
  if (Number.isNaN(seconds)) return 'Unknown'
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) return relative.format(Math.round(seconds / size), unit)
  }
  return 'just now'
}

/** The slug of every project's built-in epic; it can't be renamed or marked done. */
export const MISC = 'misc'

/** Name order, with Misc last. */
export const sortEpics = <T extends Epic>(epics: T[]): T[] =>
  [...epics].sort((a, b) => Number(a.slug === MISC) - Number(b.slug === MISC) || a.name.localeCompare(b.name))

export const projectStatuses: { value: ProjectStatus; label: string; hint: string }[] = [
  { value: 'active', label: 'Active', hint: 'You are working on it.' },
  { value: 'experiment', label: 'Experiment', hint: 'Trying it out; it might go nowhere.' },
  { value: 'stable', label: 'Stable', hint: 'Works and is in use, with few or no changes expected.' },
  { value: 'paused', label: 'Paused', hint: 'You plan to come back to it.' },
  { value: 'abandoned', label: 'Abandoned', hint: 'Stopped for good.' },
]

export const projectStatusLabel = (s: ProjectStatus) => projectStatuses.find((x) => x.value === s)?.label ?? s

export const projectStatusBadge: Record<ProjectStatus, string> = {
  active: 'border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400',
  experiment: 'border-violet-500/40 bg-violet-500/10 text-violet-700 dark:text-violet-400',
  stable: 'border-sky-500/40 bg-sky-500/10 text-sky-700 dark:text-sky-400',
  paused: 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400',
  abandoned: 'border-border bg-muted text-muted-foreground',
}

/** Paused and abandoned projects stay out of the way. */
export const isInactive = (p: Project) => p.status === 'paused' || p.status === 'abandoned'

/** Done out of the tickets that count: cancelled ones are neither progress nor work left. */
export const progressOf = (p: EpicProgress) => ({ done: p.done, of: p.total - p.cancelled })

/** The first non-empty line of a markdown text, as plain text. */
export function firstLine(markdown: string): string {
  const line = markdown.split('\n').find((l) => l.trim()) ?? ''
  return line
    .replace(/^\s*(#{1,6}\s+|[-*+]\s+|>\s*|\d+[.)]\s+)/, '')
    .replace(/[*_`]/g, '')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .trim()
}
