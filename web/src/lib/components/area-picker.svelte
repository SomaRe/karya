<script lang="ts">
  import PlusIcon from '@lucide/svelte/icons/plus'
  import { Button } from '$lib/components/ui/button/index.js'
  import { Input } from '$lib/components/ui/input/index.js'
  import * as Select from '$lib/components/ui/select/index.js'
  import type { Area } from '$lib/api'
  import { createArea } from '$lib/mutations.svelte'
  import { cn } from '$lib/utils'

  // An area select that can also create an area. value is a slug, "" for none.
  let {
    project,
    areas,
    value,
    onchange,
    disabled = false,
    class: className = '',
  }: {
    project: string
    areas: Area[]
    value: string
    onchange: (slug: string, area?: Area) => void
    disabled?: boolean
    class?: string
  } = $props()

  // bits-ui selects cannot hold an empty value; slugs never contain "_".
  const NONE = '_none'
  const NEW = '_new'

  let adding = $state(false)
  let name = $state('')
  let busy = $state(false)
  // A just-created area may not be in the reloaded list yet.
  let created = $state<Area | null>(null)

  const options = $derived(
    created && created.slug === value && !areas.some((a) => a.slug === value) ? [...areas, created] : areas,
  )
  const label = $derived(options.find((a) => a.slug === value)?.name ?? (value || 'No area'))

  function pick(next: string) {
    if (next === NEW) {
      name = ''
      adding = true
      return
    }
    const slug = next === NONE ? '' : next
    if (slug !== value) onchange(slug)
  }

  async function add() {
    if (!name.trim() || busy) return
    busy = true
    try {
      created = await createArea(project, name.trim())
      adding = false
      onchange(created.slug, created)
    } catch {
      // Reported in a toast; the name stays for another try.
    } finally {
      busy = false
    }
  }

  function keydown(event: KeyboardEvent) {
    if (event.key === 'Enter') {
      event.preventDefault() // don't submit a surrounding form
      add()
    } else if (event.key === 'Escape') {
      event.preventDefault()
      adding = false
    }
  }

  const focus = (node: HTMLElement | null) => node?.focus()
</script>

{#if adding}
  <div class="flex w-full items-center gap-1.5" data-editor>
    <Input
      bind:value={name}
      placeholder="New area name"
      aria-label="New area name"
      class="h-8 min-w-0 flex-1"
      onkeydown={keydown}
      {@attach focus}
    />
    <Button size="sm" onclick={add} disabled={busy || !name.trim()}>Add area</Button>
    <Button size="sm" variant="ghost" onclick={() => (adding = false)}>Cancel</Button>
  </div>
{:else}
  <Select.Root type="single" bind:value={() => value || NONE, pick} {disabled}>
    <Select.Trigger size="sm" class={cn('max-w-56', className)} aria-label="Area">
      <span class="truncate">{label}</span>
    </Select.Trigger>
    <Select.Content>
      <Select.Item value={NONE} label="No area" />
      {#each options as area (area.slug)}
        <Select.Item value={area.slug} label={area.name} />
      {/each}
      <Select.Item value={NEW} label="New area…"><PlusIcon />New area…</Select.Item>
    </Select.Content>
  </Select.Root>
{/if}
