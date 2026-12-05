<script lang="ts">
  import FlagIcon from '@lucide/svelte/icons/flag'
  import AreaPicker from '$lib/components/area-picker.svelte'
  import OptionSelect from '$lib/components/option-select.svelte'
  import StatusBadge from '$lib/components/status-badge.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import * as Select from '$lib/components/ui/select/index.js'
  import type { Area, Status, Ticket, TicketPatch } from '$lib/api'
  import { priorities, priorityLabel, priorityText, statuses, types } from '$lib/meta'
  import { cn } from '$lib/utils'

  let {
    ticket,
    areas,
    saving,
    save,
    oncancel,
  }: {
    ticket: Ticket
    areas: Area[]
    saving: boolean
    save: (patch: TicketPatch) => Promise<boolean>
    /** Cancelling needs a reason, which the panel asks for. */
    oncancel: () => void
  } = $props()

  const areaSlug = $derived(areas.find((a) => a.id === ticket.area_id)?.slug ?? '')

  function pickStatus(value: string) {
    if (value === ticket.status) return
    if (value === 'cancelled') oncancel()
    else save({ status: value as Status })
  }
</script>

<div class="flex flex-wrap items-center gap-2 pt-1">
  <Select.Root type="single" bind:value={() => ticket.status, pickStatus} disabled={saving}>
    <Select.Trigger size="sm" class="rounded-full text-xs" aria-label="Status">
      <StatusBadge status={ticket.status} class="text-xs" />
    </Select.Trigger>
    <Select.Content>
      {#each statuses as option (option.value)}
        <Select.Item value={option.value} label={option.label}>
          <StatusBadge status={option.value} />
        </Select.Item>
      {/each}
    </Select.Content>
  </Select.Root>
  <OptionSelect
    label="Priority"
    value={ticket.priority}
    options={priorities}
    display="{priorityLabel(ticket.priority)} priority"
    onchange={(priority) => save({ priority })}
    disabled={saving}
    class={cn('text-xs', priorityText[ticket.priority])}
  />
  <OptionSelect label="Type" value={ticket.type} options={types} onchange={(type) => save({ type })} disabled={saving} class="text-xs" />
  <AreaPicker project={ticket.key.slice(0, ticket.key.lastIndexOf('-'))} {areas} value={areaSlug} onchange={(area) => save({ area })} disabled={saving} class="text-xs" />
  <Button
    size="sm"
    variant={ticket.flagged ? 'destructive' : 'outline'}
    class="text-xs"
    aria-pressed={ticket.flagged}
    title={ticket.flagged ? 'Remove the flag' : 'Flag as a blocker or needing attention'}
    onclick={() => save({ flagged: !ticket.flagged })}
    disabled={saving}
  >
    <FlagIcon class={cn(ticket.flagged && 'fill-current')} />
    {ticket.flagged ? 'Flagged' : 'Flag'}
  </Button>
</div>
