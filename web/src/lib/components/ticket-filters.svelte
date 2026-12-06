<script lang="ts">
  import { untrack } from 'svelte'
  import SearchIcon from '@lucide/svelte/icons/search'
  import FilterIcon from '@lucide/svelte/icons/list-filter'
  import XIcon from '@lucide/svelte/icons/x'
  import { Badge } from '$lib/components/ui/badge/index.js'
  import { Button, buttonVariants } from '$lib/components/ui/button/index.js'
  import { Input } from '$lib/components/ui/input/index.js'
  import * as Popover from '$lib/components/ui/popover/index.js'
  import * as Select from '$lib/components/ui/select/index.js'
  import type { Epic } from '$lib/api'
  import { IsMobile } from '$lib/hooks/is-mobile.svelte'
  import { priorities, sortEpics, statuses, types } from '$lib/meta'
  import { defaultsFor, router, type Filters } from '$lib/router.svelte'
  import { cn } from '$lib/utils'

  // The board shows every status as a column, so it hides the status filter; an epic's page hides the epic filter.
  let { epics, hideStatus = false, hideEpic = false }: { epics: Epic[]; hideStatus?: boolean; hideEpic?: boolean } = $props()

  // bits-ui selects cannot hold an empty value, so "any" stands for an unset filter.
  const ANY = 'any'
  const filters = $derived(router.route.filters)
  const defaultFilters = $derived(defaultsFor(router.route.epic))

  const statusOptions = [
    { value: 'open', label: 'Open' },
    { value: 'all', label: 'All statuses' },
    ...statuses,
  ]
  const epicOptions = $derived([{ value: ANY, label: 'All epics' }, ...sortEpics(epics).map((e) => ({ value: e.slug, label: e.name }))])
  const typeOptions = [{ value: ANY, label: 'All types' }, ...types]
  const priorityOptions = [{ value: ANY, label: 'All priorities' }, ...priorities]
  const flaggedOptions = [
    { value: ANY, label: 'Flagged or not' },
    { value: 'true', label: 'Flagged' },
    { value: 'false', label: 'Not flagged' },
  ]

  type SelectKey = Exclude<keyof Filters, 'search'>
  const selects: { key: SelectKey; options: () => { value: string; label: string }[]; label: string }[] = [
    { key: 'status', options: () => statusOptions, label: 'Status' },
    { key: 'epic', options: () => epicOptions, label: 'Epic' },
    { key: 'type', options: () => typeOptions, label: 'Type' },
    { key: 'priority', options: () => priorityOptions, label: 'Priority' },
    { key: 'flagged', options: () => flaggedOptions, label: 'Flagged' },
  ]

  const valueOf = (key: SelectKey) => filters[key] || ANY
  const set = (key: SelectKey, value: string) =>
    router.setFilters({ [key]: value === ANY ? '' : value } as Partial<Filters>)

  // The search box keeps its own text and updates the route after a short pause.
  let search = $state(router.route.filters.search)
  let timer: ReturnType<typeof setTimeout> | undefined
  $effect(() => {
    // Follow external route changes (back/forward, reset) without fighting the user's typing.
    const routed = filters.search
    untrack(() => {
      if (routed !== search.trim()) {
        clearTimeout(timer)
        search = routed
      }
    })
  })
  function onSearch(value: string) {
    search = value
    clearTimeout(timer)
    timer = setTimeout(() => router.setFilters({ search: value.trim() }), 200)
  }

  // Phones keep the selects behind a button that counts the filters in use.
  const mobile = new IsMobile()
  const shownSelects = $derived(
    selects.filter((s) => (s.key !== 'epic' || (epics.length && !hideEpic)) && (s.key !== 'status' || !hideStatus)),
  )
  const activeCount = $derived(shownSelects.filter((s) => filters[s.key] !== defaultFilters[s.key]).length)

  const isDefault = $derived(
    (Object.keys(defaultFilters) as (keyof Filters)[]).every(
      (k) => filters[k] === defaultFilters[k] || (k === 'status' && hideStatus) || (k === 'epic' && hideEpic),
    ),
  )
</script>

{#snippet controls(triggerClass: string)}
  {#each shownSelects as select (select.key)}
    {@const options = select.options()}
    <Select.Root type="single" value={valueOf(select.key)} onValueChange={(v) => set(select.key, v)}>
      <Select.Trigger
        size="sm"
        aria-label={select.label}
        class={cn(triggerClass, valueOf(select.key) !== ANY && select.key !== 'status' && 'border-primary/40')}
      >
        {options.find((o) => o.value === valueOf(select.key))?.label ?? select.label}
      </Select.Trigger>
      <Select.Content>
        {#each options as option (option.value)}
          <Select.Item value={option.value} label={option.label} />
        {/each}
      </Select.Content>
    </Select.Root>
  {/each}
  {#if !isDefault}
    <Button variant="ghost" size="sm" onclick={() => router.setFilters({ ...defaultFilters })}>
      <XIcon />
      Reset
    </Button>
  {/if}
{/snippet}

<div class="flex flex-wrap items-center gap-2">
  <div class="relative min-w-0 flex-1 md:w-64 md:flex-none">
    <SearchIcon class="text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2" />
    <Input
      type="search"
      placeholder="Search titles"
      aria-label="Search titles"
      data-shortcut-search
      class="pl-8"
      value={search}
      oninput={(e) => onSearch(e.currentTarget.value)}
    />
  </div>
  {#if mobile.current}
    <Popover.Root>
      <Popover.Trigger class={buttonVariants({ variant: 'outline' })} aria-label="Filters, {activeCount} active">
        <FilterIcon />
        Filters
        {#if activeCount}<Badge class="px-1.5 tabular-nums">{activeCount}</Badge>{/if}
      </Popover.Trigger>
      <Popover.Content align="end" class="w-[min(18rem,calc(100vw-2rem))] gap-2" aria-label="Filters">
        {@render controls('w-full')}
      </Popover.Content>
    </Popover.Root>
  {:else}
    {@render controls('')}
  {/if}
</div>
