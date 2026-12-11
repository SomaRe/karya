<script lang="ts">
  import { useSidebar } from '$lib/components/ui/sidebar/index.js'
  import { clampWidth, CLOSE_BELOW, MAX, MIN, resetWidth, saveWidth, sidebarWidth } from '$lib/sidebar-width.svelte'
  import { cn } from '$lib/utils'

  // The sidebar's draggable right edge (desktop only). Dragged far enough left
  // it closes the sidebar; while closed, it can be dragged out from the screen's edge.
  const sidebar = useSidebar()

  let drag: { x: number; from: number; before: number } | null = null

  function setOpen(open: boolean) {
    if (sidebar.open !== open) sidebar.setOpen(open)
  }

  function start(event: PointerEvent) {
    if (event.button !== 0) return
    event.preventDefault() // no text selection
    const handle = event.currentTarget as HTMLElement
    handle.setPointerCapture(event.pointerId)
    const shown = handle.closest<HTMLElement>('[data-slot=sidebar-container]')?.offsetWidth ?? sidebarWidth.value
    drag = { x: event.clientX, from: sidebar.open ? shown : 0, before: sidebarWidth.value }
    sidebarWidth.dragging = true
  }

  function move(event: PointerEvent) {
    if (!drag || event.clientX === drag.x) return
    const width = drag.from + event.clientX - drag.x
    if (width < CLOSE_BELOW) return setOpen(false)
    sidebarWidth.value = clampWidth(width)
    setOpen(true)
  }

  function end() {
    if (!drag) return
    // Closed by the drag: opening it again brings back the width it had.
    if (sidebar.open) {
      if (sidebarWidth.value !== drag.before) saveWidth()
    } else {
      sidebarWidth.value = drag.before
    }
    drag = null
    sidebarWidth.dragging = false
  }

  function key(event: KeyboardEvent) {
    const step = { ArrowLeft: -16, ArrowRight: 16 }[event.key]
    if (!step) return
    event.preventDefault()
    sidebarWidth.value = clampWidth(sidebarWidth.value + step)
    saveWidth()
  }

  function reset() {
    resetWidth()
    setOpen(true)
  }
</script>

{#if !sidebar.isMobile}
  <!-- A focusable separator is the ARIA pattern for a resizable pane. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div
    role="separator"
    aria-orientation="vertical"
    aria-label="Resize sidebar"
    aria-valuenow={sidebarWidth.value}
    aria-valuemin={MIN}
    aria-valuemax={MAX}
    tabindex={sidebar.open ? 0 : -1}
    title="Drag to resize, double-click to reset"
    data-sidebar-resizer
    class={cn(
      'absolute inset-y-0 -right-1 z-20 w-2 cursor-col-resize touch-none outline-none',
      'after:absolute after:inset-y-0 after:left-1/2 after:w-0.5 after:-translate-x-1/2 after:transition-colors',
      'hover:after:bg-ring/60 focus-visible:after:bg-ring',
      sidebarWidth.dragging && 'after:bg-ring!',
    )}
    onpointerdown={start}
    onpointermove={move}
    onpointerup={end}
    onpointercancel={end}
    onlostpointercapture={end}
    ondblclick={reset}
    onkeydown={key}
  ></div>
{/if}
