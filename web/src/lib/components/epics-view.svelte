<script lang="ts">
  import PlusIcon from '@lucide/svelte/icons/plus'
  import EpicProgress from '$lib/components/epic-progress.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import type { Epic } from '$lib/api'
  import { firstLine, sortEpics } from '$lib/meta'
  import { router } from '$lib/router.svelte'
  import { openNewEpic } from '$lib/ui-state.svelte'
  import { cn } from '$lib/utils'

  let { project, epics, loading }: { project: string; epics: Epic[]; loading: boolean } = $props()

  let showDone = $state(false)

  const done = $derived(epics.filter((e) => e.status === 'done'))
  // Done epics stay out of the way until asked for; Misc is listed last.
  const shown = $derived(sortEpics(showDone ? epics : epics.filter((e) => e.status === 'open')))
</script>

<div class="flex flex-col gap-3">
  <div class="flex flex-wrap items-center gap-2">
    <h2 class="text-muted-foreground text-xs font-medium tracking-wide uppercase">
      Epics {#if !loading}<span class="tabular-nums">({shown.length})</span>{/if}
    </h2>
    <div class="ml-auto flex items-center gap-2">
      {#if done.length}
        <Button size="sm" variant="outline" aria-pressed={showDone} onclick={() => (showDone = !showDone)}>
          {showDone ? 'Hide done' : 'Show done'}
          <span class="text-muted-foreground tabular-nums">({done.length})</span>
        </Button>
      {/if}
      <Button size="sm" onclick={() => openNewEpic(project)} aria-label="New epic">
        <PlusIcon />
        New epic
      </Button>
    </div>
  </div>

  {#if loading && !epics.length}
    <div class="flex flex-col gap-2">
      {#each { length: 4 } as _, i (i)}<Skeleton class="h-16 rounded-lg" />{/each}
    </div>
  {:else}
    <ul class="flex flex-col gap-2">
      {#each shown as epic (epic.slug)}
        {@const summary = firstLine(epic.description)}
        <li>
          <a
            href={router.href(router.epicRoute(project, epic.slug))}
            data-epic-row={epic.slug}
            class={cn(
              'bg-card hover:border-foreground/20 focus-visible:ring-ring/50 grid gap-x-6 gap-y-1.5 rounded-lg border p-3 transition-colors outline-none focus-visible:ring-3 md:grid-cols-[minmax(0,1fr)_16rem] md:items-center',
              epic.status === 'done' && 'text-muted-foreground',
            )}
          >
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="truncate text-sm font-medium">{epic.name}</span>
                <span
                  class={cn(
                    'shrink-0 rounded-full border px-1.5 py-px text-[0.6875rem]',
                    epic.status === 'done' ? 'border-emerald-500/40 text-emerald-700 dark:text-emerald-400' : 'text-muted-foreground',
                  )}>{epic.status === 'done' ? 'Done' : 'Open'}</span
                >
              </div>
              <p class="text-muted-foreground truncate text-xs">{summary || 'No description'}</p>
            </div>
            <EpicProgress progress={epic.progress} status={epic.status} />
          </a>
        </li>
      {:else}
        <li class="text-muted-foreground py-12 text-center text-sm">No open epics.</li>
      {/each}
    </ul>
  {/if}
</div>
