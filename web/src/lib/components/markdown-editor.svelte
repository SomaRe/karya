<script lang="ts">
  import { tick } from 'svelte'
  import ImageButton from '$lib/components/image-button.svelte'
  import Markdown from '$lib/components/markdown.svelte'
  import { Textarea } from '$lib/components/ui/textarea/index.js'
  import * as ToggleGroup from '$lib/components/ui/toggle-group/index.js'
  import { hasFiles, imageMarkdown, pastedImages, type ImageTarget } from '$lib/images.svelte'
  import { cn } from '$lib/utils'

  // A markdown textarea with a write/preview switch. Ctrl/Cmd+Enter submits.
  // Given `images`, an image pasted, dropped or picked goes into the text at the cursor.
  let {
    value,
    oninput,
    onsubmit,
    label,
    placeholder = '',
    rows = 3,
    autofocus = false,
    images,
    class: className = '',
  }: {
    value: string
    oninput: (value: string) => void
    onsubmit: () => void
    label: string
    placeholder?: string
    rows?: number
    autofocus?: boolean
    images?: ImageTarget
    class?: string
  } = $props()

  let mode = $state<'write' | 'preview'>('write')

  function keydown(event: KeyboardEvent) {
    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault()
      onsubmit()
    }
  }

  let textarea: HTMLTextAreaElement | null = null
  // Where the cursor was last, or null before the text was ever clicked.
  let cursor: number | null = null
  let dropping = $state(false)

  const attach = (node: HTMLTextAreaElement) => {
    textarea = node
    if (autofocus) node.focus()
    return () => (textarea = null)
  }

  async function insert(files: File[]) {
    if (!images) return
    const names = images.add(files, (name) => {
      // Not uploaded after all. The editor may be closed, or open on another ticket, by now.
      if (mounted) oninput(value.replace(imageMarkdown(name) + '\n', '').replace(imageMarkdown(name), ''))
    })
    if (!names.length) return
    if (textarea && document.activeElement === textarea) cursor = textarea.selectionStart
    mode = 'write'
    await tick()
    const at = Math.min(cursor ?? value.length, value.length)
    const before = value.slice(0, at)
    const text = (before && !before.endsWith('\n') ? '\n' : '') + names.map(imageMarkdown).join('\n') + '\n'
    oninput(before + text + value.slice(at))
    await tick()
    cursor = at + text.length
    textarea?.focus()
    textarea?.setSelectionRange(cursor, cursor)
  }

  let mounted = true
  $effect(() => () => void (mounted = false))

  function paste(event: ClipboardEvent) {
    const files = images ? pastedImages(event) : []
    if (!files.length) return
    event.preventDefault()
    event.stopPropagation() // the panel around the editor takes images too
    insert(files)
  }

  function dragover(event: DragEvent) {
    if (!images || !hasFiles(event)) return
    event.preventDefault()
    event.stopPropagation()
    dropping = true
  }

  function drop(event: DragEvent) {
    dropping = false
    if (!images || !hasFiles(event)) return
    event.preventDefault()
    event.stopPropagation()
    insert([...event.dataTransfer!.files])
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class={cn('grid min-w-0 gap-1.5 rounded-md', dropping && 'ring-ring/60 ring-2 ring-offset-2 ring-offset-background')}
  onpaste={paste}
  ondragover={dragover}
  ondragleave={() => (dropping = false)}
  ondrop={drop}
  data-image-drop={images ? '' : undefined}
>
  <div class="flex items-center justify-between gap-2">
  <ToggleGroup.Root
    type="single"
    size="sm"
    variant="outline"
    class="justify-self-start"
    value={mode}
    onValueChange={(v) => v && (mode = v as typeof mode)}
    aria-label="{label} editor mode"
  >
    <ToggleGroup.Item value="write" class="h-7 px-2.5 text-xs">Write</ToggleGroup.Item>
    <ToggleGroup.Item value="preview" class="h-7 px-2.5 text-xs">Preview</ToggleGroup.Item>
  </ToggleGroup.Root>
  {#if images}<ImageButton onpick={insert} />{/if}
  </div>
  {#if mode === 'write'}
    <Textarea
      {value}
      {rows}
      {placeholder}
      aria-label={label}
      class={cn('max-h-[50svh] font-mono md:text-[0.8125rem]', className)}
      oninput={(e) => oninput(e.currentTarget.value)}
      onkeydown={keydown}
      onblur={() => (cursor = textarea?.selectionStart ?? null)}
      {@attach attach}
    />
  {:else}
    <div class={cn('max-h-[50svh] min-h-16 overflow-y-auto rounded-md border border-dashed px-2.5 py-2', className)}>
      {#if value.trim()}
        <Markdown source={value} {images} />
      {:else}
        <p class="text-muted-foreground text-sm">Nothing to preview.</p>
      {/if}
    </div>
  {/if}
</div>
