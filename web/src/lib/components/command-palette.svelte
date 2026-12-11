<script lang="ts">
  import { tick, untrack } from 'svelte'
  import ProjectBadge from '$lib/components/project-badge.svelte'
  import StatusBadge from '$lib/components/status-badge.svelte'
  import * as Command from '$lib/components/ui/command/index.js'
  import type { Project } from '$lib/api'
  import { search, type Section } from '$lib/command-search'
  import { actions, epicCommands, palette, projectCommands, ticketCommands, type Command as Entry } from '$lib/commands.svelte'
  import EpicProgress from '$lib/components/epic-progress.svelte'
  import { changes } from '$lib/mutations.svelte'
  import { ticketIndex } from '$lib/ticket-index.svelte'

  let { projects }: { projects: Project[] } = $props()

  const RECENT = 5

  let query = $state('')
  let value = $state('')
  let list = $state<HTMLElement | null>(null)

  $effect(() => {
    if (!palette.open) return
    const version = changes.version
    const known = projects
    untrack(() => ticketIndex.load(known, version))
  })

  $effect(() => {
    if (!palette.open) query = ''
  })

  const projectByCommand = $derived(new Map(projects.map((p) => [`project-${p.key}`, p])))
  const ticketByCommand = $derived(new Map(ticketIndex.tickets.map((t) => [`ticket-${t.key}`, t])))
  const allEpics = $derived(epicCommands(ticketIndex.epics, projects))
  const epicByCommand = $derived(new Map(allEpics.map((c, i) => [c.id, ticketIndex.epics[i]])))
  const allTickets = $derived(ticketCommands(ticketIndex.tickets, projects))

  const sections = $derived.by((): Section[] => {
    if (!palette.open) return []
    const available = actions.filter((a) => a.when?.() ?? true)
    const projectList = projectCommands(projects)
    if (query.trim()) return search([...available, ...projectList, ...allEpics, ...allTickets], query)
    const recent = [...ticketIndex.tickets].sort((a, b) => b.updated_at.localeCompare(a.updated_at)).slice(0, RECENT)
    const empty: Section[] = [
      { group: 'Actions', commands: available },
      { group: 'Projects', commands: projectList },
      { group: 'Tickets', commands: ticketCommands(recent, projects) },
    ]
    return empty.filter((s) => s.commands.length)
  })

  // Results are ranked here, so after they change put the highlight back on the first one.
  const first = $derived(sections[0]?.commands[0]?.id ?? '')
  $effect(() => {
    void query
    const id = first
    tick().then(() => {
      value = id
      if (list) list.scrollTop = 0
    })
  })

  async function run(command: Entry) {
    palette.open = false
    // Let the dialog go before the action opens another one or moves focus.
    await tick()
    command.run()
  }
</script>

<Command.Dialog
  bind:open={palette.open}
  bind:value
  shouldFilter={false}
  vimBindings={false}
  loop
  title="Command palette"
  description="Jump to a project, epic or ticket, or run an action"
  class="grid-cols-[minmax(0,1fr)] max-sm:top-3 sm:top-[18vh] sm:max-w-xl"
>
  <Command.Input bind:value={query} placeholder="Search tickets, epics, projects and actions" />
  <Command.List bind:ref={list} class="max-h-[min(26rem,60svh)]">
    {#if ticketIndex.error}
      <p role="alert" class="text-destructive px-3 py-2 text-xs">Couldn't load tickets: {ticketIndex.error}</p>
    {/if}
    {#if !sections.length}
      <p class="text-muted-foreground py-6 text-center text-sm">
        {ticketIndex.loading ? 'Loading tickets…' : 'No results.'}
      </p>
    {/if}
    {#each sections as section (section.group)}
      <Command.Group heading={!query.trim() && section.group === 'Tickets' ? 'Recently updated' : section.group} value={section.group}>
        {#each section.commands as command (command.id)}
          {@const ticket = ticketByCommand.get(command.id)}
          {@const epic = epicByCommand.get(command.id)}
          <Command.Item value={command.id} onSelect={() => run(command)} class="[&>svg:last-child]:hidden">
            {#if ticket}
              <span class="text-muted-foreground w-20 shrink-0 truncate font-mono text-xs">{ticket.key}</span>
              <span class="min-w-0 flex-1 truncate">{command.label}</span>
              <StatusBadge status={ticket.status} class="text-muted-foreground text-xs max-sm:text-[0px] max-sm:gap-0" />
            {:else if epic}
              <span class="text-muted-foreground w-20 shrink-0 truncate font-mono text-xs">{epic.project_key}</span>
              <span class="min-w-0 flex-1 truncate">{command.label}</span>
              <EpicProgress progress={epic.progress} status={epic.status} compact class="max-sm:hidden" />
            {:else}
              <span class="min-w-0 flex-1 truncate">{command.label}</span>
              {#if command.group === 'Projects'}
                {@const project = projectByCommand.get(command.id)}
                {#if project}<ProjectBadge status={project.status} />{/if}
                <span class="text-muted-foreground font-mono text-xs">{command.keywords[0]}</span>
              {:else if command.shortcut}
                <Command.Shortcut class="max-sm:hidden">{command.shortcut}</Command.Shortcut>
              {/if}
            {/if}
          </Command.Item>
        {/each}
      </Command.Group>
    {/each}
    {#if sections.length && ticketIndex.loading && !ticketIndex.tickets.length}
      <p class="text-muted-foreground px-3 py-2 text-xs">Loading tickets…</p>
    {/if}
  </Command.List>
</Command.Dialog>
