<script lang="ts">
  import { Button } from '$lib/components/ui/button/index.js'

  // Shown while a draft is open and the saved value has since changed. Replacing
  // it takes this explicit choice.
  let {
    what,
    current,
    onreplace,
    ondiscard,
    disabled = false,
  }: { what: string; current: string; onreplace: () => void; ondiscard: () => void; disabled?: boolean } = $props()
</script>

<div role="alert" class="rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm">
  <p class="font-medium">The {what} changed elsewhere while you were editing.</p>
  <p class="text-muted-foreground text-xs">Your draft is kept and nothing was overwritten. The saved version is now:</p>
  <pre class="bg-background/60 my-2 max-h-40 overflow-auto rounded border p-2 text-xs whitespace-pre-wrap break-words">{current || '(empty)'}</pre>
  <div class="flex flex-wrap gap-2">
    <Button size="sm" variant="outline" onclick={ondiscard}>Use the saved version</Button>
    <Button size="sm" variant="destructive" onclick={onreplace} {disabled}>Replace it with mine</Button>
  </div>
</div>
