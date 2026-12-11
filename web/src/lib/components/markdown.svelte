<script lang="ts">
  import type { ImageTarget } from '$lib/images.svelte'
  import { renderMarkdown } from '$lib/markdown'

  // Rendered markdown. Its images are the ticket's own; clicking one calls `onimage` with its name.
  let { source, images, onimage }: { source: string; images?: ImageTarget; onimage?: (name: string) => void } = $props()

  function click(event: MouseEvent) {
    const name = (event.target as Element).closest<HTMLElement>('[data-image]')?.dataset.image
    if (name) onimage?.(name)
  }
</script>

<!-- The images are real buttons, so the keyboard reaches them too. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="markdown" onclick={click}>{@html renderMarkdown(source, (name) => images?.src(name) ?? null)}</div>
