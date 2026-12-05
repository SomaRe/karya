<script lang="ts">
  import { untrack } from 'svelte'
  import SearchIcon from '@lucide/svelte/icons/search'
  import XIcon from '@lucide/svelte/icons/x'
  import { Button } from '$lib/components/ui/button/index.js'
  import { Input } from '$lib/components/ui/input/index.js'
  import * as Select from '$lib/components/ui/select/index.js'
  import type { Area } from '$lib/api'
  import { priorities, statuses, types } from '$lib/meta'
  import { defaultFilters, router, type Filters } from '$lib/router.svelte'

  // The board shows every status as a column, so it hides the status filter.
  let { areas, hideStatus = false }: { areas: Area[]; hideStatus?: boolean } = $props()

  // bits-ui selects cannot hold an empty value, so "any" stands for an unset filter.
  const ANY = 'any'
  const filters = $derived(router.route.filters)

  const statusOptions = [
    { value: 'open', label: 'Open' },
    { value: 'all', label: 'All statuses' },
    ...statuses,
  ]
  const areaOptions = $derived([{ value: ANY, label: 'All areas' }, ...areas.map((a) => ({ value: a.slug, label: a.name }))])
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
    { key: 'area', options: () => areaOptions, label: 'Area' },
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

  const isDefault = $derived(
    (Object.keys(defaultFilters) as (keyof Filters)[]).every(
      (k) => filters[k] === defaultFilters[k] || (k === 'status' && hideStatus),
    ),
  )
</script>

<div class="flex flex-wrap items-center gap-2">
  <div class="relative w-full sm:w-64">
    <SearchIcon class="text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2" />
    <Input
      type="search"
      placeholder="Search titles"
      aria-label="Search titles"
      class="pl-8"
      value={search}
      oninput={(e) => onSearch(e.currentTarget.value)}
    />
  </div>
  {#each selects as select (select.key)}
    {@const options = select.options()}
    {#if (select.key !== 'area' || areas.length) && (select.key !== 'status' || !hideStatus)}
      <Select.Root type="single" value={valueOf(select.key)} onValueChange={(v) => set(select.key, v)}>
        <Select.Trigger size="sm" aria-label={select.label} class={valueOf(select.key) !== ANY && select.key !== 'status' ? 'border-primary/40' : ''}>
          {options.find((o) => o.value === valueOf(select.key))?.label ?? select.label}
        </Select.Trigger>
        <Select.Content>
          {#each options as option (option.value)}
            <Select.Item value={option.value} label={option.label} />
          {/each}
        </Select.Content>
      </Select.Root>
    {/if}
  {/each}
  {#if !isDefault}
    <Button variant="ghost" size="sm" onclick={() => router.setFilters({ ...defaultFilters })}>
      <XIcon />
      Reset
    </Button>
  {/if}
</div>
