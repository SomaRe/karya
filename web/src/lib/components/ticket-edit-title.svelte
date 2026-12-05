<script lang="ts">
  import PencilIcon from '@lucide/svelte/icons/pencil'
  import StaleNotice from '$lib/components/stale-notice.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import * as Sheet from '$lib/components/ui/sheet/index.js'
  import { Textarea } from '$lib/components/ui/textarea/index.js'
  import type { Ticket, TicketPatch } from '$lib/api'
  import { drafts } from '$lib/drafts.svelte'

  let {
    ticket,
    saving,
    save,
  }: { ticket: Ticket; saving: boolean; save: (patch: TicketPatch) => Promise<boolean> } = $props()

  const id = $derived(`title:${ticket.key}`)
  const draft = $derived(drafts.get(id))
  const stale = $derived(!!draft && draft.base !== ticket.title)
  // The server collapses whitespace in titles the same way.
  const clean = (text: string) => text.trim().split(/\s+/).join(' ')

  const edit = () => drafts.set(id, { text: ticket.title, base: ticket.title })
  const cancel = () => drafts.delete(id)
  const type = (text: string) => draft && drafts.set(id, { text, base: draft.base })

  async function submit(replace = false) {
    // A stale draft is only saved through the explicit "replace" button.
    if (!draft || saving || (stale && !replace)) return
    const title = clean(draft.text)
    if (!title) return
    if (title === ticket.title) return void cancel()
    const target = id
    if (await save({ title })) drafts.delete(target)
  }

  function keydown(event: KeyboardEvent) {
    if (event.key === 'Enter' && !event.isComposing) {
      event.preventDefault()
      submit()
    } else if (event.key === 'Escape') {
      event.preventDefault()
      cancel()
    }
  }

  function focus(node: HTMLTextAreaElement) {
    node.focus()
    node.setSelectionRange(node.value.length, node.value.length)
  }
</script>

{#if draft}
  <div class="grid gap-2" data-editor>
    <Sheet.Title class="sr-only">{ticket.title}</Sheet.Title>
    <Textarea
      value={draft.text}
      rows={1}
      aria-label="Title"
      class="min-h-0 resize-none text-xl leading-snug font-medium md:text-xl"
      oninput={(e) => type(e.currentTarget.value)}
      onkeydown={keydown}
      {@attach focus}
    />
    {#if stale}
      <StaleNotice what="title" current={ticket.title} ondiscard={cancel} onreplace={() => submit(true)} disabled={saving || !clean(draft.text)} />
    {/if}
    <div class="flex gap-2">
      {#if !stale}
        <Button size="sm" onclick={() => submit()} disabled={saving || !clean(draft.text)}>Save title</Button>
      {/if}
      <Button size="sm" variant="ghost" onclick={cancel}>Cancel</Button>
    </div>
  </div>
{:else}
  <Sheet.Title class="text-xl leading-snug">
    <button
      type="button"
      class="group hover:bg-muted/60 focus-visible:ring-ring/50 -mx-1.5 rounded-md px-1.5 text-left break-words outline-none focus-visible:ring-3"
      title="Edit title"
      onclick={edit}
    >
      {ticket.title}
      <PencilIcon class="text-muted-foreground ml-1 inline size-3.5 align-baseline opacity-60 group-hover:opacity-100" aria-hidden="true" />
    </button>
  </Sheet.Title>
{/if}
