// Escape inside an inline editor (anything under [data-editor]) ends that edit,
// not the dialog or panel around it. bits-ui hands its escape callbacks a clone
// of the event with no target, and the editor may be gone by then, so the origin
// is noted in the capture phase, before anything reacts.
let fromEditor = false

window.addEventListener(
  'keydown',
  (event) => {
    if (event.key === 'Escape') fromEditor = !!(event.target as Element | null)?.closest?.('[data-editor]')
  },
  true,
)

/** Pass as onEscapeKeydown to a dialog or sheet that contains editors. */
export function keepOpenForEditor(event: KeyboardEvent) {
  if (fromEditor) event.preventDefault()
}
