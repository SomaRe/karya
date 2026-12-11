<script lang="ts">
  import { untrack } from 'svelte'
  import XIcon from '@lucide/svelte/icons/x'
  import EpicPicker from '$lib/components/epic-picker.svelte'
  import MarkdownEditor from '$lib/components/markdown-editor.svelte'
  import OptionSelect from '$lib/components/option-select.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import * as Dialog from '$lib/components/ui/dialog/index.js'
  import { Input } from '$lib/components/ui/input/index.js'
  import { Label } from '$lib/components/ui/label/index.js'
  import { api, isAbort, type Epic, type Priority, type Project, type Ticket, type TicketType } from '$lib/api'
  import { hasFiles, NewTicketImages, pastedImages } from '$lib/images.svelte'
  import { keepOpenForEditor } from '$lib/editor-escape'
  import { isInactive, MISC, priorities, priorityLabel, projectStatusLabel, types } from '$lib/meta'
  import { loadFailed } from '$lib/live.svelte'
  import { changes, createTicket } from '$lib/mutations.svelte'
  import { projectOf, router } from '$lib/router.svelte'
  import { ui } from '$lib/ui-state.svelte'

  const NONE = '_none'

  let projects = $state<Project[]>([])
  let epics = $state<Epic[]>([])
  let tickets = $state<Ticket[]>([])
  let error = $state<string | null>(null)

  let project = $state('')
  let title = $state('')
  let description = $state('')
  let type = $state<TicketType>('task')
  let priority = $state<Priority>('medium')
  // The epic asked for; `epic` below is what is actually used (an epic that isn't open falls back to Misc).
  let wantedEpic = $state('')
  let parent = $state('')
  let saving = $state(false)
  const images = new NewTicketImages()
  // Whether to ask for the project; kept apart from the request so it holds while the dialog closes.
  let choosing = $state(false)

  const open = $derived(!!ui.newTicket)

  // Start from a blank form each time the dialog is opened.
  $effect(() => {
    const request = ui.newTicket
    if (!request) return
    untrack(() => {
      project = request.project ?? ''
      choosing = !request.project
      title = description = parent = ''
      images.clear()
      wantedEpic = request.epic
      type = 'task'
      priority = 'medium'
      error = null
    })
  })

  $effect(() => {
    if (!open) return
    void changes.version
    const controller = new AbortController()
    api
      .projects(controller.signal)
      .then((list) => (projects = list))
      .catch(fail)
    return () => controller.abort()
  })

  $effect(() => {
    if (!open || !project) return
    void changes.version
    const controller = new AbortController()
    const key = project
    Promise.all([api.epics(key, controller.signal), api.tickets({ project: key }, controller.signal)])
      .then(([e, t]) => {
        epics = e
        tickets = t
      })
      .catch(fail)
    return () => controller.abort()
  })

  function fail(e: unknown) {
    if (!isAbort(e)) error = loadFailed(e, ownEpics.length > 0) ?? error
  }

  function pickProject(key: string) {
    project = key
    wantedEpic = MISC
    parent = ''
    epics = []
    tickets = []
  }

  // Only offer data that belongs to the picked project (the previous one's may still be loading out).
  const projectId = $derived(projects.find((p) => p.key === project)?.id)
  const ownEpics = $derived(epics.filter((e) => e.project_id === projectId))
  const epic = $derived(ownEpics.some((e) => e.slug === wantedEpic && e.status === 'open') ? wantedEpic : MISC)
  const projectName = $derived(projects.find((p) => p.key === project)?.name ?? project)

  // Unfinished tickets first, newest first.
  const finished = (t: Ticket) => Number(t.status === 'done' || t.status === 'cancelled')
  const parentOptions = $derived([
    { value: NONE, label: 'No parent' },
    ...tickets
      .filter((t) => projectOf(t.key) === project)
      .sort((a, b) => finished(a) - finished(b) || b.number - a.number)
      .map((t) => ({ value: t.key, label: `${t.key} · ${t.title.length > 60 ? t.title.slice(0, 59) + '…' : t.title}` })),
  ])

  // The epic list has to be loaded, so the epic shown is the one used.
  const ready = $derived(!!project && !!title.trim() && ownEpics.length > 0 && !saving)

  async function submit() {
    if (!ready) return
    saving = true
    const request = ui.newTicket
    try {
      const created = await createTicket(project, {
        title: title.trim(),
        description,
        type,
        priority,
        epic,
        ...(parent && { parent }),
      })
      await images.upload(project, created.key)
      if (ui.newTicket !== request) return // closed meanwhile
      ui.newTicket = null
      const key = projectOf(created.key)
      // Open it over the current page, unless that page is another project.
      if (router.route.project && router.route.project !== key) {
        router.go({ project: key, ticket: created.key, epic: null, filters: { ...router.route.filters, epic: '' } })
      } else {
        router.go({ ticket: created.key })
      }
    } catch {
      // Reported in a toast; the form stays as typed.
    } finally {
      saving = false
    }
  }

  function close(next: boolean) {
    if (!next) ui.newTicket = null
  }

  // Don't lose typed text to a stray click outside.
  function interactOutside(event: Event) {
    if (title.trim() || description.trim() || images.list.length) event.preventDefault()
  }

  // Outside the description, a pasted or dropped image is attached without going into the text.
  function paste(event: ClipboardEvent) {
    const files = pastedImages(event)
    if (!files.length) return
    event.preventDefault()
    images.add(files)
  }

  function drop(event: DragEvent) {
    if (!hasFiles(event)) return
    event.preventDefault()
    images.add([...event.dataTransfer!.files])
  }

  function focusTitle(event: Event) {
    event.preventDefault()
    document.getElementById('new-ticket-title')?.focus()
  }
</script>

<Dialog.Root {open} onOpenChange={close}>
  <Dialog.Content
    class="max-h-[calc(100svh_-_2rem)] grid-cols-[minmax(0,1fr)] gap-4 overflow-y-auto sm:max-w-xl"
    onInteractOutside={interactOutside}
    onpaste={paste}
    ondragover={(e) => hasFiles(e) && e.preventDefault()}
    ondrop={drop}
    onEscapeKeydown={keepOpenForEditor}
    onOpenAutoFocus={focusTitle}
  >
    <form
      class="grid min-w-0 gap-4"
      onsubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <Dialog.Header>
        <Dialog.Title>New ticket</Dialog.Title>
        <Dialog.Description>{project ? `In ${projectName}, starting in the backlog.` : 'Pick a project.'}</Dialog.Description>
      </Dialog.Header>
      {#if error}<p role="alert" class="text-destructive text-sm">{error}</p>{/if}
      {#if choosing}
        <OptionSelect
          label="Project"
          value={project}
          display={project ? projectName : 'Choose a project'}
          options={projects.map((p) => ({ value: p.key, label: `${p.name} (${p.key})${isInactive(p) ? ` · ${projectStatusLabel(p.status)}` : ''}` }))}
          onchange={pickProject}
          class="w-full"
        />
      {/if}
      <div class="grid gap-2">
        <Label for="new-ticket-title">Title</Label>
        <Input
          id="new-ticket-title"
          bind:value={title}
          placeholder="Short summary"
          autocomplete="off"
          onkeydown={(e) => e.key === 'Enter' && (e.ctrlKey || e.metaKey) && (e.preventDefault(), submit())}
        />
      </div>
      <div class="grid min-w-0 gap-2">
        <span class="text-sm font-medium">Description</span>
        <MarkdownEditor
          value={description}
          oninput={(v) => (description = v)}
          onsubmit={submit}
          label="Description"
          placeholder="Problem, intended outcome, how to verify (markdown)"
          rows={6}
          {images}
        />
        {#if images.list.length}
          <div class="flex flex-wrap gap-2" aria-label="Images">
            {#each images.list as image (image.url)}
              <div class="relative" data-thumb={image.name}>
                <img src={image.url} alt={image.name} title={image.name} class="size-16 rounded-md border object-cover" />
                <button
                  type="button"
                  class="bg-background absolute -top-1.5 -right-1.5 rounded-full border p-0.5 shadow-sm max-md:p-1.5"
                  aria-label="Remove {image.name}"
                  onclick={() => images.remove(image.name)}><XIcon class="size-3.5" /></button
                >
              </div>
            {/each}
          </div>
        {/if}
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <OptionSelect label="Type" value={type} options={types} onchange={(v) => (type = v)} />
        <OptionSelect
          label="Priority"
          value={priority}
          options={priorities}
          display="{priorityLabel(priority)} priority"
          onchange={(v) => (priority = v)}
        />
        {#if project && ownEpics.length}
          <EpicPicker epics={ownEpics.filter((e) => e.status === 'open')} value={epic} onchange={(slug) => (wantedEpic = slug)} />
        {/if}
      </div>
      {#if parentOptions.length > 1}
        <OptionSelect
          label="Parent ticket"
          value={parent || NONE}
          options={parentOptions}
          onchange={(v) => (parent = v === NONE ? '' : v)}
          class="w-full min-w-0"
        />
      {/if}
      <Dialog.Footer>
        <Button type="button" variant="outline" onclick={() => close(false)}>Cancel</Button>
        <Button type="submit" disabled={!ready}>Create ticket</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
