// Updating NextBox (W5): the release CheckUpdate found is offered once per
// version (W16: no light that stays on); a download is asked for first, and
// warned about when not connected (GitHub may be slow or blocked); once
// downloaded, NextBox restarts into it. UpdateDialog.vue shows each step.
import { reactive } from 'vue'
import { api, rt, type UpdateInfo, type UpdateState, type Updated } from './api'
import { patchSettings, settings, state } from './state'
import { run } from './util'

export type UpdateStep = '' | 'offer' | 'unconnected' | 'downloading' | 'ready' | 'updated'

export const appUpdate = reactive({
  /** the release found, when newer */
  info: null as UpdateInfo | null,
  state: { phase: '' } as UpdateState,
  /** the dialog's step; '' = closed */
  step: '' as UpdateStep,
  updated: null as Updated | null,
  /** versions already shown this session (the title bar pill is quiet for them) */
  seen: new Set<string>(),
})

const SEEN = 'nb-update-seen'
function loadSeen() {
  try {
    for (const v of JSON.parse(localStorage.getItem(SEEN) ?? '[]')) appUpdate.seen.add(v)
  } catch {}
}
function markSeen(v: string) {
  appUpdate.seen.add(v)
  try {
    localStorage.setItem(SEEN, JSON.stringify([...appUpdate.seen].slice(-5)))
  } catch {}
}

/** The newer version on offer ('' when none, or skipped). */
export function offered(): string {
  const v = appUpdate.info?.app.hasUpdate ? appUpdate.info.app.latest : ''
  return v && v !== settings.value?.updateIgnored ? v : ''
}

/** Whether the title bar shows the update pill: a download going or done, or a version not seen yet. */
export function pillShown(): boolean {
  const p = appUpdate.state.phase
  if (p === 'downloading' || p === 'ready') return true
  const v = offered()
  return !!v && !appUpdate.seen.has(v)
}

/** Opens the dialog at the step that fits. */
export function openUpdate() {
  const p = appUpdate.state.phase
  if (p === 'downloading') appUpdate.step = 'downloading'
  else if (p === 'ready') appUpdate.step = 'ready'
  else if (offered()) appUpdate.step = 'offer'
  if (offered()) markSeen(offered())
}

/** Download, after a warning when not connected. */
export function startDownload(evenUnconnected = false) {
  if (!state.app?.running && !evenUnconnected) {
    appUpdate.step = 'unconnected'
    return
  }
  appUpdate.step = 'downloading'
  run(() => api.downloadUpdate())
}

export function skipVersion() {
  const v = offered()
  appUpdate.step = ''
  if (v) patchSettings({ updateIgnored: v })
}

export function initUpdate() {
  loadSeen()
  // the daily check found a version: offer it once
  rt.on('update', (info: UpdateInfo) => {
    appUpdate.info = info
    if (offered() && !appUpdate.seen.has(offered())) openUpdate()
  })
  rt.on('update-state', (s: UpdateState) => {
    const was = appUpdate.state.phase
    appUpdate.state = s
    if (s.phase === 'ready' && was !== 'ready') appUpdate.step = 'ready'
    if (s.phase === 'error' && appUpdate.step === 'downloading') appUpdate.step = 'offer'
    if (s.phase === '' && appUpdate.step === 'downloading') appUpdate.step = ''
  })
  api.getUpdateState().then((s) => (appUpdate.state = s)).catch(() => {})
  // the first start after an update
  api.takeUpdated().then((u) => {
    if (u) {
      appUpdate.updated = u
      appUpdate.step = 'updated'
    }
  }).catch(() => {})
}

/** The notes of a release as lines to show: headings and the install part left out, one language. */
export function noteLines(md: string, zh: boolean): string[] {
  const out: string[] = []
  for (const raw of md.split('\n')) {
    const line = raw.trim()
    if (/^#+\s*(Install|安装|Checksum|校验)/i.test(line)) break
    if (!line.startsWith('- ') && !line.startsWith('• ')) continue
    let text = line.slice(2)
    // "English · 中文" lines of the Windows notes
    const [en, cn] = text.split(' · ')
    if (cn) text = zh ? cn : en
    out.push(text)
  }
  return out.slice(0, 12)
}
