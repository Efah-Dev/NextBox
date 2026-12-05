// The unlock check (B9): which streaming and AI services a node can use. It
// runs like the other tests (one at a time, in the background); results are
// saved on the nodes and shown in UnlockDialog.vue and on the home page.
import { reactive } from 'vue'
import { api, rt, type Profile, type UnlockResult } from './api'
import { t } from './i18n'
import { state, type TestBegin } from './state'
import { run } from './util'

export const unlockTest = reactive({
  running: false,
  total: 0,
  done: 0,
  current: 0,
  names: new Map<number, string>(),
  group: '',
})

/** The node whose results the dialog shows (0: closed). */
export const unlockDialog = reactive({ node: 0 })

/** Service names by ID (from NextBox, in its order). */
export const unlockServices = reactive({ list: [] as { id: string; name: string }[] })

export function checkUnlock(ids: number[], show = 0) {
  if (show) unlockDialog.node = show
  return run(() => api.checkUnlock(ids))
}

/** What a result says, as a short chip text and its kind (y / p / n / f). */
export function unlockText(r: UnlockResult): { text: string; kind: string } {
  const region = r.region ? ' · ' + r.region : ''
  switch (r.status) {
    case 'yes':
      return { text: t('可用') + region, kind: 'y' }
    case 'partial':
      return { text: (r.note === 'originals' ? t('仅自制剧') : t('部分可用')) + region, kind: 'p' }
    case 'no':
      return { text: t('不可用'), kind: 'n' }
  }
  return { text: t('检测失败'), kind: 'f' }
}

export const serviceName = (id: string) => unlockServices.list.find((s) => s.id === id)?.name ?? id

export function initUnlock() {
  api.unlockServices().then((l) => (unlockServices.list = l)).catch(() => {})
  rt.on('unlock-begin', (b: TestBegin) => {
    Object.assign(unlockTest, { running: true, total: b.ids.length, done: 0, current: 0, group: b.group ?? '' })
    unlockTest.names = new Map(Object.entries(b.names ?? {}).map(([k, v]) => [Number(k), v]))
  })
  rt.on('unlock-start', (id: number) => (unlockTest.current = id))
  rt.on('unlock', (r: { id: number; results?: UnlockResult[]; error?: string; at: number }) => {
    unlockTest.done++
    const p: Profile | undefined = state.profiles.find((x) => x.id === r.id)
    if (p && r.results) Object.assign(p, { unlock: r.results, unlockAt: r.at })
  })
  rt.on('unlock-done', () => Object.assign(unlockTest, { running: false, current: 0 }))
}
