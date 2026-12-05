<script lang="ts">
  import { untrack } from 'svelte'
  import { Button } from '$lib/components/ui/button/index.js'
  import * as Dialog from '$lib/components/ui/dialog/index.js'
  import { Input } from '$lib/components/ui/input/index.js'
  import { Label } from '$lib/components/ui/label/index.js'
  import { createProject } from '$lib/mutations.svelte'
  import { defaultFilters, router } from '$lib/router.svelte'
  import { ui } from '$lib/ui-state.svelte'

  let name = $state('')
  let key = $state('')
  let saving = $state(false)

  $effect(() => {
    if (ui.newProject) untrack(() => (name = key = ''))
  })

  // Same rule as domain.ValidateProjectKey.
  const validKey = $derived(/^[A-Z][A-Z0-9]{0,11}$/.test(key))
  const ready = $derived(validKey && !!name.trim() && !saving)

  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (!ready) return
    saving = true
    try {
      const created = await createProject(key, name.trim())
      ui.newProject = false
      router.go({ project: created.key, ticket: null, filters: { ...defaultFilters } })
    } catch {
      // Reported in a toast; the form stays as typed.
    } finally {
      saving = false
    }
  }
</script>

<Dialog.Root open={ui.newProject} onOpenChange={(open) => (ui.newProject = open)}>
  <Dialog.Content class="sm:max-w-md">
    <form onsubmit={submit} class="grid gap-4">
      <Dialog.Header>
        <Dialog.Title>New project</Dialog.Title>
        <Dialog.Description>The key prefixes its ticket numbers, as in KARYA-42.</Dialog.Description>
      </Dialog.Header>
      <div class="grid gap-2">
        <Label for="new-project-name">Name</Label>
        <Input id="new-project-name" bind:value={name} autocomplete="off" />
      </div>
      <div class="grid gap-2">
        <Label for="new-project-key">Key</Label>
        <Input
          id="new-project-key"
          value={key}
          oninput={(e) => (key = e.currentTarget.value = e.currentTarget.value.toUpperCase())}
          maxlength={12}
          autocomplete="off"
          autocapitalize="characters"
          spellcheck={false}
          class="font-mono"
          aria-invalid={!!key && !validKey}
        />
        <p class="text-muted-foreground text-xs">Up to 12 letters and digits, starting with a letter. It can't be changed.</p>
      </div>
      <Dialog.Footer>
        <Button type="button" variant="outline" onclick={() => (ui.newProject = false)}>Cancel</Button>
        <Button type="submit" disabled={!ready}>Create project</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
