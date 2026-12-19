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

/** Whether the version on offer is one NextBox cannot install by itself (another major version). */
export function manualOnly(): boolean {
  return !!offered() && !!appUpdate.info?.app.manual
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

/** A piece of a note: plain, **bold** or `code`. */
export interface NoteSpan {
  text: string
  bold?: boolean
  code?: boolean
}
/** The notes of a release, in one language: the summary, then each part's items. */
export interface Notes {
  intro: string[]
  parts: { title: string; items: NoteSpan[][] }[]
}

const cjk = /[㐀-鿿]/

/** One language of "English / 中文" or "English · 中文" (as it is when it is not both). */
function pick(text: string, sep: string, zh: boolean): string {
  const halves = text.split(sep)
  if (halves.length !== 2) return text
  const cn = halves.find((h) => cjk.test(h))
  const en = halves.find((h) => !cjk.test(h))
  if (!cn || !en) return text
  return (zh ? cn : en).trim()
}

function spans(text: string): NoteSpan[] {
  const out: NoteSpan[] = []
  for (const m of text.matchAll(/\*\*(.+?)\*\*|`([^`]+)`|([^*`]+|[*`])/g)) {
    if (m[1] !== undefined) out.push({ text: m[1], bold: true })
    else if (m[2] !== undefined) out.push({ text: m[2], code: true })
    else out.push({ text: m[3] })
  }
  return out
}

/**
 * The notes of a release (Markdown) to show, in one language. Two forms are
 * read: an item in English with its Chinese on the next, indented line
 * (2.6.1 and later), and "English · 中文" on one line (before). Headings
 * "English / 中文" give the parts; the summary is the text before the first
 * part. The install and checksum parts are left out.
 */
export function parseNotes(md: string, zh: boolean): Notes {
  const notes: Notes = { intro: [], parts: [] }
  let part: Notes['parts'][number] | null = null
  let item: string[] | null = null // the item being read: its lines
  const close = () => {
    if (!item) return
    // an item and its other language on the next line, or one line of both
    const mine = item.length > 1 ? (item.find((l) => cjk.test(l) === zh) ?? item[0]) : pick(item[0], ' · ', zh)
    if (!part) notes.parts.push((part = { title: '', items: [] }))
    part.items.push(spans(mine))
    item = null
  }
  for (const raw of md.split('\n')) {
    const line = raw.trim()
    if (/^#+\s*(Install|安装|Checksum|校验)/i.test(line)) break
    if (/^#{3,}\s/.test(line)) {
      close()
      notes.parts.push((part = { title: pick(line.replace(/^#+\s*/, ''), ' / ', zh), items: [] }))
    } else if (/^#{1,2}\s/.test(line)) {
      continue // the release's own title
    } else if (line.startsWith('- ') || line.startsWith('• ')) {
      close()
      item = [line.slice(2).trim()]
    } else if (line && item && /^\s/.test(raw)) {
      item.push(line) // the same item in the other language
    } else if (line) {
      close()
      // the summary: one paragraph per language
      if (!part && cjk.test(line) === zh) notes.intro.push(line.replace(/\*\*/g, ''))
    }
  }
  close()
  notes.parts = notes.parts.filter((p) => p.items.length)
  return notes
}
