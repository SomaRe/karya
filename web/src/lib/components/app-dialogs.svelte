<script lang="ts">
  import NewProjectDialog from '$lib/components/new-project-dialog.svelte'
  import NewTicketDialog from '$lib/components/new-ticket-dialog.svelte'
</script>

<!-- Dialogs opened through $lib/ui-state.svelte. -->
<NewTicketDialog />
<NewProjectDialog />
