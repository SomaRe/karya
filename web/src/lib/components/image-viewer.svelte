<script lang="ts">
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left'
  import ChevronRightIcon from '@lucide/svelte/icons/chevron-right'
  import CopyIcon from '@lucide/svelte/icons/copy'
  import ExternalLinkIcon from '@lucide/svelte/icons/external-link'
  import TrashIcon from '@lucide/svelte/icons/trash-2'
  import { toast } from 'svelte-sonner'
  import { Button } from '$lib/components/ui/button/index.js'
  import * as Dialog from '$lib/components/ui/dialog/index.js'
  import { api } from '$lib/api'
  import { imageMarkdown, type TicketImages } from '$lib/images.svelte'
  import { formatDate } from '$lib/meta'
  import { removeAttachment } from '$lib/mutations.svelte'

  // A ticket's images, one at a time and full size. `name` is the one shown; null is closed.
  let { images, name = $bindable(null) }: { images: TicketImages; name: string | null } = $props()

  const index = $derived(images.list.findIndex((a) => a.name === name))
  const image = $derived(images.list[index])
  const many = $derived(images.list.length > 1)

  let confirming = $state(false)
  let removing = $state(false)
  $effect(() => {
    void name
    confirming = false
  })

  function step(by: number) {
    if (many) name = images.list[(index + by + images.list.length) % images.list.length].name
  }

  function key(event: KeyboardEvent) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
    event.preventDefault()
    step(event.key === 'ArrowLeft' ? -1 : 1)
  }

  let touchX: number | null = null
  function touchend(event: TouchEvent) {
    const moved = touchX === null ? 0 : event.changedTouches[0].clientX - touchX
    touchX = null
    if (Math.abs(moved) > 50) step(moved > 0 ? -1 : 1)
  }

  async function copy() {
    if (!image) return
    try {
      await navigator.clipboard.writeText(imageMarkdown(image.name))
      toast.success('Copied. Paste it into the description or a note.')
    } catch {
      // The clipboard needs https, which the Tailscale address doesn't have.
      toast('Type this where the image should go', { description: imageMarkdown(image.name), duration: 20000 })
    }
  }

  async function remove() {
    if (!image) return
    if (!confirming) return void (confirming = true)
    const gone = image
    const next = images.list[index + 1] ?? images.list[index - 1]
    removing = true
    try {
      await removeAttachment(gone)
      images.list = images.list.filter((a) => a.file !== gone.file)
      name = next?.name ?? null
    } catch {
      // Reported in a toast.
    } finally {
      removing = false
      confirming = false
    }
  }
</script>

<Dialog.Root open={!!image} onOpenChange={(open) => !open && (name = null)}>
  <Dialog.Content class="w-fit max-w-[calc(100vw_-_1rem)] min-w-[min(28rem,calc(100vw_-_1rem))] gap-3 p-3 sm:max-w-[calc(100vw_-_4rem)]" onkeydown={key} data-image-viewer>
    {#if image}
      <Dialog.Header class="gap-0.5 pr-10">
        <Dialog.Title class="truncate text-sm">{image.name}</Dialog.Title>
        <Dialog.Description class="text-xs">
          {image.actor ? `${image.actor} · ` : ''}{formatDate(image.created_at)}{many ? ` · ${index + 1} of ${images.list.length}` : ''}
        </Dialog.Description>
      </Dialog.Header>
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="relative flex justify-center" ontouchstart={(e) => (touchX = e.touches.length === 1 ? e.touches[0].clientX : null)} ontouchend={touchend}>
        <img src={api.fileUrl(image)} alt={image.name} class="max-h-[calc(100svh_-_11rem)] min-h-16 max-w-full rounded-md object-contain" />
        {#if many}
          <Button size="icon-sm" variant="secondary" class="absolute top-1/2 left-1 -translate-y-1/2 opacity-80" aria-label="Previous image" onclick={() => step(-1)}><ChevronLeftIcon /></Button>
          <Button size="icon-sm" variant="secondary" class="absolute top-1/2 right-1 -translate-y-1/2 opacity-80" aria-label="Next image" onclick={() => step(1)}><ChevronRightIcon /></Button>
        {/if}
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="outline" onclick={copy} title="Copies the text that shows this image in a description or note"><CopyIcon />Copy for text</Button>
        <Button size="sm" variant="outline" href={api.fileUrl(image)} target="_blank" aria-label="Open in a new tab"><ExternalLinkIcon /></Button>
        <Button size="sm" variant={confirming ? 'destructive' : 'ghost'} class="ml-auto" disabled={removing} onclick={remove}>
          <TrashIcon />{confirming ? 'Remove for good?' : 'Remove'}
        </Button>
      </div>
    {/if}
  </Dialog.Content>
</Dialog.Root>
