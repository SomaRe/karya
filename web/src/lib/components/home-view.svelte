<script lang="ts">
  import { untrack } from 'svelte'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import ProjectBadge from '$lib/components/project-badge.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import EpicProgress from '$lib/components/epic-progress.svelte'
  import TicketCard from '$lib/components/ticket-card.svelte'
  import { api, isAbort, type Project, type ProjectEpic, type Ticket } from '$lib/api'
  import { isInactive, MISC, sortEpics, statusDot } from '$lib/meta'
  import { loadFailed } from '$lib/live.svelte'
  import { changes } from '$lib/mutations.svelte'
  import { router } from '$lib/router.svelte'
  import { cn } from '$lib/utils'

  let { projects }: { projects: Project[] } = $props()

  const RECENT = 12

  // Every project's tickets; the sections below leave out those of inactive projects.
  let allTickets = $state<Ticket[]>([])
  let openEpics = $state<ProjectEpic[]>([])
  let loading = $state(true)
  let error = $state<string | null>(null)

  // The API lists one project at a time; there are few enough projects to ask each in parallel.
  $effect(() => {
    if (!projects.length) return
    void changes.version // reload after a write, here or elsewhere
    const controller = new AbortController()
    loading = untrack(() => !allTickets.length)
    Promise.all([Promise.all(projects.map((p) => api.tickets({ project: p.key }, controller.signal))), api.allEpics('open', controller.signal)])
      .then(([lists, epics]) => {
        allTickets = lists.flat()
        openEpics = epics
        error = null
      })
      .catch((e) => {
        if (!isAbort(e)) error = loadFailed(e, allTickets.length > 0)
      })
      .finally(() => {
        if (!controller.signal.aborted) loading = false
      })
    return () => controller.abort()
  })

  const projectName = $derived(new Map(projects.map((p) => [p.id, p.name])))
  let showInactive = $state(false)
  const inactiveIds = $derived(new Set(projects.filter(isInactive).map((p) => p.id)))
  const tickets = $derived(allTickets.filter((t) => !inactiveIds.has(t.project_id)))
  const open = (t: Ticket) => t.status !== 'done' && t.status !== 'cancelled'
  const newest = (a: Ticket, b: Ticket) => b.updated_at.localeCompare(a.updated_at)

  const sections = $derived([
    { title: 'Flagged', hint: 'Blockers and things needing you', list: tickets.filter((t) => t.flagged && open(t)).sort(newest) },
    { title: 'In progress', hint: '', list: tickets.filter((t) => t.status === 'in-progress').sort(newest) },
    { title: 'In review', hint: '', list: tickets.filter((t) => t.status === 'review').sort(newest) },
  ])
  // Open epics (not Misc, which is never finished) with work under way.
  const activeEpics = $derived.by(() => {
    const underway = new Set(tickets.filter((t) => t.status === 'in-progress' || t.status === 'review').map((t) => t.epic_id))
    return sortEpics(openEpics.filter((e) => e.slug !== MISC && underway.has(e.id))).sort(
      (a, b) => a.project_key.localeCompare(b.project_key),
    )
  })
  const recent = $derived([...tickets].sort(newest).slice(0, RECENT))

  const summary = $derived(
    projects.map((p) => {
      const own = allTickets.filter((t) => t.project_id === p.id)
      return {
        project: p,
        open: own.filter(open).length,
        active: own.filter((t) => t.status === 'in-progress' || t.status === 'review').length,
        flagged: own.filter((t) => t.flagged && open(t)).length,
      }
    }),
  )
</script>

<div class="flex flex-col gap-8">
  {#if error}
    <div role="alert" class="border-destructive/40 bg-destructive/5 text-destructive rounded-md border px-3 py-2 text-sm">{error}</div>
  {/if}

  <section aria-labelledby="projects-heading">
    <div class="mb-3 flex min-h-7 items-center gap-2">
      <h2 id="projects-heading" class="text-muted-foreground text-xs font-medium tracking-wide uppercase">Projects</h2>
      {#if inactiveIds.size}
        <Button size="sm" variant="ghost" class="text-muted-foreground ml-auto" aria-pressed={showInactive} onclick={() => (showInactive = !showInactive)}>
          {showInactive ? 'Hide inactive' : 'Show inactive'} <span class="tabular-nums">({inactiveIds.size})</span>
        </Button>
      {/if}
    </div>
    <div class="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
      {#each summary.filter((s) => showInactive || !isInactive(s.project)) as s (s.project.key)}
        <a
          href={router.href({ project: s.project.key, ticket: null })}
          class={cn(
            'bg-card hover:border-foreground/20 flex items-center gap-3 rounded-lg border p-3 transition-colors',
            isInactive(s.project) && 'border-dashed',
          )}
        >
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <p class="truncate text-sm font-medium">{s.project.name}</p>
              <ProjectBadge status={s.project.status} />
            </div>
            <p class="text-muted-foreground font-mono text-xs">{s.project.key}</p>
          </div>
          {#if loading}
            <Skeleton class="h-4 w-16" />
          {:else}
            <dl class="text-muted-foreground flex gap-3 text-xs tabular-nums">
              {#if s.flagged}
                <div class="text-red-600 dark:text-red-400" title="Flagged"><dt class="sr-only">Flagged</dt><dd>⚑ {s.flagged}</dd></div>
              {/if}
              {#if s.active}
                <div class="flex items-center gap-1" title="In progress or review">
                  <dt class={cn('size-1.5 rounded-full', statusDot['in-progress'])}><span class="sr-only">Active</span></dt>
                  <dd>{s.active}</dd>
                </div>
              {/if}
              <div title="Open tickets"><dt class="sr-only">Open</dt><dd>{s.open ? `${s.open} open` : 'no open work'}</dd></div>
            </dl>
          {/if}
        </a>
      {/each}
    </div>
  </section>

  {#if loading || activeEpics.length}
    <section aria-labelledby="epics-heading">
      <h2 id="epics-heading" class="text-muted-foreground mb-3 text-xs font-medium tracking-wide uppercase">
        Active epics {#if !loading}<span class="tabular-nums">({activeEpics.length})</span>{/if}
        <span class="ml-1 tracking-normal normal-case">· open epics with work in progress or in review</span>
      </h2>
      <div class="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
        {#if loading}
          {#each { length: 3 } as _, i (i)}<Skeleton class="h-16 rounded-lg" />{/each}
        {:else}
          {#each activeEpics as epic (epic.id)}
            <a
              href={router.href(router.epicRoute(epic.project_key, epic.slug))}
              data-active-epic={epic.slug}
              class="bg-card hover:border-foreground/20 flex flex-col gap-1.5 rounded-lg border p-3 transition-colors"
            >
              <div class="flex items-baseline gap-2">
                <span class="text-muted-foreground font-mono text-xs">{epic.project_key}</span>
                <span class="min-w-0 truncate text-sm font-medium">{epic.name}</span>
              </div>
              <EpicProgress progress={epic.progress} />
            </a>
          {/each}
        {/if}
      </div>
    </section>
  {/if}

  {#each sections as section (section.title)}
    {#if loading || section.list.length}
      <section>
        <h2 class="text-muted-foreground mb-3 text-xs font-medium tracking-wide uppercase">
          {section.title}
          {#if !loading}<span class="tabular-nums">({section.list.length})</span>{/if}
          {#if section.hint}<span class="ml-1 tracking-normal normal-case">· {section.hint}</span>{/if}
        </h2>
        <div class="grid grid-cols-1 gap-2 md:grid-cols-2 xl:grid-cols-3">
          {#if loading}
            {#each { length: 3 } as _, i (i)}<Skeleton class="h-20 rounded-lg" />{/each}
          {:else}
            {#each section.list as ticket (ticket.key)}
              <TicketCard {ticket} projectName={projectName.get(ticket.project_id)} />
            {/each}
          {/if}
        </div>
      </section>
    {/if}
  {/each}

  {#if !loading && sections.every((s) => !s.list.length)}
    <p class="text-muted-foreground text-sm">Nothing is in progress, in review or flagged.</p>
  {/if}

  <section>
    <h2 class="text-muted-foreground mb-3 text-xs font-medium tracking-wide uppercase">Recently updated</h2>
    <div class="grid grid-cols-1 gap-2 md:grid-cols-2 xl:grid-cols-3">
      {#if loading}
        {#each { length: 6 } as _, i (i)}<Skeleton class="h-20 rounded-lg" />{/each}
      {:else}
        {#each recent as ticket (ticket.key)}
          <TicketCard {ticket} projectName={projectName.get(ticket.project_id)} showStatus />
        {/each}
      {/if}
    </div>
  </section>
</div>
