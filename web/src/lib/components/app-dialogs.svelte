<script lang="ts">
  import NewEpicDialog from '$lib/components/new-epic-dialog.svelte'
  import NewProjectDialog from '$lib/components/new-project-dialog.svelte'
  import NewTicketDialog from '$lib/components/new-ticket-dialog.svelte'
</script>

<!-- Dialogs opened through $lib/ui-state.svelte. -->
<NewTicketDialog />
<NewEpicDialog />
<NewProjectDialog />
