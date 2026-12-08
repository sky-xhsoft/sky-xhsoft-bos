export interface ActionPreparation {
  save: string
  comments: string
}
export interface ActionPreparationContext {
  dirty: boolean
  save: () => Promise<boolean | undefined>
  askSave: () => Promise<string>
  confirm: () => Promise<boolean>
}
// Saving precedes confirmation. Cancellation and failed persistence stop dispatch.
export async function prepareAction(action: ActionPreparation, context: ActionPreparationContext) {
  if (context.dirty && action.save !== 'none') {
    const choice = action.save === 'ask' ? await context.askSave() : 'save'
    if (choice === 'cancel') return false
    if (choice === 'save' && !(await context.save())) return false
  }
  return !action.comments || (await context.confirm())
}
