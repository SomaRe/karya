<script lang="ts">
  import FlagIcon from '@lucide/svelte/icons/flag'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import * as Table from '$lib/components/ui/table/index.js'
  import StatusBadge from '$lib/components/status-badge.svelte'
  import type { Area, Ticket } from '$lib/api'
  import { formatDate, priorityLabel, priorityText, timeAgo, typeLabel } from '$lib/meta'
  import { router } from '$lib/router.svelte'
  import { cn } from '$lib/utils'

  let { tickets, areas, loading }: { tickets: Ticket[]; areas: Area[]; loading: boolean } = $props()

  const areaName = $derived(new Map(areas.map((a) => [a.id, a.name])))
  const open = (key: string) => router.go({ ticket: key })
</script>

<div class="overflow-hidden rounded-lg border">
  <Table.Root class="table-fixed">
    <Table.Header>
      <Table.Row class="bg-muted/40 hover:bg-muted/40">
        <Table.Head class="w-28">Key</Table.Head>
        <Table.Head>Title</Table.Head>
        <Table.Head class="hidden w-32 sm:table-cell">Status</Table.Head>
        <Table.Head class="hidden w-24 md:table-cell">Priority</Table.Head>
        <Table.Head class="hidden w-20 lg:table-cell">Type</Table.Head>
        {#if areas.length}
          <Table.Head class="hidden w-36 xl:table-cell">Area</Table.Head>
        {/if}
        <Table.Head class="hidden w-32 text-right md:table-cell">Updated</Table.Head>
      </Table.Row>
    </Table.Header>
    <Table.Body>
      {#if loading && !tickets.length}
        {#each { length: 8 } as _, i (i)}
          <Table.Row>
            <Table.Cell colspan={7}><Skeleton class="h-5 w-full" /></Table.Cell>
          </Table.Row>
        {/each}
      {:else}
        {#each tickets as ticket (ticket.key)}
          <Table.Row
            data-ticket-key={ticket.key}
            class={cn(
              'cursor-pointer',
              router.route.ticket === ticket.key && 'bg-muted',
              (ticket.status === 'done' || ticket.status === 'cancelled') && 'text-muted-foreground',
            )}
            onclick={() => open(ticket.key)}
          >
            <Table.Cell class="font-mono text-xs">
              <a
                href={router.href({ ticket: ticket.key })}
                class="text-muted-foreground hover:text-foreground"
                onclick={(e) => e.stopPropagation()}>{ticket.key}</a
              >
            </Table.Cell>
            <Table.Cell class="whitespace-normal">
              <div class="flex items-start gap-2">
                <span
                  class={cn('min-w-0 font-medium break-words', ticket.status === 'cancelled' && 'line-through decoration-1')}
                  >{ticket.title}</span
                >
                {#if ticket.flagged}
                  <FlagIcon class="mt-0.5 size-3.5 shrink-0 fill-red-500 text-red-500" aria-label="Flagged" />
                {/if}
              </div>
              <div class="text-muted-foreground mt-0.5 flex flex-wrap gap-x-3 text-xs sm:hidden">
                <StatusBadge status={ticket.status} class="text-xs" />
                <span class={priorityText[ticket.priority]}>{priorityLabel(ticket.priority)}</span>
              </div>
              {#if ticket.parent_key}
                <div class="text-muted-foreground mt-0.5 hidden font-mono text-[0.6875rem] sm:block">
                  ↳ {ticket.parent_key}
                </div>
              {/if}
            </Table.Cell>
            <Table.Cell class="hidden sm:table-cell"><StatusBadge status={ticket.status} /></Table.Cell>
            <Table.Cell class={cn('hidden md:table-cell', priorityText[ticket.priority])}>
              {priorityLabel(ticket.priority)}
            </Table.Cell>
            <Table.Cell class="hidden lg:table-cell">{typeLabel(ticket.type)}</Table.Cell>
            {#if areas.length}
              <Table.Cell class="hidden truncate xl:table-cell">
                {ticket.area_id ? (areaName.get(ticket.area_id) ?? '') : ''}
              </Table.Cell>
            {/if}
            <Table.Cell class="text-muted-foreground hidden text-right text-xs md:table-cell" title={formatDate(ticket.updated_at)}>
              {timeAgo(ticket.updated_at)}
            </Table.Cell>
          </Table.Row>
        {/each}
      {/if}
    </Table.Body>
  </Table.Root>
  <!-- Outside the table: a spanning cell would add empty columns where some are hidden (phones). -->
  {#if !loading && !tickets.length}
    <p class="text-muted-foreground px-2 py-12 text-center text-sm">No tickets match these filters.</p>
  {/if}
</div>
