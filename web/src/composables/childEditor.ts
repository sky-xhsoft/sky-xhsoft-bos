import type { Tab } from '../api'

/** RefByTable.java:119–134: N/null follows isMenuObject; NP/NS override it. */
export function childEditor(relation?: Tab) {
  if (!relation) return { panel: true, popup: true, fallback: false }
  const mode = relation.inline || 'N'
  return {
    panel: mode === 'Y' || mode === 'B',
    popup: mode === 'NP' || (mode === 'N' && relation.is_menu_object === true),
    fallback: mode === 'B',
  }
}
