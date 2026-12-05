<script lang="ts">
  import type { Status } from '$lib/api'
  import { statusDot, statusLabel } from '$lib/meta'
  import { cn } from '$lib/utils'

  let { status, class: className }: { status: Status; class?: string } = $props()
</script>

<span class={cn('inline-flex items-center gap-1.5 text-sm whitespace-nowrap', className)}>
  <span class={cn('size-2 shrink-0 rounded-full', statusDot[status])}></span>
  {statusLabel(status)}
</span>
