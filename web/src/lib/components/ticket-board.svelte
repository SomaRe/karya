<script lang="ts">
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left'
  import ChevronRightIcon from '@lucide/svelte/icons/chevron-right'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import TicketCard from '$lib/components/ticket-card.svelte'
  import type { Area, Status, Ticket } from '$lib/api'
  import { statusDot, statusLabel } from '$lib/meta'
  import { cn } from '$lib/utils'

  let { tickets, areas, loading }: { tickets: Ticket[]; areas: Area[]; loading: boolean } = $props()

  const columns: Status[] = ['backlog', 'in-progress', 'review', 'done']
  // Cancelled work stays out of the way until asked for.
  let showCancelled = $state(false)

  const areaName = $derived(new Map(areas.map((a) => [a.id, a.name])))
  const byStatus = $derived.by(() => {
    const groups = new Map<Status, Ticket[]>()
    for (const ticket of tickets) {
      const list = groups.get(ticket.status) ?? []
      list.push(ticket)
      groups.set(ticket.status, list)
    }
    // Done grows forever; show the most recently finished first. Others keep API order (priority, then number).
    groups.get('done')?.sort((a, b) => b.updated_at.localeCompare(a.updated_at))
    groups.get('cancelled')?.sort((a, b) => b.updated_at.localeCompare(a.updated_at))
    return groups
  })
  const cancelledCount = $derived(byStatus.get('cancelled')?.length ?? 0)
</script>

<div class="-mx-4 overflow-x-auto px-4 pb-2 md:-mx-6 md:px-6">
  <div class="flex items-start gap-3">
    {#each showCancelled ? [...columns, 'cancelled' as Status] : columns as status (status)}
      {@const list = byStatus.get(status) ?? []}
      <section class="bg-muted/40 flex w-72 shrink-0 flex-col rounded-xl border xl:w-auto xl:min-w-60 xl:flex-1" aria-label={statusLabel(status)}>
        <header class="flex items-center gap-2 px-3 py-2.5 text-sm font-medium">
          <span class={cn('size-2 rounded-full', statusDot[status])}></span>
          {statusLabel(status)}
          <span class="text-muted-foreground tabular-nums">{list.length}</span>
          {#if status === 'cancelled'}
            <button
              type="button"
              class="text-muted-foreground hover:text-foreground ml-auto"
              aria-label="Hide cancelled"
              onclick={() => (showCancelled = false)}><ChevronLeftIcon class="size-4" /></button
            >
          {/if}
        </header>
        <div class="flex max-h-[calc(100svh-12rem)] flex-col gap-2 overflow-y-auto px-2 pb-2">
          {#if loading && !tickets.length}
            {#each { length: 3 } as _, i (i)}<Skeleton class="h-20 w-full rounded-lg" />{/each}
          {:else}
            {#each list as ticket (ticket.key)}
              <TicketCard {ticket} areaName={ticket.area_id ? areaName.get(ticket.area_id) : undefined} />
            {:else}
              <p class="text-muted-foreground px-1 py-4 text-center text-xs">Nothing here</p>
            {/each}
          {/if}
        </div>
      </section>
    {/each}
    {#if !showCancelled}
      <button
        type="button"
        class="bg-muted/40 text-muted-foreground hover:text-foreground flex shrink-0 items-center gap-1.5 rounded-xl border px-2 py-2.5 text-sm [writing-mode:vertical-rl]"
        onclick={() => (showCancelled = true)}
      >
        <ChevronRightIcon class="size-4 rotate-90" />
        Cancelled <span class="tabular-nums">{cancelledCount}</span>
      </button>
    {/if}
  </div>
</div>
