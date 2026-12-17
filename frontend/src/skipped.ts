// What an import or a subscription update left out, and why (the core's
// "import-skipped" event and Group.skipped). The message that reports the
// import gets a button that opens the list; a subscription keeps the list
// of its last update, shown as a mark on its row.
import { reactive } from 'vue'

export interface SkipSummary {
  count: number
  /** the reasons, the commonest first */
  reasons: { reason: string; count: number }[]
  /** the entries, the first 200 */
  items: { name: string; reason: string }[]
}

export const skippedDialog = reactive<{ open: boolean; info: SkipSummary | null }>({ open: false, info: null })

export function showSkipped(s: SkipSummary) {
  skippedDialog.info = s
  skippedDialog.open = true
}

// The event comes while the import runs, its message when it is over: what
// arrived in between waits here. Several updates of one action (更新全部订阅)
// are added up. It only waits a short while: an update the core made by
// itself has no message to hang it on.
const WAIT_MS = 15000
let pending: SkipSummary | null = null
let pendingAt = 0

export function noteSkipped(s: SkipSummary | null) {
  if (!s?.count) return
  const now = Date.now()
  if (pending && now - pendingAt < WAIT_MS) {
    const reasons = pending.reasons.map((r) => ({ ...r }))
    for (const r of s.reasons) {
      const have = reasons.find((x) => x.reason === r.reason)
      if (have) have.count += r.count
      else reasons.push({ ...r })
    }
    reasons.sort((a, b) => b.count - a.count)
    pending = { count: pending.count + s.count, reasons, items: [...pending.items, ...s.items].slice(0, 200) }
  } else {
    pending = s
  }
  pendingAt = now
}

/** The list waiting for a message, taken once. */
export function takeSkipped(): SkipSummary | null {
  const s = pending && Date.now() - pendingAt < WAIT_MS ? pending : null
  pending = null
  return s
}
