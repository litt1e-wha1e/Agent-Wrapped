import type { Backend, Changes, Snapshot, WatchStatus } from './types'

export const statusLabels: Record<WatchStatus['state'], string> = {
  live: '实时监听',
  waiting: '等待目录',
  fallback: '监听受限',
  manual: '手动刷新',
  interval: '定时刷新',
  paused: '已暂停',
  off: '来源已关闭',
  error: '更新异常',
}

export function mergeChanges(previous: Snapshot, { snapshot, keep }: Changes): Snapshot {
  if (snapshot.updated <= previous.updated) return previous
  if (!Number.isInteger(keep) || keep < 0 || keep > previous.events.length) {
    throw new RangeError('Invalid snapshot prefix')
  }
  const tail = snapshot.events || []
  const events =
    keep === previous.events.length && !tail.length
      ? previous.events
      : keep
        ? previous.events.slice(0, keep).concat(tail)
        : tail
  return { ...snapshot, events }
}

// Notifications carry only the latest version. Keep one request in flight and
// collapse bursts (including changes made while hidden) to the newest version.
export class LiveUpdates {
  private pending = 0
  private generation = 0
  private blocked = true
  private paused = false
  private visible = true
  private fetching = false
  private reconcile = false

  constructor(
    private readonly backend: Pick<Backend, 'Read' | 'Changes'> | undefined,
    private readonly current: () => Snapshot,
    private readonly apply: (value: Snapshot) => void,
    private readonly onError: () => void,
  ) {}

  // User actions supersede any delta currently crossing the desktop bridge.
  block() {
    this.generation++
    this.blocked = true
    if (this.fetching) this.reconcile = true
  }

  release(paused = false) {
    this.paused = paused
    this.blocked = false
    if (paused) {
      this.pending = 0
      this.reconcile = false
    }
    void this.pull()
  }

  signal(updated: number) {
    if ((this.paused && !this.blocked) || !Number.isFinite(updated)) return
    this.pending = Math.max(updated, this.pending)
    void this.pull()
  }

  visibility(visible: boolean) {
    if (this.visible === visible) return
    this.visible = visible
    if (visible) {
      // Some WebViews suspend JS in the tray and discard pending events.
      this.reconcile = true
      void this.pull()
    }
  }

  private async pull() {
    if (!this.backend?.Changes || this.fetching || this.blocked || this.paused || !this.visible) return
    const base = this.current()
    if (!this.reconcile && this.pending <= base.updated) return
    const generation = this.generation
    this.fetching = true
    this.pending = 0
    this.reconcile = false
    const valid = () => this.generation === generation && this.visible && this.current() === base
    try {
      const delta = await this.backend.Changes(base.updated)
      if (!valid()) return
      const next = mergeChanges(base, delta)
      if (next !== base) this.apply(next)
    } catch {
      // One recovery attempt from the cache only, never a source rescan.
      if (!valid()) return
      try {
        const full = await this.backend.Read()
        if (valid() && full.updated > base.updated) this.apply(full)
      } catch {
        if (valid()) this.onError()
      }
    } finally {
      this.fetching = false
      void this.pull()
    }
  }
}
