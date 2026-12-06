<script lang="ts">
  import { untrack } from 'svelte'
  import MarkdownEditor from '$lib/components/markdown-editor.svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import * as Dialog from '$lib/components/ui/dialog/index.js'
  import { Input } from '$lib/components/ui/input/index.js'
  import { Label } from '$lib/components/ui/label/index.js'
  import { keepOpenForEditor } from '$lib/editor-escape'
  import { createEpic } from '$lib/mutations.svelte'
  import { router } from '$lib/router.svelte'
  import { ui } from '$lib/ui-state.svelte'

  let name = $state('')
  let description = $state('')
  let saving = $state(false)
  // Kept apart from the request so the project name holds while the dialog closes.
  let project = $state('')

  $effect(() => {
    const request = ui.newEpic
    if (!request) return
    untrack(() => {
      project = request.project
      name = description = ''
    })
  })

  const ready = $derived(!!name.trim() && !saving)

  async function submit() {
    if (!ready) return
    saving = true
    const request = ui.newEpic
    try {
      const created = await createEpic(project, name.trim(), description)
      if (ui.newEpic !== request) return // closed meanwhile
      ui.newEpic = null
      router.go(router.epicRoute(project, created.slug))
    } catch {
      // Reported in a toast; the form stays as typed.
    } finally {
      saving = false
    }
  }

  function close(next: boolean) {
    if (!next) ui.newEpic = null
  }

  // Don't lose typed text to a stray click outside.
  function interactOutside(event: Event) {
    if (name.trim() || description.trim()) event.preventDefault()
  }

  function focusName(event: Event) {
    event.preventDefault()
    document.getElementById('new-epic-name')?.focus()
  }
</script>

<Dialog.Root open={!!ui.newEpic} onOpenChange={close}>
  <Dialog.Content
    class="max-h-[calc(100svh_-_2rem)] grid-cols-[minmax(0,1fr)] gap-4 overflow-y-auto sm:max-w-xl"
    onInteractOutside={interactOutside}
    onEscapeKeydown={keepOpenForEditor}
    onOpenAutoFocus={focusName}
  >
    <form
      class="grid min-w-0 gap-4"
      onsubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <Dialog.Header>
        <Dialog.Title>New epic</Dialog.Title>
        <Dialog.Description>A finite piece of related work in {project}. It is done when its tickets are.</Dialog.Description>
      </Dialog.Header>
      <div class="grid gap-2">
        <Label for="new-epic-name">Name</Label>
        <Input id="new-epic-name" bind:value={name} placeholder="Short name" autocomplete="off" />
      </div>
      <div class="grid min-w-0 gap-2">
        <span class="text-sm font-medium">Description</span>
        <MarkdownEditor
          value={description}
          oninput={(v) => (description = v)}
          onsubmit={submit}
          label="Description"
          placeholder="The goal, and what finished means (markdown)"
          rows={6}
        />
      </div>
      <Dialog.Footer>
        <Button type="button" variant="outline" onclick={() => close(false)}>Cancel</Button>
        <Button type="submit" disabled={!ready}>Create epic</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
