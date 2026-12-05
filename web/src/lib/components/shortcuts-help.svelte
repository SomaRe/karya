<script lang="ts">
  // Mounted once: listens for the keyboard shortcuts and shows the help overlay (?).
  import * as Dialog from '$lib/components/ui/dialog/index.js'
  import { builtins, handlePaletteKey, handleShortcutKey, shortcuts, shortcutUi } from '$lib/shortcuts.svelte'

  const rows = [...builtins, ...shortcuts]
  const groups = [...new Set(rows.map((r) => r.group))]
</script>

<svelte:window onkeydowncapture={handlePaletteKey} onkeydown={handleShortcutKey} />

<Dialog.Root bind:open={shortcutUi.help}>
  <Dialog.Content class="max-h-[85svh] overflow-y-auto sm:max-w-md">
    <Dialog.Header>
      <Dialog.Title>Keyboard shortcuts</Dialog.Title>
      <Dialog.Description>Off while you are typing in a field.</Dialog.Description>
    </Dialog.Header>
    {#each groups as group (group)}
      <section>
        <h3 class="text-muted-foreground mb-2 text-xs font-medium tracking-wide uppercase">{group}</h3>
        <dl class="divide-y">
          {#each rows.filter((r) => r.group === group) as row (row.label)}
            <div class="flex items-center justify-between gap-4 py-1.5">
              <dt>{row.label}</dt>
              <dd class="flex shrink-0 gap-1">
                {#each row.keys as key, i (i)}
                  <kbd class="bg-muted min-w-6 rounded border px-1.5 py-0.5 text-center font-mono text-xs">{key}</kbd>
                {/each}
              </dd>
            </div>
          {/each}
        </dl>
      </section>
    {/each}
  </Dialog.Content>
</Dialog.Root>

<style>
  /* The j/k selection (lib/keyboard-nav.ts). */
  :global([data-ticket-key]) {
    scroll-margin-top: 4.5rem;
    scroll-margin-bottom: 1rem;
  }
  :global([data-ticket-key][data-kbd-selected]) {
    outline: 2px solid color-mix(in oklab, var(--foreground) 55%, transparent);
    outline-offset: -2px;
    background-color: var(--accent);
  }
</style>
