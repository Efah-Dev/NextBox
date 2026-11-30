// Sorting the nodes of a group: by a key, from low to high, from high to low,
// or back to the normal order (the subscription's). The sort is kept on the
// group (store.SortGroup), so the list header, the grid's sort menu and the
// tray all show the same order.
import { t } from './i18n'
import { api, type Group, type SortDir, type SortKey } from './api'
import { run } from './util'

export const sortKeys: { key: SortKey; label: () => string }[] = [
  { key: 'name', label: () => t('名称') },
  { key: 'type', label: () => t('协议') },
  { key: 'server', label: () => t('服务器') },
  { key: 'latency', label: () => t('延迟') },
]

/** The direction a key is sorted in now ("" when the group is not sorted by it). */
export const dirOf = (g: Group | undefined, key: SortKey): SortDir => (g?.sortBy === key ? (g.sortDir ?? '') : '')

/** Normal → low to high → high to low → normal. */
export const nextDir = (d: SortDir): SortDir => (d === '' ? 'asc' : d === 'asc' ? 'desc' : '')

/** For a measure where higher is better (download speed): normal → high to low → low to high → normal. */
export const nextDirHighFirst = (d: SortDir): SortDir => (d === '' ? 'desc' : d === 'desc' ? 'asc' : '')

export const sortIcon = (d: SortDir) => (d === 'asc' ? 'sort-asc' : d === 'desc' ? 'sort-desc' : 'sort')

export const dirLabel = (d: SortDir) => (d === 'asc' ? t('从低到高') : d === 'desc' ? t('从高到低') : t('正常顺序'))

/** One click on a key's sort control. */
export function cycleSort(g: Group | undefined, key: SortKey) {
  if (!g) return
  return run(() => api.sortGroup(g.id, key, nextDir(dirOf(g, key))))
}
