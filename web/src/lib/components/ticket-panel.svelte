<script lang="ts">
  import FlagIcon from '@lucide/svelte/icons/flag'
  import { Badge } from '$lib/components/ui/badge/index.js'
  import { Separator } from '$lib/components/ui/separator/index.js'
  import * as Sheet from '$lib/components/ui/sheet/index.js'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import StatusBadge from '$lib/components/status-badge.svelte'
  import { api, isAbort, type Area, type Note, type Ticket } from '$lib/api'
  import { renderMarkdown } from '$lib/markdown'
  import { formatDate, priorityLabel, priorityText, timeAgo, typeLabel } from '$lib/meta'
  import CancelDialog from '$lib/components/cancel-dialog.svelte'
  import * as Select from '$lib/components/ui/select/index.js'
  import { changeStatus, changes } from '$lib/mutations.svelte'
  import { statuses } from '$lib/meta'
  import type { Status } from '$lib/api'
  import { projectOf, router } from '$lib/router.svelte'
  import { cn } from '$lib/utils'

  const key = $derived(router.route.ticket)
  // Tickets open from Home as well as from their project, so the project comes from the key.
  const project = $derived(key ? projectOf(key) : '')
  let areas = $state<Area[]>([])

  let ticket = $state<Ticket | null>(null)
  let notes = $state<Note[]>([])
  let children = $state<Ticket[]>([])
  let error = $state<string | null>(null)
  let loading = $state(false)
  let panel = $state<HTMLElement | null>(null)

  $effect(() => {
    if (!key) return
    void changes.version // reload after a status change, here or on the board
    const controller = new AbortController()
    const current = key
    loading = true
    error = null
    Promise.all([
      api.ticket(project, current, controller.signal),
      api.notes(project, current, controller.signal),
      api.tickets({ project, parent: current }, controller.signal),
      api.areas(project, controller.signal),
    ])
      .then(([t, n, c, a]) => {
        ticket = t
        notes = n
        children = c
        areas = a
      })
      .catch((e) => {
        if (isAbort(e)) return
        ticket = null
        error = e instanceof Error ? e.message : String(e)
      })
      .finally(() => {
        if (!controller.signal.aborted) loading = false
      })
    return () => controller.abort()
  })

  // Keep showing the previous ticket while the next one loads, but never a different ticket's data as final.
  const shown = $derived(ticket && ticket.key === key ? ticket : null)
  const areaName = $derived(shown?.area_id ? areas.find((a) => a.id === shown.area_id)?.name : undefined)
  const description = $derived(shown?.description ? renderMarkdown(shown.description) : '')

  let cancelling = $state<Ticket | null>(null)
  let saving = $state(false)

  function pickStatus(value: string) {
    if (!shown || value === shown.status) return
    if (value === 'cancelled') {
      cancelling = shown
      return
    }
    save(shown, value as Status)
  }

  function save(target: Ticket, status: Status, reason?: string) {
    saving = true
    changeStatus(target, status, reason)
      .catch(() => {})
      .finally(() => (saving = false))
  }

  function close(open: boolean) {
    if (!open) router.go({ ticket: null })
  }
</script>

<Sheet.Root open={!!key} onOpenChange={close}>
  <Sheet.Content
    side="right"
    class="gap-0 overflow-y-auto p-0 outline-none data-[side=right]:w-full data-[side=right]:sm:max-w-2xl"
    tabindex={-1}
    bind:ref={panel}
    onOpenAutoFocus={(e) => {
      // Focus the panel itself rather than the close button, so no focus ring flashes on open.
      e.preventDefault()
      panel?.focus()
    }}
  >
    {#if error}
      <Sheet.Header class="p-6">
        <Sheet.Title>{key}</Sheet.Title>
        <Sheet.Description class="text-destructive">{error}</Sheet.Description>
      </Sheet.Header>
    {:else if !shown}
      <div class="space-y-4 p-6">
        <Sheet.Title class="sr-only">Loading {key}</Sheet.Title>
        <Skeleton class="h-4 w-24" />
        <Skeleton class="h-7 w-3/4" />
        <Skeleton class="h-24 w-full" />
        <Skeleton class="h-40 w-full" />
      </div>
    {:else}
      <Sheet.Header class="gap-2 border-b p-6 pr-12">
        <div class="text-muted-foreground flex items-center gap-2 font-mono text-xs">
          {#if shown.parent_key}
            <a class="hover:text-foreground" href={router.href({ ticket: shown.parent_key })}>{shown.parent_key}</a>
            <span>/</span>
          {/if}
          <span>{shown.key}</span>
        </div>
        <Sheet.Title class="text-xl leading-snug">{shown.title}</Sheet.Title>
        <Sheet.Description class="sr-only">Ticket details for {shown.key}</Sheet.Description>
        <div class="flex flex-wrap items-center gap-2 pt-1">
          <Select.Root type="single" value={shown.status} onValueChange={pickStatus} disabled={saving}>
            <Select.Trigger size="sm" class="h-7 rounded-full px-2.5 text-xs" aria-label="Status">
              <StatusBadge status={shown.status} class="text-xs" />
            </Select.Trigger>
            <Select.Content>
              {#each statuses as option (option.value)}
                <Select.Item value={option.value} label={option.label}>
                  <StatusBadge status={option.value} />
                </Select.Item>
              {/each}
            </Select.Content>
          </Select.Root>
          <Badge variant="outline" class={priorityText[shown.priority]}>{priorityLabel(shown.priority)} priority</Badge>
          <Badge variant="outline">{typeLabel(shown.type)}</Badge>
          {#if areaName}<Badge variant="secondary">{areaName}</Badge>{/if}
          {#if shown.flagged}
            <Badge variant="destructive"><FlagIcon class="fill-current" />Flagged</Badge>
          {/if}
        </div>
      </Sheet.Header>

      <div class={cn('space-y-8 p-6 transition-opacity', loading && 'opacity-60')}>
        {#if shown.status === 'cancelled' && shown.cancellation_reason}
          <section class="border-destructive/30 bg-destructive/5 rounded-md border p-3 text-sm">
            <span class="font-medium">Cancelled:</span>
            {shown.cancellation_reason}
          </section>
        {/if}

        <section>
          <h3 class="text-muted-foreground mb-2 text-xs font-medium tracking-wide uppercase">Description</h3>
          {#if description}
            <div class="markdown">{@html description}</div>
          {:else}
            <p class="text-muted-foreground text-sm">No description.</p>
          {/if}
        </section>

        {#if children.length}
          <section>
            <h3 class="text-muted-foreground mb-2 text-xs font-medium tracking-wide uppercase">
              Sub-tickets <span class="tabular-nums">({children.filter((c) => c.status === 'done').length}/{children.length} done)</span>
            </h3>
            <ul class="divide-y rounded-md border">
              {#each children as child (child.key)}
                <li>
                  <a href={router.href({ ticket: child.key })} class="hover:bg-muted/50 flex items-center gap-3 px-3 py-2 text-sm">
                    <span class="text-muted-foreground w-20 shrink-0 font-mono text-xs">{child.key}</span>
                    <span class={cn('min-w-0 flex-1 truncate', child.status === 'cancelled' && 'line-through')}>{child.title}</span>
                    <StatusBadge status={child.status} class="text-xs" />
                  </a>
                </li>
              {/each}
            </ul>
          </section>
        {/if}

        <section>
          <h3 class="text-muted-foreground mb-3 text-xs font-medium tracking-wide uppercase">
            Notes <span class="tabular-nums">({notes.length})</span>
          </h3>
          {#if notes.length}
            <ol class="relative space-y-5 border-l pl-5">
              {#each notes as note (note.id)}
                <li class="relative">
                  <span
                    class={cn(
                      'ring-background absolute top-1.5 -left-[1.5625rem] size-2 rounded-full ring-4',
                      note.kind === 'cancellation' ? 'bg-destructive' : 'bg-muted-foreground/60',
                    )}
                  ></span>
                  <div class="mb-1 flex flex-wrap items-baseline gap-x-2 text-xs">
                    <span class="font-medium">{note.actor ?? (note.kind === 'cancellation' ? 'Karya' : 'Unattributed')}</span>
                    {#if note.kind === 'cancellation'}<span class="text-destructive">cancelled</span>{/if}
                    <span class="text-muted-foreground" title={formatDate(note.created_at)}>{timeAgo(note.created_at)}</span>
                  </div>
                  <div class="markdown">{@html renderMarkdown(note.body)}</div>
                </li>
              {/each}
            </ol>
          {:else}
            <p class="text-muted-foreground text-sm">No notes yet.</p>
          {/if}
        </section>

        <Separator />

        <dl class="text-muted-foreground grid grid-cols-[auto_1fr] gap-x-6 gap-y-1.5 text-xs">
          <dt>Created</dt>
          <dd>{formatDate(shown.created_at)}</dd>
          <dt>Updated</dt>
          <dd>{formatDate(shown.updated_at)}</dd>
          <dt>Revision</dt>
          <dd class="tabular-nums">{shown.revision}</dd>
        </dl>
      </div>
    {/if}
  </Sheet.Content>
</Sheet.Root>

<CancelDialog bind:ticket={cancelling} onconfirm={(t, reason) => save(t, 'cancelled', reason)} />
