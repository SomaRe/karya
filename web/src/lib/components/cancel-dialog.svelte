<script lang="ts">
  import { Button } from '$lib/components/ui/button/index.js'
  import * as Dialog from '$lib/components/ui/dialog/index.js'
  import { Label } from '$lib/components/ui/label/index.js'
  import { Textarea } from '$lib/components/ui/textarea/index.js'
  import type { Ticket } from '$lib/api'

  // Karya requires a reason to cancel a ticket; it is stored and also appended as a note.
  let {
    ticket = $bindable(null),
    onconfirm,
  }: { ticket: Ticket | null; onconfirm: (ticket: Ticket, reason: string) => void } = $props()

  let reason = $state('')
  $effect(() => {
    if (ticket) reason = ''
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (!ticket || !reason.trim()) return
    const target = ticket
    ticket = null
    onconfirm(target, reason.trim())
  }
</script>

<Dialog.Root open={!!ticket} onOpenChange={(open) => !open && (ticket = null)}>
  <Dialog.Content class="sm:max-w-md">
    <form onsubmit={submit} class="grid gap-4">
      <Dialog.Header>
        <Dialog.Title>Cancel {ticket?.key}?</Dialog.Title>
        <Dialog.Description>{ticket?.title}</Dialog.Description>
      </Dialog.Header>
      <div class="grid gap-2">
        <Label for="cancel-reason">Reason</Label>
        <Textarea id="cancel-reason" bind:value={reason} placeholder="Why it is no longer wanted" rows={3} required />
        <p class="text-muted-foreground text-xs">Saved on the ticket and added to its notes.</p>
      </div>
      <Dialog.Footer>
        <Button type="button" variant="outline" onclick={() => (ticket = null)}>Keep it</Button>
        <Button type="submit" variant="destructive" disabled={!reason.trim()}>Cancel ticket</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
