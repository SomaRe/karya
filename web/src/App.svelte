<script lang="ts">
  import AppSidebar from '$lib/components/app-sidebar.svelte'
  import TicketFilters from '$lib/components/ticket-filters.svelte'
  import TicketPanel from '$lib/components/ticket-panel.svelte'
  import TicketTable from '$lib/components/ticket-table.svelte'
  import { Separator } from '$lib/components/ui/separator/index.js'
  import * as Sidebar from '$lib/components/ui/sidebar/index.js'
  import { api, isAbort, type Area, type Project, type Ticket, type TicketQuery } from '$lib/api'
  import { router } from '$lib/router.svelte'

  const LAST_PROJECT = 'karya:last-project'

  let projects = $state<Project[]>([])
  let projectsLoading = $state(true)
  let areas = $state<Area[]>([])
  let tickets = $state<Ticket[]>([])
  let ticketsLoading = $state(false)
  let error = $state<string | null>(null)

  const projectKey = $derived(router.route.project)
  const project = $derived(projects.find((p) => p.key === projectKey))
  const filters = $derived(router.route.filters)

  // Projects, once. Without a project in the URL, reopen the last one viewed.
  $effect(() => {
    api
      .projects()
      .then((list) => {
        projects = list
        if (!router.route.project && list.length) {
          const last = localStorage.getItem(LAST_PROJECT)
          const key = list.some((p) => p.key === last) ? last! : list[0].key
          router.replace({ project: key })
        }
      })
      .catch((e) => (error = e instanceof Error ? e.message : String(e)))
      .finally(() => (projectsLoading = false))
  })

  $effect(() => {
    if (projectKey) localStorage.setItem(LAST_PROJECT, projectKey)
  })

  $effect(() => {
    if (!projectKey) return
    const controller = new AbortController()
    areas = []
    api
      .areas(projectKey, controller.signal)
      .then((list) => (areas = list))
      .catch(() => {})
    return () => controller.abort()
  })

  $effect(() => {
    if (!projectKey) return
    const query: TicketQuery = { project: projectKey }
    const { status, area, type, priority, flagged, search } = filters
    if (status !== 'open' && status !== 'all') query.status = status
    if (area) query.area = area
    if (type) query.type = type
    if (priority) query.priority = priority
    if (flagged) query.flagged = flagged === 'true'
    if (search) query.search = search

    const controller = new AbortController()
    ticketsLoading = true
    api
      .tickets(query, controller.signal)
      .then((list) => {
        // "Open" is a UI-only view: everything not finished. The API filters one status at a time.
        tickets = status === 'open' ? list.filter((t) => t.status !== 'done' && t.status !== 'cancelled') : list
        error = null
      })
      .catch((e) => {
        if (isAbort(e)) return
        tickets = []
        error = e instanceof Error ? e.message : String(e)
      })
      .finally(() => {
        if (!controller.signal.aborted) ticketsLoading = false
      })
    return () => controller.abort()
  })

  $effect(() => {
    document.title = project ? `${project.name} · Karya` : 'Karya'
  })
</script>

<Sidebar.Provider>
  <AppSidebar {projects} loading={projectsLoading} />
  <Sidebar.Inset class="min-w-0">
    <header class="bg-background/95 sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b px-4 backdrop-blur">
      <Sidebar.Trigger class="-ml-1" />
      <Separator orientation="vertical" class="mr-1 data-[orientation=vertical]:h-4" />
      {#if project}
        <h1 class="truncate font-semibold">{project.name}</h1>
        <span class="text-muted-foreground font-mono text-xs">{project.key}</span>
        <span class="text-muted-foreground ml-auto text-xs tabular-nums">
          {tickets.length} ticket{tickets.length === 1 ? '' : 's'}
        </span>
      {:else}
        <h1 class="font-semibold">Karya</h1>
      {/if}
    </header>

    <main class="flex flex-col gap-4 p-4 md:p-6">
      {#if error}
        <div role="alert" class="border-destructive/40 bg-destructive/5 text-destructive rounded-md border px-3 py-2 text-sm">
          {error}
        </div>
      {/if}

      {#if projectKey}
        <TicketFilters {areas} />
        <TicketTable {tickets} {areas} loading={ticketsLoading} />
      {:else if !projectsLoading && !projects.length}
        <p class="text-muted-foreground py-12 text-center text-sm">
          No projects yet. Create one with <code class="font-mono">karya project create</code>.
        </p>
      {/if}
    </main>
  </Sidebar.Inset>
</Sidebar.Provider>

{#if projectKey}
  <TicketPanel project={projectKey} {areas} />
{/if}
