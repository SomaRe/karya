<script lang="ts">
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left'
  import ChevronRightIcon from '@lucide/svelte/icons/chevron-right'
  import CancelDialog from '$lib/components/cancel-dialog.svelte'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import TicketCard from '$lib/components/ticket-card.svelte'
  import type { Epic, Status, Ticket } from '$lib/api'
  import { statusDot, statusLabel } from '$lib/meta'
  import { busy, changeStatus } from '$lib/mutations.svelte'
  import { cn } from '$lib/utils'

  let { tickets, epics, loading }: { tickets: Ticket[]; epics: Epic[]; loading: boolean } = $props()

  const columns: Status[] = ['backlog', 'in-progress', 'review', 'done']
  // Cancelled work stays out of the way until asked for.
  let showCancelled = $state(false)

  // Drag state. `moved` holds optimistic statuses until the reloaded list arrives.
  let dragged = $state<Ticket | null>(null)
  let over = $state<Status | null>(null)
  let moved = $state<Record<string, Status>>({})
  let cancelling = $state<Ticket | null>(null)

  $effect(() => {
    // A new list from the server (after a move, or a filter change) supersedes local guesses.
    void tickets
    moved = {}
  })

  // The card being dragged must stay where it is until it is dropped.
  $effect(() => {
    if (!dragged) return
    busy.count++
    return () => void busy.count--
  })

  const epicName = $derived(new Map(epics.map((e) => [e.id, e.name])))
  const byStatus = $derived.by(() => {
    const groups = new Map<Status, Ticket[]>()
    for (const ticket of tickets) {
      const status = moved[ticket.key] ?? ticket.status
      const list = groups.get(status) ?? []
      list.push(ticket)
      groups.set(status, list)
    }
    // Done grows forever; show the most recently finished first. Others keep API order (priority, then number).
    groups.get('done')?.sort((a, b) => b.updated_at.localeCompare(a.updated_at))
    groups.get('cancelled')?.sort((a, b) => b.updated_at.localeCompare(a.updated_at))
    return groups
  })
  const cancelledCount = $derived(byStatus.get('cancelled')?.length ?? 0)

  const currentStatus = (t: Ticket) => moved[t.key] ?? t.status

  function dragStart(event: DragEvent, ticket: Ticket) {
    dragged = ticket
    event.dataTransfer?.setData('text/plain', ticket.key)
    if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
  }

  function dragEnd() {
    dragged = null
    over = null
  }

  function dragOver(event: DragEvent, status: Status) {
    if (!dragged || currentStatus(dragged) === status) return
    event.preventDefault()
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
    over = status
  }

  function dragLeave(event: DragEvent, status: Status) {
    const target = event.currentTarget as HTMLElement
    if (over === status && !target.contains(event.relatedTarget as Node | null)) over = null
  }

  function drop(event: DragEvent, status: Status) {
    event.preventDefault()
    const ticket = dragged
    dragEnd()
    if (!ticket || currentStatus(ticket) === status) return
    if (status === 'cancelled') {
      cancelling = ticket
      return
    }
    move(ticket, status)
  }

  function move(ticket: Ticket, status: Status, reason?: string) {
    moved = { ...moved, [ticket.key]: status }
    changeStatus(ticket, status, reason).catch(() => {
      const { [ticket.key]: _, ...rest } = moved
      moved = rest
    })
  }
</script>

<!-- A press means no drag is under way, even if its end went unreported because the card went away. -->
<svelte:window onpointerdown={dragEnd} />

<!-- Phones scroll one column at a time; the next column peeks in from the right. -->
<div class="-mx-4 overflow-x-auto px-4 pb-2 max-md:snap-x max-md:snap-mandatory max-md:scroll-px-4 md:-mx-6 md:px-6">
  <div class="flex items-start gap-3">
    {#each showCancelled ? [...columns, 'cancelled' as Status] : columns as status (status)}
      {@const list = byStatus.get(status) ?? []}
      <section
        class={cn(
          'bg-muted/40 flex w-72 shrink-0 flex-col rounded-xl border transition-colors max-md:w-[calc(100vw-4rem)] max-md:snap-start xl:w-auto xl:min-w-60 xl:flex-1',
          over === status && 'border-primary/50 bg-primary/5 ring-primary/20 ring-2',
        )}
        aria-label={statusLabel(status)}
        ondragover={(e) => dragOver(e, status)}
        ondragleave={(e) => dragLeave(e, status)}
        ondrop={(e) => drop(e, status)}
      >
        <header class="flex items-center gap-2 px-3 py-2.5 text-sm font-medium">
          <span class={cn('size-2 rounded-full', statusDot[status])}></span>
          {statusLabel(status)}
          <span class="text-muted-foreground tabular-nums">{list.length}</span>
          {#if status === 'cancelled'}
            <button
              type="button"
              class="text-muted-foreground hover:text-foreground ml-auto max-md:-my-2.5 max-md:-mr-2 max-md:flex max-md:size-10 max-md:items-center max-md:justify-center"
              aria-label="Hide cancelled"
              onclick={() => (showCancelled = false)}><ChevronLeftIcon class="size-4" /></button
            >
          {/if}
        </header>
        <div class="flex max-h-[calc(100svh-12rem)] min-h-16 flex-col gap-2 overflow-y-auto px-2 pb-2">
          {#if loading && !tickets.length}
            {#each { length: 3 } as _, i (i)}<Skeleton class="h-20 w-full rounded-lg" />{/each}
          {:else}
            {#each list as ticket (ticket.key)}
              <TicketCard
                {ticket}
                epicName={epicName.get(ticket.epic_id)}
                draggable="true"
                dragging={dragged?.key === ticket.key}
                ondragstart={(e) => dragStart(e, ticket)}
                ondragend={dragEnd}
              />
            {:else}
              <p class="text-muted-foreground px-1 py-4 text-center text-xs">
                {dragged ? 'Drop here' : 'Nothing here'}
              </p>
            {/each}
          {/if}
        </div>
      </section>
    {/each}
    {#if !showCancelled}
      <button
        type="button"
        class={cn(
          'bg-muted/40 text-muted-foreground hover:text-foreground flex shrink-0 items-center gap-1.5 rounded-xl border px-2 py-2.5 text-sm transition-colors [writing-mode:vertical-rl] max-md:min-w-10 max-md:snap-start max-md:justify-center',
          dragged && 'min-h-40',
          over === 'cancelled' && 'border-destructive/50 bg-destructive/5 text-destructive',
        )}
        aria-label="Show cancelled"
        onclick={() => (showCancelled = true)}
        ondragover={(e) => dragOver(e, 'cancelled')}
        ondragleave={(e) => dragLeave(e, 'cancelled')}
        ondrop={(e) => drop(e, 'cancelled')}
      >
        <ChevronRightIcon class="size-4 rotate-90" />
        Cancelled <span class="tabular-nums">{cancelledCount}</span>
      </button>
    {/if}
  </div>
</div>

<CancelDialog bind:ticket={cancelling} onconfirm={(ticket, reason) => move(ticket, 'cancelled', reason)} />
