<script lang="ts">
  import type { EpicProgress, EpicStatus } from '$lib/api'
  import { progressOf } from '$lib/meta'
  import { cn } from '$lib/utils'

  // A bar and "n / m": tickets done out of those that count (cancelled ones don't).
  let {
    progress,
    status = 'open',
    compact = false,
    class: className = '',
  }: { progress: EpicProgress; status?: EpicStatus; compact?: boolean; class?: string } = $props()

  const counts = $derived(progressOf(progress))
  const percent = $derived(counts.of > 0 ? Math.round((counts.done / counts.of) * 100) : 0)
</script>

<div class={cn('flex min-w-0 items-center gap-2', className)} data-epic-progress>
  <div
    class={cn('bg-muted h-1.5 overflow-hidden rounded-full', compact ? 'w-16' : 'min-w-16 flex-1')}
    role="progressbar"
    aria-label="Epic progress"
    aria-valuemin={0}
    aria-valuemax={counts.of}
    aria-valuenow={counts.done}
  >
    <div class={cn('h-full rounded-full', status === 'done' ? 'bg-emerald-500/70' : 'bg-emerald-500')} style:width="{percent}%"></div>
  </div>
  <span class="text-muted-foreground text-xs whitespace-nowrap tabular-nums">{counts.done} / {counts.of}</span>
</div>
