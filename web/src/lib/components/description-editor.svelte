<script lang="ts">
  import PencilIcon from '@lucide/svelte/icons/pencil'
  import Markdown from '$lib/components/markdown.svelte'
  import MarkdownEditor from '$lib/components/markdown-editor.svelte'
  import StaleNotice from '$lib/components/stale-notice.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import { drafts } from '$lib/drafts.svelte'
  import type { ImageTarget } from '$lib/images.svelte'

  // The write/preview editor for a ticket's or an epic's description. `id` keys the
  // unsaved draft; a draft whose saved value has since changed is flagged as stale.
  let {
    id,
    value,
    saving,
    save,
    empty = 'No description.',
    images,
    onimage,
  }: {
    id: string
    value: string
    saving: boolean
    save: (description: string) => Promise<boolean>
    empty?: string
    images?: ImageTarget
    onimage?: (name: string) => void
  } = $props()

  const draft = $derived(drafts.get(id))
  const stale = $derived(!!draft && draft.base !== value)

  const edit = () => drafts.set(id, { text: value, base: value })
  const cancel = () => drafts.delete(id)
  const type = (text: string) => draft && drafts.set(id, { text, base: draft.base })

  async function submit(replace = false) {
    // A stale draft is only saved through the explicit "replace" button.
    if (!draft || saving || (stale && !replace)) return
    if (draft.text === value) return void cancel()
    const target = id
    if (await save(draft.text)) drafts.delete(target)
  }

  function keydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      // Escape leaves the editor open if that would throw away typing.
      event.preventDefault()
      if (draft?.text === draft?.base) cancel()
    }
  }
</script>

<section>
  <div class="mb-2 flex min-h-7 items-center justify-between">
    <h3 class="text-muted-foreground text-xs font-medium tracking-wide uppercase">Description</h3>
    {#if !draft}
      <Button size="xs" variant="ghost" onclick={edit} aria-label="Edit description"><PencilIcon />Edit</Button>
    {/if}
  </div>
  {#if draft}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="grid gap-2" data-editor onkeydown={keydown}>
      <MarkdownEditor value={draft.text} oninput={type} onsubmit={() => submit()} label="Description" rows={10} autofocus {images} class="min-h-48" />
      {#if stale}
        <StaleNotice what="description" current={value} ondiscard={cancel} onreplace={() => submit(true)} disabled={saving} />
      {/if}
      <div class="flex items-center gap-2">
        {#if !stale}
          <Button size="sm" onclick={() => submit()} disabled={saving}>Save description</Button>
        {/if}
        <Button size="sm" variant="ghost" onclick={cancel}>Cancel</Button>
        <span class="text-muted-foreground ml-auto hidden text-xs sm:inline">Ctrl/⌘ + Enter saves</span>
      </div>
    </div>
  {:else if value.trim()}
    <Markdown source={value} {images} {onimage} />
  {:else}
    <p class="text-muted-foreground text-sm">{empty}</p>
  {/if}
</section>
