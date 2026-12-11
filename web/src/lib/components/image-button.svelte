<script lang="ts">
  import ImagePlusIcon from '@lucide/svelte/icons/image-plus'
  import { Button } from '$lib/components/ui/button/index.js'

  // Picks images from the device; a phone offers its gallery and camera.
  let { onpick, class: className = '' }: { onpick: (files: File[]) => void; class?: string } = $props()

  let input = $state<HTMLInputElement | null>(null)

  function change() {
    if (!input?.files) return
    onpick([...input.files])
    input.value = '' // picking the same file again counts
  }
</script>

<Button type="button" size="xs" variant="ghost" class={className} onclick={() => input?.click()}><ImagePlusIcon />Add image</Button>
<input bind:this={input} type="file" accept="image/*" multiple class="hidden" tabindex={-1} aria-hidden="true" onchange={change} />
