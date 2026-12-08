// A native label activates Select's internal readonly input after the first click.
// Prevent that second activation while preserving the Select's own click handler.
export function preventSelectLabelActivation(event: MouseEvent) {
  if (event.target instanceof Element && event.target.closest('.arco-select'))
    event.preventDefault()
}
