import type { RelatedTarget } from '../../modules/catalog/relatedTarget'
import type { InjectionKey } from 'vue'

export const fieldActionContext: InjectionKey<{
  related?: (target: RelatedTarget) => void
  close?: () => void
  dirty: () => boolean
  save: () => Promise<boolean | undefined>
  refresh: () => void
}> = Symbol('field-action-context')
