<script lang="ts">
  import MarkdownEditor from '$lib/components/markdown-editor.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import type { Ticket } from '$lib/api'
  import type { ImageTarget } from '$lib/images.svelte'
  import { drafts } from '$lib/drafts.svelte'
  import { addNote } from '$lib/mutations.svelte'

  let { ticket, images }: { ticket: Ticket; images?: ImageTarget } = $props()

  const id = $derived(`note:${ticket.key}`)
  const text = $derived(drafts.get(id)?.text ?? '')
  let saving = $state<string | null>(null)

  const type = (value: string) => (value ? drafts.set(id, { text: value, base: '' }) : drafts.delete(id))

  async function submit() {
    if (!text.trim() || saving === id) return
    const target = id
    const sent = text
    saving = target
    try {
      await addNote(ticket, sent)
      // Keep anything typed while the note was being saved.
      if (drafts.get(target)?.text === sent) drafts.delete(target)
    } catch {
      // Reported in a toast; the draft stays.
    } finally {
      if (saving === target) saving = null
    }
  }
</script>

<form
  class="grid gap-2"
  onsubmit={(e) => {
    e.preventDefault()
    submit()
  }}
>
  {#key ticket.key}
    <MarkdownEditor value={text} oninput={type} onsubmit={submit} {images} label="New note" placeholder="Add a note (markdown)" />
  {/key}
  <div class="flex items-center gap-3">
    <Button type="submit" size="sm" disabled={!text.trim() || saving === id}>Add note</Button>
    <span class="text-muted-foreground text-xs">Notes are permanent.</span>
    <span class="text-muted-foreground ml-auto hidden text-xs sm:inline">Ctrl/⌘ + Enter adds</span>
  </div>
</form>
