<script lang="ts" generics="T extends string">
  import * as Select from '$lib/components/ui/select/index.js'
  import { cn } from '$lib/utils'

  // A select over a fixed list. The shown value is always `value`, so a save
  // that fails snaps back instead of leaving the picked option displayed.
  let {
    label,
    value,
    options,
    onchange,
    display,
    disabled = false,
    class: className = '',
  }: {
    label: string
    value: T
    options: { value: T; label: string }[]
    onchange: (value: T) => void
    /** Trigger text; defaults to the option's label. */
    display?: string
    disabled?: boolean
    class?: string
  } = $props()

  const text = $derived(display ?? options.find((o) => o.value === value)?.label ?? value)
</script>

<Select.Root type="single" bind:value={() => value, (next) => next && next !== value && onchange(next as T)} {disabled}>
  <Select.Trigger size="sm" class={cn(className)} aria-label={label}>
    <span class="truncate">{text}</span>
  </Select.Trigger>
  <Select.Content>
    {#each options as option (option.value)}
      <Select.Item value={option.value} label={option.label} />
    {/each}
  </Select.Content>
</Select.Root>
