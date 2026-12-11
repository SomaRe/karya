<script lang="ts">
  import PencilIcon from '@lucide/svelte/icons/pencil'
  import OptionSelect from '$lib/components/option-select.svelte'
  import ProjectBadge from '$lib/components/project-badge.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import * as Dialog from '$lib/components/ui/dialog/index.js'
  import { Label } from '$lib/components/ui/label/index.js'
  import { Textarea } from '$lib/components/ui/textarea/index.js'
  import type { Epic, Project, ProjectStatus } from '$lib/api'
  import { formatDate, projectStatuses, timeAgo } from '$lib/meta'
  import { updateProject } from '$lib/mutations.svelte'

  // The top of a project's page: its status, the note on it, and a dialog to change both.
  let { project, epics }: { project: Project; epics: Epic[] } = $props()

  const own = $derived(epics.filter((e) => e.project_id === project.id))
  const idle = $derived(own.length > 0 && own.every((e) => e.progress.open === 0))

  let open = $state(false)
  let saving = $state(false)
  let status = $state<ProjectStatus>('active')
  let note = $state('')
  const hint = $derived(projectStatuses.find((s) => s.value === status)?.hint)

  function edit() {
    status = project.status
    note = project.status_note
    open = true
  }

  /** A note explains its own status: picking another drops it, unless it was edited. */
  function pick(next: ProjectStatus) {
    const untouched = note === (status === project.status ? project.status_note : '')
    status = next
    if (untouched) note = next === project.status ? project.status_note : ''
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (saving) return
    saving = true
    try {
      await updateProject(project, { status, status_note: note.trim() })
      open = false
    } catch {
      // Reported in a toast; the form stays as typed.
    } finally {
      saving = false
    }
  }
</script>

<section aria-label="Project status" class="flex items-start gap-2 text-sm" data-project-bar>
  <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 pt-1 max-md:pt-2">
    <ProjectBadge status={project.status} />
    {#if project.status_note}<span class="min-w-0 break-words">{project.status_note}</span>{/if}
    <span class="text-muted-foreground text-xs">
      {#if project.status_changed_at}<time datetime={project.status_changed_at} title={formatDate(project.status_changed_at)}
          >{timeAgo(project.status_changed_at)}</time
        >{/if}{#if idle}{project.status_changed_at ? ' · ' : ''}no open work{/if}
    </span>
  </div>
  <Button size="icon-sm" variant="ghost" class="text-muted-foreground max-md:size-10" aria-label="Change project status" title="Change project status" onclick={edit}>
    <PencilIcon />
  </Button>
</section>

<Dialog.Root bind:open>
  <Dialog.Content class="sm:max-w-md">
    <form onsubmit={submit} class="grid min-w-0 gap-4">
      <Dialog.Header>
        <Dialog.Title>Status of {project.name}</Dialog.Title>
        <Dialog.Description>Its tickets and epics stay as they are.</Dialog.Description>
      </Dialog.Header>
      <div class="grid gap-2">
        <OptionSelect label="Project status" value={status} options={projectStatuses} onchange={pick} class="w-full" />
        <p class="text-muted-foreground text-xs">{hint}</p>
      </div>
      <div class="grid gap-2">
        <Label for="project-status-note">Note (optional)</Label>
        <Textarea id="project-status-note" bind:value={note} placeholder="Why, or what's next" rows={3} />
      </div>
      <Dialog.Footer>
        <Button type="button" variant="outline" onclick={() => (open = false)}>Cancel</Button>
        <Button type="submit" disabled={saving}>Save</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
