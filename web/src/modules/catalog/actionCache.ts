import { api } from '../../api'

// The API owns session/publication invalidation and gives each toolbar its own copy.
export function tableActions<T>(table: string, signal?: AbortSignal): Promise<T[]> {
  return api<T[]>(`/b/actions/${table}`, 'GET', undefined, { signal })
}
