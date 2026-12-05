<script lang="ts">
  import MonitorIcon from '@lucide/svelte/icons/monitor'
  import MoonIcon from '@lucide/svelte/icons/moon'
  import SunIcon from '@lucide/svelte/icons/sun'
  import * as ToggleGroup from '$lib/components/ui/toggle-group/index.js'
  import { theme, themeModes, type ThemeMode } from '$lib/theme.svelte'

  const icons = { light: SunIcon, dark: MoonIcon, system: MonitorIcon }
</script>

<ToggleGroup.Root
  type="single"
  size="sm"
  variant="outline"
  class="mx-2"
  bind:value={() => theme.mode, (v) => v && theme.set(v as ThemeMode)}
  aria-label="Theme"
>
  {#each themeModes as mode (mode.value)}
    {@const Icon = icons[mode.value]}
    <ToggleGroup.Item value={mode.value} aria-label="{mode.label} theme" title="{mode.label} theme">
      <Icon />
    </ToggleGroup.Item>
  {/each}
</ToggleGroup.Root>
