<script lang="ts">
  import OptionSelect from '$lib/components/option-select.svelte'
  import type { Epic } from '$lib/api'
  import { sortEpics } from '$lib/meta'

  // An epic select. value is a slug. Only open epics are offered, plus the one
  // already chosen (a ticket can still sit in a done epic). A ticket always has an epic.
  let {
    epics,
    value,
    onchange,
    disabled = false,
    class: className = '',
  }: {
    epics: Epic[]
    value: string
    onchange: (slug: string) => void
    disabled?: boolean
    class?: string
  } = $props()

  const options = $derived(
    sortEpics(epics)
      .filter((e) => e.status === 'open' || e.slug === value)
      .map((e) => ({ value: e.slug, label: e.status === 'done' ? `${e.name} (done)` : e.name })),
  )
</script>

<OptionSelect label="Epic" {value} {options} {onchange} {disabled} class="max-w-56 {className}" display={options.find((o) => o.value === value)?.label ?? value} />
