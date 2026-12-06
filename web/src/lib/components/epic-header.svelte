<script lang="ts">
  import ArrowLeftIcon from '@lucide/svelte/icons/arrow-left'
  import PencilIcon from '@lucide/svelte/icons/pencil'
  import CheckIcon from '@lucide/svelte/icons/check'
  import DescriptionEditor from '$lib/components/description-editor.svelte'
  import EpicProgress from '$lib/components/epic-progress.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import { Input } from '$lib/components/ui/input/index.js'
  import type { Epic, EpicPatch } from '$lib/api'
  import { MISC } from '$lib/meta'
  import { updateEpic } from '$lib/mutations.svelte'
  import { router } from '$lib/router.svelte'
  import { cn } from '$lib/utils'

  // The top of an epic's page: name, status and progress, its description, and the actions.
  let { project, epic }: { project: string; epic: Epic } = $props()

  const builtIn = $derived(epic.slug === MISC)
  let saving = $state(false)
  let renaming = $state(false)
  let name = $state('')

  /** Reports whether the edit was saved; a refusal is explained in a toast. */
  async function save(patch: EpicPatch): Promise<boolean> {
    saving = true
    try {
      await updateEpic(project, epic, patch)
      return true
    } catch {
      return false
    } finally {
      saving = false
    }
  }

  function startRename() {
    name = epic.name
    renaming = true
  }

  async function rename() {
    if (saving || !name.trim()) return
    if (name.trim() === epic.name) return void (renaming = false)
    if (await save({ name: name.trim() })) renaming = false
  }

  function renameKey(event: KeyboardEvent) {
    if (event.key === 'Enter' && !event.isComposing) {
      event.preventDefault()
      rename()
    } else if (event.key === 'Escape') {
      event.preventDefault()
      renaming = false
    }
  }

  const focus = (node: HTMLInputElement | null) => {
    node?.focus()
    node?.select()
  }

  const { progress } = $derived(epic)
</script>

<section class="flex flex-col gap-4 rounded-lg border p-4" aria-label="Epic {epic.name}" data-epic-page={epic.slug}>
  <div class="flex flex-col gap-2">
    <a href={router.href(router.epicRoute(project, null))} class="text-muted-foreground hover:text-foreground inline-flex items-center gap-1 self-start text-xs max-md:min-h-10">
      <ArrowLeftIcon class="size-3.5" />
      Epics
    </a>
    <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
      {#if renaming}
        <div class="flex min-w-0 flex-1 items-center gap-1.5" data-editor>
          <Input bind:value={name} aria-label="Epic name" class="h-9 min-w-0 flex-1 text-base" onkeydown={renameKey} {@attach focus} />
          <Button size="sm" onclick={rename} disabled={saving || !name.trim()}>Save</Button>
          <Button size="sm" variant="ghost" onclick={() => (renaming = false)}>Cancel</Button>
        </div>
      {:else}
        <h2 class="min-w-0 text-xl leading-snug font-semibold break-words">{epic.name}</h2>
        <span
          data-epic-status
          class={cn(
            'rounded-full border px-2 py-0.5 text-xs',
            epic.status === 'done' ? 'border-emerald-500/40 text-emerald-700 dark:text-emerald-400' : 'text-muted-foreground',
          )}>{epic.status === 'done' ? 'Done' : 'Open'}</span
        >
        {#if !builtIn}
          <div class="ml-auto flex items-center gap-2">
            <Button size="sm" variant="ghost" onclick={startRename} aria-label="Rename epic"><PencilIcon />Rename</Button>
            {#if epic.status === 'done'}
              <Button size="sm" variant="outline" onclick={() => save({ status: 'open' })} disabled={saving}>Reopen</Button>
            {:else}
              <Button size="sm" onclick={() => save({ status: 'done' })} disabled={saving}><CheckIcon />Mark done</Button>
            {/if}
          </div>
        {/if}
      {/if}
    </div>
  </div>

  <div class="flex flex-col gap-1">
    <EpicProgress {progress} status={epic.status} class="max-w-md" />
    <p class="text-muted-foreground text-xs tabular-nums">
      {progress.done} done · {progress.open} open{progress.cancelled ? ` · ${progress.cancelled} cancelled` : ''}
    </p>
  </div>

  {#if builtIn}
    <p class="text-muted-foreground text-xs">Misc is built in: it holds work that belongs to no other epic, and can't be renamed or marked done.</p>
  {/if}

  {#key epic.slug}
    <DescriptionEditor
      id="epic-description:{project}/{epic.slug}"
      value={epic.description}
      {saving}
      save={(description) => save({ description })}
      empty="No description. Say what this epic is for and what finished means."
    />
  {/key}
</section>
