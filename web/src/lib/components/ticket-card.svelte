<script lang="ts">
  import FlagIcon from '@lucide/svelte/icons/flag'
  import StatusBadge from '$lib/components/status-badge.svelte'
  import type { Ticket } from '$lib/api'
  import { formatDate, priorityLabel, priorityText, timeAgo, typeLabel } from '$lib/meta'
  import { router } from '$lib/router.svelte'
  import { cn } from '$lib/utils'
  import type { HTMLAnchorAttributes } from 'svelte/elements'

  let {
    ticket,
    areaName,
    projectName,
    showStatus = false,
    dragging = false,
    ...rest
  }: {
    ticket: Ticket
    areaName?: string
    /** Set on cross-project views, where the project isn't obvious from the page. */
    projectName?: string
    showStatus?: boolean
    /** True while this card is being dragged on the board. */
    dragging?: boolean
  } & Omit<HTMLAnchorAttributes, 'href' | 'class'> = $props()

  const finished = $derived(ticket.status === 'done' || ticket.status === 'cancelled')
</script>

<a
  href={router.href({ ticket: ticket.key })}
  data-ticket-key={ticket.key}
  class={cn(
    'bg-card hover:border-foreground/20 focus-visible:ring-ring/50 block rounded-lg border p-3 text-sm shadow-xs transition-colors outline-none focus-visible:ring-3',
    router.route.ticket === ticket.key && 'border-foreground/30 bg-muted/50',
    finished && 'text-muted-foreground',
    rest.draggable && 'cursor-grab active:cursor-grabbing',
    dragging && 'opacity-40',
  )}
  {...rest}
>
  <div class="text-muted-foreground mb-1 flex items-center gap-2 text-xs">
    <span class="font-mono">{ticket.key}</span>
    {#if projectName}<span class="truncate">{projectName}</span>{/if}
    {#if ticket.flagged}
      <FlagIcon class="ml-auto size-3.5 shrink-0 fill-red-500 text-red-500" aria-label="Flagged" />
    {/if}
  </div>
  <p class={cn('leading-snug font-medium break-words', ticket.status === 'cancelled' && 'line-through decoration-1')}>
    {ticket.title}
  </p>
  <div class="text-muted-foreground mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
    {#if showStatus}<StatusBadge status={ticket.status} class="text-xs" />{/if}
    <span class={priorityText[ticket.priority]}>{priorityLabel(ticket.priority)}</span>
    {#if ticket.type !== 'task'}<span>{typeLabel(ticket.type)}</span>{/if}
    {#if areaName}<span class="truncate">{areaName}</span>{/if}
    {#if ticket.parent_key}<span class="font-mono">↳ {ticket.parent_key}</span>{/if}
    <span class="ml-auto" title={formatDate(ticket.updated_at)}>{timeAgo(ticket.updated_at)}</span>
  </div>
</a>
