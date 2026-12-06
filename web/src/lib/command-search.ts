import type { Command } from './commands.svelte'

const compact = (s: string) => s.replace(/[\s-]+/g, '')

/** How well a command matches a lower-case, trimmed, non-empty query. 0 is no match. */
export function score(command: Command, query: string): number {
  const label = command.label.toLowerCase()
  const keywords = command.keywords.map((k) => k.toLowerCase())
  const key = command.group === 'Actions' ? undefined : keywords[0]

  // An exact key, also typed as "karya 7" or "karya7", beats everything.
  if (key && compact(key) === compact(query)) return 100
  if (label === query || keywords.includes(query)) return 90
  // A bare number finds the tickets with that number.
  if (command.group === 'Tickets' && /^\d+$/.test(query) && key?.endsWith(`-${query}`)) return 85
  if (label.startsWith(query)) return 80
  if (keywords.some((k) => k.startsWith(query))) return 70
  if ((' ' + label).includes(' ' + query)) return 60
  if (label.includes(query) || keywords.some((k) => k.includes(query))) return 50
  const all = `${label} ${keywords.join(' ')} ${command.hint?.toLowerCase() ?? ''}`
  return query.split(/\s+/).every((word) => all.includes(word)) ? 30 : 0
}

export interface Section {
  group: Command['group']
  commands: Command[]
}

const order: Command['group'][] = ['Actions', 'Projects', 'Epics', 'Tickets']

/**
 * Matching commands by group, the group holding the best match first. Equal
 * matches keep the order they were given in.
 */
export function search(commands: Command[], text: string, limit = 40): Section[] {
  const query = text.trim().toLowerCase()
  const matches = commands
    .map((command) => ({ command, score: score(command, query) }))
    .filter((m) => m.score > 0)
    .sort((a, b) => b.score - a.score)
  return order
    .map((group) => {
      const own = matches.filter((m) => m.command.group === group)
      return { group, best: own[0]?.score ?? 0, commands: own.slice(0, limit).map((m) => m.command) }
    })
    .filter((s) => s.commands.length)
    .sort((a, b) => b.best - a.best)
}
