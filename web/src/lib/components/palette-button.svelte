<script lang="ts">
  import SearchIcon from '@lucide/svelte/icons/search'
  import { Button } from '$lib/components/ui/button/index.js'
  import { palette } from '$lib/commands.svelte'
  import { cn } from '$lib/utils'

  let { class: className }: { class?: string } = $props()
  const hint = navigator.platform.startsWith('Mac') ? '⌘K' : 'Ctrl K'
</script>

<Button
  variant="outline"
  size="sm"
  class={cn('text-muted-foreground max-md:size-10 max-md:p-0', className)}
  aria-label="Search and commands"
  title="Search and commands ({hint})"
  onclick={() => (palette.open = true)}
>
  <SearchIcon />
  <kbd class="font-mono text-xs max-md:hidden">{hint}</kbd>
</Button>
