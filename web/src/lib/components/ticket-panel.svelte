<script lang="ts">
  import ImageStrip from '$lib/components/image-strip.svelte'
  import ImageViewer from '$lib/components/image-viewer.svelte'
  import Markdown from '$lib/components/markdown.svelte'
  import NoteForm from '$lib/components/note-form.svelte'
  import DescriptionEditor from '$lib/components/description-editor.svelte'
  import TicketEditFields from '$lib/components/ticket-edit-fields.svelte'
  import TicketEditTitle from '$lib/components/ticket-edit-title.svelte'
  import { Separator } from '$lib/components/ui/separator/index.js'
  import * as Sheet from '$lib/components/ui/sheet/index.js'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import StatusBadge from '$lib/components/status-badge.svelte'
  import { api, isAbort, type Epic, type Note, type Ticket, type TicketPatch } from '$lib/api'
  import { keepOpenForEditor } from '$lib/editor-escape'
  import { hasFiles, pastedImages, TicketImages } from '$lib/images.svelte'
  import { formatDate, timeAgo } from '$lib/meta'
  import CancelDialog from '$lib/components/cancel-dialog.svelte'
  import { changes, updateTicket } from '$lib/mutations.svelte'
  import { projectOf, router } from '$lib/router.svelte'
  import { cn } from '$lib/utils'

  const key = $derived(router.route.ticket)
  // Tickets open from Home as well as from their project, so the project comes from the key.
  const project = $derived(key ? projectOf(key) : '')
  let epics = $state<Epic[]>([])

  let ticket = $state<Ticket | null>(null)
  let notes = $state<Note[]>([])
  let children = $state<Ticket[]>([])
  let error = $state<string | null>(null)
  // One per ticket, so an upload still running when another ticket is opened can't land in its list.
  const images = $derived(new TicketImages(project, key ?? ''))
  let viewing = $state<string | null>(null)
  let dropping = $state(false)
  let loading = $state(false)
  let panel = $state<HTMLElement | null>(null)

  $effect(() => {
    if (!key) return
    void changes.version // reload after any write, here or elsewhere in the app
    const controller = new AbortController()
    const current = key
    const own = images
    loading = true
    error = null
    Promise.all([
      api.ticket(project, current, controller.signal),
      api.notes(project, current, controller.signal),
      api.tickets({ project, parent: current }, controller.signal),
      api.epics(project, controller.signal),
      api.attachments(project, current, controller.signal),
    ])
      .then(([t, n, c, e, a]) => {
        own.list = a
        ticket = t
        notes = n
        children = c
        epics = e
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
  const epic = $derived(shown ? epics.find((e) => e.id === shown.epic_id) : undefined)
  let cancelling = $state<Ticket | null>(null)
  let saving = $state(false)

  /** Saves an edit against the revision on screen. Reports whether it was saved. */
  async function save(patch: TicketPatch, target: Ticket | null = shown): Promise<boolean> {
    if (!target) return false
    saving = true
    try {
      const updated = await updateTicket(target, patch)
      // Show the result at once, so the next edit doesn't go out with the old revision.
      if (ticket?.key === updated.key && ticket.revision < updated.revision) ticket = updated
      return true
    } catch {
      return false // reported in a toast; the views reload
    } finally {
      saving = false
    }
  }

  $effect(() => {
    void key
    viewing = null
  })

  // Images pasted or dropped anywhere but in an editor join the ticket's strip.
  function paste(event: ClipboardEvent) {
    const files = shown ? pastedImages(event) : []
    if (!files.length) return
    event.preventDefault()
    images.add(files)
  }

  function dragover(event: DragEvent) {
    if (!hasFiles(event)) return
    event.preventDefault()
    // Over an editor the image would go into its text instead.
    dropping = !!shown && !(event.target as Element).closest('[data-image-drop]')
  }

  function dragleave(event: DragEvent) {
    if (!panel?.contains(event.relatedTarget as Node | null)) dropping = false
  }

  function drop(event: DragEvent) {
    dropping = false
    if (!hasFiles(event)) return
    event.preventDefault()
    if (shown) images.add([...event.dataTransfer!.files])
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
    onpaste={paste}
    ondragover={dragover}
    ondragleave={dragleave}
    ondropcapture={() => (dropping = false)}
    ondrop={drop}
    onEscapeKeydown={keepOpenForEditor}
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
          {#if epic}
            <span>·</span>
            <a class="hover:text-foreground min-w-0 truncate font-sans" href={router.href(router.epicRoute(project, epic.slug))} data-epic-link>{epic.name}</a>
          {/if}
        </div>
        {#key shown.key}
          <TicketEditTitle ticket={shown} {saving} {save} />
          <Sheet.Description class="sr-only">Ticket details for {shown.key}</Sheet.Description>
          <TicketEditFields ticket={shown} {epics} {saving} {save} oncancel={() => (cancelling = shown)} />
        {/key}
      </Sheet.Header>

      <div class={cn('space-y-8 p-6 transition-opacity', loading && 'opacity-60')}>
        {#if shown.status === 'cancelled' && shown.cancellation_reason}
          <section class="border-destructive/30 bg-destructive/5 rounded-md border p-3 text-sm">
            <span class="font-medium">Cancelled:</span>
            {shown.cancellation_reason}
          </section>
        {/if}

        {#key shown.key}
          <DescriptionEditor id="description:{shown.key}" value={shown.description} {saving} {images} onimage={(name) => (viewing = name)} save={(description) => save({ description })} />
        {/key}

        <ImageStrip {images} {dropping} onimage={(name) => (viewing = name)} />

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
                  <Markdown source={note.body} {images} onimage={(name) => (viewing = name)} />
                </li>
              {/each}
            </ol>
          {:else}
            <p class="text-muted-foreground text-sm">No notes yet.</p>
          {/if}
          <div class="mt-5">
            <NoteForm ticket={shown} {images} />
          </div>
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

<ImageViewer {images} bind:name={viewing} />
<CancelDialog bind:ticket={cancelling} onconfirm={(t, reason) => save({ status: 'cancelled', reason }, t)} />
