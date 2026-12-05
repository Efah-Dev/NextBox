// Sorting the nodes of a group: by a key, from low to high or from high to
// low, or the normal order (the subscription's). The sort is kept on the
// group (store.SortGroup), so the list header, the sort button and the tray
// all show the same order.
//
// The sort button (W9): with no sort chosen a click opens the menu; once a
// key is chosen the button keeps it and a click flips the direction, and the
// menu (right click) changes the key, or turns the sort off by picking the
// chosen key again.
import { t } from './i18n'
import { api, type Group, type SortDir, type SortKey } from './api'
import { run, type MenuItem } from './util'

export const sortKeys: { key: SortKey; label: () => string }[] = [
  { key: 'name', label: () => t('名称') },
  { key: 'type', label: () => t('协议') },
  { key: 'latency', label: () => t('延迟') },
  { key: 'region', label: () => t('地区') },
  { key: 'speed', label: () => t('下载速度') },
]

/** The direction a key is sorted in now ("" when the group is not sorted by it). */
export const dirOf = (g: Group | undefined, key: SortKey): SortDir => (g?.sortBy === key ? (g.sortDir ?? '') : '')

/** The key the group is sorted by, if any. */
export const activeKey = (g: Group | undefined) => (g?.sortDir ? sortKeys.find((k) => k.key === g.sortBy) : undefined)

/** Where a key starts: download speed from high to low, the others from low to high. */
export const firstDir = (key: SortKey): SortDir => (key === 'speed' ? 'desc' : 'asc')

/** Normal → low to high → high to low → normal (the policy editor's columns). */
export const nextDir = (d: SortDir): SortDir => (d === '' ? 'asc' : d === 'asc' ? 'desc' : '')

/** For a measure where higher is better (download speed): normal → high to low → low to high → normal. */
export const nextDirHighFirst = (d: SortDir): SortDir => (d === '' ? 'desc' : d === 'desc' ? 'asc' : '')

export const sortIcon = (d: SortDir) => (d === 'asc' ? 'sort-asc' : d === 'desc' ? 'sort-desc' : 'sort')

export const dirLabel = (d: SortDir) => (d === 'asc' ? t('从低到高') : d === 'desc' ? t('从高到低') : t('正常顺序'))

/** Chooses a key; choosing the key in use turns the sort off. */
export function chooseSort(g: Group | undefined, key: SortKey) {
  if (!g) return
  const off = g.sortBy === key && !!g.sortDir
  return run(() => api.sortGroup(g.id, off ? '' : key, off ? '' : firstDir(key)))
}

/** Flips the direction of the key in use. */
export function flipSort(g: Group | undefined) {
  if (!g?.sortDir || !g.sortBy) return
  return run(() => api.sortGroup(g.id, g.sortBy!, g.sortDir === 'asc' ? 'desc' : 'asc'))
}

/** A click on a column of the list header: choose the key, or flip it when it is the one in use. */
export function headerSort(g: Group | undefined, key: SortKey) {
  if (g?.sortBy === key && g.sortDir) return flipSort(g)
  return chooseSort(g, key)
}

/** The sort menu: the keys, the one in use ticked. */
export function sortMenu(g: Group | undefined): MenuItem[] {
  return sortKeys.map((k) => {
    const on = g?.sortBy === k.key && !!g.sortDir
    return {
      label: k.label(),
      icon: on ? 'check' : sortIcon(''),
      hint: on ? t('再点一次关闭排序') : undefined,
      action: () => chooseSort(g, k.key),
    }
  })
}
