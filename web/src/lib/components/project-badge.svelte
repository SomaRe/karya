<script lang="ts">
  import type { ProjectStatus } from '$lib/api'
  import { projectStatusBadge, projectStatusLabel } from '$lib/meta'
  import { cn } from '$lib/utils'

  let { status, class: className }: { status: ProjectStatus; class?: string } = $props()
</script>

<span
  data-project-status={status}
  class={cn('shrink-0 rounded-full border px-1.5 py-px text-[0.6875rem] leading-4 whitespace-nowrap', projectStatusBadge[status], className)}
  >{projectStatusLabel(status)}</span
>
