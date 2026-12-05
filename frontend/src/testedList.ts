// Testing and sorting a list of nodes (the policy group editor, the node
// picker, the members of a policy group card), as the node picker of Android: by latency (normal → low
// to high → high to low) or by download speed (normal → high to low → low to
// high); nodes without a result go last. The latency of the nodes in all is
// kept up to date from the test events, whatever group they are in.
import { computed, nextTick, onUnmounted, ref, watch, type Ref } from 'vue'
import { api, rt, type LatencyResult, type SortDir } from './api'
import { latencyTest, speedTest, startSpeedTest, testMode } from './state'
import { nextDir, nextDirHighFirst } from './sorting'
import { flip } from './motion/flip'
import { run } from './util'

export type TestSort = 'latency' | 'speed'

/**
 * all: every node the dialog knows (their latency is updated); listEl and
 * rowSelector: the list that animates and scrolls back to the top on a new
 * sort; listed: the nodes a test runs on.
 */
/** What a tested list needs of a node: a node or a policy group member. */
export type Tested = { id: number; latency: number }

export function useTestedList<N extends Tested>(all: Ref<N[]>, listEl: Ref<HTMLElement | undefined>, rowSelector: string, listed: () => N[]) {
  const sortBy = ref<TestSort>('latency')
  const sortDir = ref<SortDir>('')
  const speedOf = (p: N) => speedTest.results.get(p.id)?.speed ?? 0
  function sorted(list: N[]) {
    if (!sortDir.value) return list
    const key = sortBy.value === 'speed' ? speedOf : (p: N) => p.latency
    const ok = list.filter((p) => key(p) > 0).sort((a, b) => (sortDir.value === 'asc' ? key(a) - key(b) : key(b) - key(a)))
    return [...ok, ...list.filter((p) => !(key(p) > 0))]
  }
  const dirFor = (by: TestSort) => (sortBy.value === by ? sortDir.value : '')
  async function cycleSort(by: TestSort) {
    await flip(listEl.value, rowSelector, async () => {
      const d = dirFor(by)
      sortBy.value = by
      sortDir.value = by === 'speed' ? nextDirHighFirst(d) : nextDir(d)
      await nextTick()
    })
    listEl.value?.scrollTo({ top: 0, behavior: 'smooth' })
  }

  // starting: from the click until the test's first event, so the button spins at once
  const starting = ref(false)
  const testing = computed(() => starting.value || !!latencyTest.mode)
  async function testListed() {
    if (testing.value) return run(() => api.stopTest())
    const ids = listed().map((p) => p.id)
    if (!ids.length) return
    starting.value = true
    const stop = watch(() => latencyTest.mode, (m) => m && (starting.value = false))
    await run(() => api.testLatency(ids, testMode(), ''))
    stop()
    starting.value = false
  }
  const speedTesting = computed(() => speedTest.running)
  function testSpeedListed() {
    if (speedTesting.value) return run(() => api.stopTest())
    return startSpeedTest(listed().map((p) => p.id))
  }

  const offLatency = rt.on('latency', (r: LatencyResult) => {
    const p = all.value.find((x) => x.id === r.id)
    if (p && !r.skipped) p.latency = r.latency
  })
  const offCleared = rt.on('results-cleared', (c: { ids: number[]; latency: boolean }) => {
    if (c.latency) for (const p of all.value) if (c.ids.includes(p.id)) p.latency = 0
  })
  onUnmounted(() => {
    offLatency()
    offCleared()
  })

  const resetSort = () => (sortDir.value = '')
  return { sorted, dirFor, cycleSort, resetSort, testing, testListed, speedTesting, testSpeedListed }
}
