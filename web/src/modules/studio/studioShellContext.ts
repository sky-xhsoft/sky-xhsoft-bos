import type { InjectionKey, Ref } from 'vue'
import type { Environment, User } from '../../api'

export interface StudioShellContext {
  user: Ref<User | null>
  environment: Ref<Environment | undefined>
  canEnterStudio: Ref<boolean>
  logout: () => Promise<void> | void
  switchToBusiness: () => Promise<void> | void
}

export const studioShellContextKey: InjectionKey<StudioShellContext> =
  Symbol('studio-shell-context')
