<script lang="ts">
  import { onMount } from 'svelte'
  import LayersIcon from '@lucide/svelte/icons/layers'
  import KanbanIcon from '@lucide/svelte/icons/square-kanban'
  import ListIcon from '@lucide/svelte/icons/list'
  import PlusIcon from '@lucide/svelte/icons/plus'
  import AppDialogs from '$lib/components/app-dialogs.svelte'
  import AppSidebar from '$lib/components/app-sidebar.svelte'
  import EpicHeader from '$lib/components/epic-header.svelte'
  import EpicsView from '$lib/components/epics-view.svelte'
  import CommandPalette from '$lib/components/command-palette.svelte'
  import ProjectStatus from '$lib/components/project-status.svelte'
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
  import { api, isAbort, type Epic, type Project, type Ticket, type TicketQuery } from '$lib/api'
  import { Toaster } from '$lib/components/ui/sonner/index.js'
  import { hasFiles } from '$lib/images.svelte'
  import { loadFailed, startLiveUpdates } from '$lib/live.svelte'
  import { changes } from '$lib/mutations.svelte'
  import { router, type View } from '$lib/router.svelte'
  import { openNewTicket } from '$lib/ui-state.svelte'
  import { sidebarWidth } from '$lib/sidebar-width.svelte'
  import { theme } from '$lib/theme.svelte'

  let projects = $state<Project[]>([])
  let projectsLoading = $state(true)
  let epics = $state<Epic[]>([])
  let epicsLoading = $state(false)
  let tickets = $state<Ticket[]>([])
  let ticketsLoading = $state(false)
  let error = $state<string | null>(null)
  // What `epics` and `tickets` were loaded for. Reloading the same thing shows no sign of loading.
  let epicsFor = ''
  let ticketsFor = ''

  onMount(startLiveUpdates)

  const projectKey = $derived(router.route.project)
  const project = $derived(projects.find((p) => p.key === projectKey))
  const filters = $derived(router.route.filters)
  const view = $derived(router.route.view)
  const epicSlug = $derived(router.route.epic)
  const epic = $derived(epicSlug ? epics.find((e) => e.slug === epicSlug) : undefined)
  const showEpics = $derived(view === 'epics' && !epicSlug)

  $effect(() => {
    void changes.version
    api
      .projects()
      .then((list) => {
        if (!projects.length) error = null
        // Home loads everything again when it gets a new list, so only give it one that differs.
        if (JSON.stringify(list) !== JSON.stringify(projects)) projects = list
      })
      .catch((e) => (error = loadFailed(e, projects.length > 0) ?? error))
      .finally(() => (projectsLoading = false))
  })

  $effect(() => {
    void projectKey
    epics = []
    epicsFor = ''
  })

  // Reloaded after every write, which is also what keeps each epic's progress current.
  $effect(() => {
    if (!projectKey) return
    void changes.version
    const controller = new AbortController()
    const wanted = projectKey
    if (wanted !== epicsFor) epicsLoading = true
    api
      .epics(projectKey, controller.signal)
      .then((list) => {
        epics = list
        epicsFor = wanted
      })
      .catch((e) => {
        if (!isAbort(e)) loadFailed(e, true)
      })
      .finally(() => {
        if (!controller.signal.aborted) epicsLoading = false
      })
    return () => controller.abort()
  })

  $effect(() => {
    if (!projectKey || showEpics) return
    void changes.version // reload after every write
    const query: TicketQuery = { project: projectKey }
    const { status, epic: epicFilter, type, priority, flagged, search } = filters
    // The board shows every status as its own column, so it ignores the status filter.
    const statusFilter = view === 'board' ? 'all' : status
    if (statusFilter !== 'open' && statusFilter !== 'all') query.status = statusFilter
    // An epic's page lists that epic's tickets; elsewhere the epic filter applies.
    if (epicSlug || epicFilter) query.epic = epicSlug ?? epicFilter
    if (type) query.type = type
    if (priority) query.priority = priority
    if (flagged) query.flagged = flagged === 'true'
    if (search) query.search = search

    const controller = new AbortController()
    const wanted = JSON.stringify([query, statusFilter])
    if (wanted !== ticketsFor) ticketsLoading = true
    api
      .tickets(query, controller.signal)
      .then((list) => {
        // "Open" is a UI-only view: everything not finished. The API filters one status at a time.
        tickets = statusFilter === 'open' ? list.filter((t) => t.status !== 'done' && t.status !== 'cancelled') : list
        ticketsFor = wanted
        error = null
      })
      .catch((e) => {
        if (isAbort(e)) return
        const message = loadFailed(e, wanted === ticketsFor)
        if (message === null) return
        tickets = []
        ticketsFor = ''
        error = message
      })
      .finally(() => {
        if (!controller.signal.aborted) ticketsLoading = false
      })
    return () => controller.abort()
  })

  $effect(() => {
    document.title = project ? `${epic ? `${epic.name} · ` : ''}${project.name} · Karya` : projectKey ? 'Karya' : 'Home · Karya'
  })
</script>

<!-- A file dropped beside its target would otherwise replace the page. -->
<svelte:window ondragover={(e) => hasFiles(e) && e.preventDefault()} ondrop={(e) => hasFiles(e) && e.preventDefault()} />

<!-- Never more than half the window, whatever width was chosen. -->
<Sidebar.Provider style="--sidebar-width: min({sidebarWidth.value}px, 50vw)" data-sidebar-dragging={sidebarWidth.dragging || undefined}>
  <AppSidebar {projects} loading={projectsLoading} {epics} />
  <Sidebar.Inset class="min-w-0">
    <header class="bg-background/95 sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b px-4 backdrop-blur">
      <Sidebar.Trigger class="-ml-1 max-md:size-10" />
      <Separator orientation="vertical" class="mr-1 data-[orientation=vertical]:h-4" />
      {#if projectKey}
        <h1 class="truncate font-semibold">{project?.name ?? projectKey}</h1>
        <span class="text-muted-foreground hidden font-mono text-xs sm:inline">{projectKey}</span>
        <span class="text-muted-foreground ml-auto text-xs whitespace-nowrap tabular-nums max-sm:invisible max-sm:w-0 max-sm:overflow-hidden">
          {#if showEpics}{epics.length} epic{epics.length === 1 ? '' : 's'}{:else}{tickets.length} ticket{tickets.length === 1 ? '' : 's'}{/if}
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
          <ToggleGroup.Item value="epics" aria-label="Epics view"><LayersIcon /></ToggleGroup.Item>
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
        {#if project && !epicSlug}
          {#key project.key}<ProjectStatus {project} {epics} />{/key}
        {/if}
        {#if showEpics}
          <EpicsView project={projectKey} {epics} loading={epicsLoading} />
        {:else}
          {#if epicSlug}
            {#if epic}
              <EpicHeader project={projectKey} {epic} />
            {:else if !epicsLoading}
              <p role="alert" class="text-muted-foreground py-12 text-center text-sm">
                There is no epic “{epicSlug}” in {projectKey}.
                <a class="underline" href={router.href(router.epicRoute(projectKey, null))}>See the epics</a>
              </p>
            {/if}
          {/if}
          {#if !epicSlug || epic}
            <TicketFilters {epics} hideStatus={view === 'board'} hideEpic={!!epicSlug} />
            <!-- On an epic's page the epic is the page, so tickets don't repeat it. -->
            {#if view === 'board'}
              <TicketBoard {tickets} epics={epicSlug ? [] : epics} loading={ticketsLoading} />
            {:else}
              <TicketTable {tickets} epics={epicSlug ? [] : epics} loading={ticketsLoading} />
            {/if}
          {/if}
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
