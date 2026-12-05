<script lang="ts">
  import { Textarea } from '$lib/components/ui/textarea/index.js'
  import * as ToggleGroup from '$lib/components/ui/toggle-group/index.js'
  import { renderMarkdown } from '$lib/markdown'
  import { cn } from '$lib/utils'

  // A markdown textarea with a write/preview switch. Ctrl/Cmd+Enter submits.
  let {
    value,
    oninput,
    onsubmit,
    label,
    placeholder = '',
    rows = 3,
    autofocus = false,
    class: className = '',
  }: {
    value: string
    oninput: (value: string) => void
    onsubmit: () => void
    label: string
    placeholder?: string
    rows?: number
    autofocus?: boolean
    class?: string
  } = $props()

  let mode = $state<'write' | 'preview'>('write')

  function keydown(event: KeyboardEvent) {
    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault()
      onsubmit()
    }
  }

  const focus = (node: HTMLTextAreaElement) => {
    if (autofocus) node.focus()
  }
</script>

<div class="grid min-w-0 gap-1.5">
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
  {#if mode === 'write'}
    <Textarea
      {value}
      {rows}
      {placeholder}
      aria-label={label}
      class={cn('max-h-[50svh] font-mono md:text-[0.8125rem]', className)}
      oninput={(e) => oninput(e.currentTarget.value)}
      onkeydown={keydown}
      {@attach focus}
    />
  {:else}
    <div class={cn('max-h-[50svh] min-h-16 overflow-y-auto rounded-md border border-dashed px-2.5 py-2', className)}>
      {#if value.trim()}
        <div class="markdown">{@html renderMarkdown(value)}</div>
      {:else}
        <p class="text-muted-foreground text-sm">Nothing to preview.</p>
      {/if}
    </div>
  {/if}
</div>
