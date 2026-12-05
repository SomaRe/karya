<script lang="ts">
  import KanbanIcon from '@lucide/svelte/icons/square-kanban'
  import ListIcon from '@lucide/svelte/icons/list'
  import PlusIcon from '@lucide/svelte/icons/plus'
  import AppDialogs from '$lib/components/app-dialogs.svelte'
  import AppSidebar from '$lib/components/app-sidebar.svelte'
  import CommandPalette from '$lib/components/command-palette.svelte'
  import PaletteButton from '$lib/components/palette-button.svelte'
  import ShortcutsHelp from '$lib/components/shortcuts-help.svelte'
  import HomeView from '$lib/components/home-view.svelte'
  import TicketBoard from '$lib/components/ticket-board.svelte'
  import TicketFilters from '$lib/components/ticket-filters.svelte'
  import TicketPanel from '$lib/components/ticket-panel.svelte'
  import TicketTable from '$lib/components/ticket-table.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import { Separator } from '$lib/components/ui/separator/index.js'
  import * as Sidebar from '$lib/components/ui/sidebar/index.js'
  import * as ToggleGroup from '$lib/components/ui/toggle-group/index.js'
  import { api, isAbort, type Area, type Project, type Ticket, type TicketQuery } from '$lib/api'
  import { Toaster } from '$lib/components/ui/sonner/index.js'
  import { changes } from '$lib/mutations.svelte'
  import { router, type View } from '$lib/router.svelte'
  import { openNewTicket } from '$lib/ui-state.svelte'
  import { theme } from '$lib/theme.svelte'

  let projects = $state<Project[]>([])
  let projectsLoading = $state(true)
  let areas = $state<Area[]>([])
  let tickets = $state<Ticket[]>([])
  let ticketsLoading = $state(false)
  let error = $state<string | null>(null)

  const projectKey = $derived(router.route.project)
  const project = $derived(projects.find((p) => p.key === projectKey))
  const filters = $derived(router.route.filters)
  const view = $derived(router.route.view)

  $effect(() => {
    void changes.version // a project may have been created
    api
      .projects()
      .then((list) => (projects = list))
      .catch((e) => (error = e instanceof Error ? e.message : String(e)))
      .finally(() => (projectsLoading = false))
  })

  $effect(() => {
    void projectKey
    areas = []
  })

  $effect(() => {
    if (!projectKey) return
    void changes.version // an area may have been created
    const controller = new AbortController()
    api
      .areas(projectKey, controller.signal)
      .then((list) => (areas = list))
      .catch(() => {})
    return () => controller.abort()
  })

  $effect(() => {
    if (!projectKey) return
    void changes.version // reload after every write
    const query: TicketQuery = { project: projectKey }
    const { status, area, type, priority, flagged, search } = filters
    // The board shows every status as its own column, so it ignores the status filter.
    const statusFilter = view === 'board' ? 'all' : status
    if (statusFilter !== 'open' && statusFilter !== 'all') query.status = statusFilter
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
        tickets = statusFilter === 'open' ? list.filter((t) => t.status !== 'done' && t.status !== 'cancelled') : list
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
    document.title = project ? `${project.name} · Karya` : projectKey ? 'Karya' : 'Home · Karya'
  })
</script>

<Sidebar.Provider>
  <AppSidebar {projects} loading={projectsLoading} />
  <Sidebar.Inset class="min-w-0">
    <header class="bg-background/95 sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b px-4 backdrop-blur">
      <Sidebar.Trigger class="-ml-1 max-md:size-10" />
      <Separator orientation="vertical" class="mr-1 data-[orientation=vertical]:h-4" />
      {#if projectKey}
        <h1 class="truncate font-semibold">{project?.name ?? projectKey}</h1>
        <span class="text-muted-foreground hidden font-mono text-xs sm:inline">{projectKey}</span>
        <span class="text-muted-foreground ml-auto text-xs whitespace-nowrap tabular-nums max-sm:invisible max-sm:w-0 max-sm:overflow-hidden">
          {tickets.length} ticket{tickets.length === 1 ? '' : 's'}
        </span>
        <ToggleGroup.Root
          type="single"
          size="sm"
          variant="outline"
          value={view}
          onValueChange={(v) => v && router.setView(v as View)}
          aria-label="View"
        >
          <ToggleGroup.Item value="list" aria-label="List view"><ListIcon /></ToggleGroup.Item>
          <ToggleGroup.Item value="board" aria-label="Board view"><KanbanIcon /></ToggleGroup.Item>
        </ToggleGroup.Root>
        <Button size="sm" onclick={() => openNewTicket(projectKey)} disabled={!project} aria-label="New ticket">
          <PlusIcon />
          <span class="hidden sm:inline">New ticket</span>
        </Button>
      {:else}
        <h1 class="font-semibold">Home</h1>
      {/if}
      <PaletteButton class={projectKey ? '' : 'ml-auto'} />
    </header>

    <main class="flex min-w-0 flex-col gap-4 p-4 md:p-6">
      {#if error}
        <div role="alert" class="border-destructive/40 bg-destructive/5 text-destructive rounded-md border px-3 py-2 text-sm">
          {error}
        </div>
      {/if}

      {#if projectKey}
        <TicketFilters {areas} hideStatus={view === 'board'} />
        {#if view === 'board'}
          <TicketBoard {tickets} {areas} loading={ticketsLoading} />
        {:else}
          <TicketTable {tickets} {areas} loading={ticketsLoading} />
        {/if}
      {:else if !projectsLoading && !projects.length}
        <p class="text-muted-foreground py-12 text-center text-sm">
          No projects yet. Create one with <code class="font-mono">karya project create</code>.
        </p>
      {:else if !projectsLoading}
        <HomeView {projects} />
      {/if}
    </main>
  </Sidebar.Inset>
</Sidebar.Provider>

<TicketPanel />
<AppDialogs />
<Toaster position="bottom-right" theme={theme.resolved} />
<CommandPalette {projects} />
<ShortcutsHelp />
