<script lang="ts">
  import ImageButton from '$lib/components/image-button.svelte'
  import { api } from '$lib/api'
  import type { TicketImages } from '$lib/images.svelte'
  import { cn } from '$lib/utils'

  // All of a ticket's images, as thumbnails.
  let { images, dropping, onimage }: { images: TicketImages; dropping: boolean; onimage: (name: string) => void } = $props()

  const count = $derived(images.list.length + images.uploading.length)
  const thumb = 'size-24 rounded-md border object-cover'
</script>

<section aria-label="Images" data-image-strip>
<div class={cn('-m-2 rounded-md border border-dashed border-transparent p-2 transition-colors', dropping && 'border-ring bg-muted/50')}>
  <div class="flex min-h-7 items-center justify-between">
    <h3 class="text-muted-foreground text-xs font-medium tracking-wide uppercase">
      Images {#if count}<span class="tabular-nums">({count})</span>{/if}
      {#if dropping}<span class="tracking-normal normal-case">· drop to add</span>{/if}
    </h3>
    <ImageButton onpick={(files) => images.add(files)} />
  </div>
  {#if count}
    <div class="mt-2 flex flex-wrap gap-2">
      {#each images.list as image (image.file)}
        <button
          type="button"
          class="focus-visible:ring-ring/50 cursor-zoom-in rounded-md outline-none hover:opacity-90 focus-visible:ring-3"
          title={image.name}
          data-thumb={image.name}
          onclick={() => onimage(image.name)}
        >
          <img src={api.fileUrl(image)} alt={image.name} loading="lazy" class={thumb} />
        </button>
      {/each}
      {#each images.uploading as pending (pending.url)}
        <img src={pending.url} alt="Uploading {pending.name}" class={cn(thumb, 'animate-pulse opacity-50')} />
      {/each}
    </div>
  {/if}
</div>
</section>
