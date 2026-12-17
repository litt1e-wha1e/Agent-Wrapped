import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setImmediate as flush } from 'node:timers/promises'
import { LiveUpdates, mergeChanges } from '../src/live'
import { byDay, createCalendar, day } from '../src/stats'
import { initial, type Changes, type Fact, type Snapshot } from '../src/types'

const start = +new Date('2025-06-12T12:00:00')
function fact(offset: number, chars = 1): Fact {
  return {
    at: start + offset,
    client: 'Codex',
    thread: 's',
    turn: '1',
    model: 'A',
    kind: 'prompt',
    chars,
    code: 0,
  }
}
const snap = (updated: number, ...events: Fact[]): Snapshot => ({ ...initial, updated, events })

function bridge() {
  let snapshot = snap(1, fact(0))
  const requests: { since: number; send: (value: Changes) => void }[] = []
  let reads = 0
  const updates = new LiveUpdates(
    {
      Changes: (since) => new Promise((send) => requests.push({ since, send })),
      Read: async () => {
        reads++
        return snap(99, fact(2))
      },
    },
    () => snapshot,
    (value) => {
      snapshot = value
    },
    () => assert.fail('unexpected bridge error'),
  )
  return {
    updates,
    requests,
    get snapshot() {
      return snapshot
    },
    get reads() {
      return reads
    },
    replace(value: Snapshot) {
      snapshot = value
    },
  }
}

test('the live snapshot supports append, rewrite, truncation, metadata-only and complete replacement', () => {
  const base = snap(10, fact(0), fact(1))
  const append = mergeChanges(base, { snapshot: snap(11, fact(2)), keep: 2 })
  assert.equal(append.events.length, 3)
  assert.equal(append.events[0], base.events[0])
  const rewrite = mergeChanges(append, { snapshot: snap(12, fact(1, 77)), keep: 1 })
  assert.equal(rewrite.events.length, 2)
  assert.equal(rewrite.events[1].chars, 77)
  const metadata = mergeChanges(rewrite, { snapshot: snap(13), keep: 2 })
  assert.equal(metadata.events, rewrite.events)
  assert.equal(mergeChanges(metadata, { snapshot: snap(12), keep: 0 }), metadata)
  assert.equal(mergeChanges(metadata, { snapshot: snap(14), keep: 1 }).events.length, 1)
  assert.deepEqual(mergeChanges(metadata, { snapshot: snap(14), keep: 0 }), snap(14))
  assert.throws(() => mergeChanges(metadata, { snapshot: snap(15), keep: 3 }), RangeError)
})

test('startup and in-flight signals coalesce to the newest version without polling', async () => {
  const m = bridge()
  m.updates.signal(2)
  m.updates.signal(3)
  assert.equal(m.requests.length, 0)
  m.updates.release()
  m.updates.signal(4)
  m.updates.signal(6)
  m.updates.signal(5)
  assert.equal(m.requests.length, 1)
  m.requests[0].send({ snapshot: snap(4, fact(1)), keep: 1 })
  await flush()
  assert.equal(m.requests[1].since, 4)
  m.requests[1].send({ snapshot: snap(6, fact(2)), keep: 2 })
  await flush()
  m.updates.signal(5)
  m.updates.signal(6)
  assert.equal(m.requests.length, 2)
  assert.equal(m.snapshot.events.length, 3)
  assert.equal(m.reads, 0)
})

test('a hidden WebView skips pulls, then catches up even when notifications were suspended', async () => {
  const m = bridge()
  m.updates.release()
  m.updates.signal(2)
  m.updates.visibility(false)
  m.requests[0].send({ snapshot: snap(2), keep: 1 })
  await flush()
  assert.equal(m.snapshot.updated, 1)
  for (let i = 3; i <= 50; i++) m.updates.signal(i)
  assert.equal(m.requests.length, 1)
  m.updates.visibility(true)
  assert.equal(m.requests[1].since, 1)
  m.requests[1].send({ snapshot: snap(52, fact(1)), keep: 1 })
  await flush()
  m.updates.visibility(false)
  m.updates.visibility(true)
  assert.equal(m.requests[2].since, 52)
  m.requests[2].send({ snapshot: snap(52), keep: 2 })
  await flush()
  assert.equal(m.snapshot.events.length, 2)
})

test('manual refresh supersedes an outstanding pull and preserves the next update', async () => {
  const m = bridge()
  m.updates.release()
  m.updates.signal(2)
  m.updates.block()
  m.replace(snap(8, fact(1, 9)))
  m.updates.signal(9)
  m.updates.release()
  m.requests[0].send({ snapshot: snap(2, fact(1, 48)), keep: 0 })
  await flush()
  assert.equal(m.snapshot.events[0].chars, 9)
  assert.equal(m.requests[1].since, 8)
  m.requests[1].send({ snapshot: snap(9, fact(2)), keep: 1 })
  await flush()
  assert.deepEqual(m.snapshot, snap(9, fact(1, 9), fact(2)))
})

test('clearing pauses even pending notifications until the next user refresh', async () => {
  const m = bridge()
  m.updates.release()
  m.updates.signal(2)
  m.updates.block()
  m.replace(initial)
  m.updates.release(true)
  m.requests[0].send({ snapshot: snap(2, fact(1)), keep: 1 })
  await flush()
  m.updates.signal(3)
  m.updates.visibility(false)
  m.updates.visibility(true)
  assert.equal(m.requests.length, 1)
  assert.equal(m.snapshot, initial)
  m.updates.block()
  m.replace(snap(4, fact(0)))
  m.updates.signal(5)
  m.updates.release()
  assert.equal(m.requests[1].since, 4)
  m.requests[1].send({ snapshot: snap(5, fact(1)), keep: 1 })
  await flush()
  assert.equal(m.snapshot.updated, 5)
})

test('invalid live prefixes recover from the existing cache only once', async () => {
  const m = bridge()
  m.updates.release()
  m.updates.signal(9)
  m.requests[0].send({ snapshot: snap(9), keep: 999 })
  await flush()
  assert.equal(m.reads, 1)
  assert.equal(m.snapshot.updated, 99)
  assert.equal(m.requests.length, 1)
})

test('calendar reuses stable days but recomputes edits, filters, truncations and appends', () => {
  const calendar = createCalendar()
  const next = 86400000
  const first = [fact(0), fact(1), fact(2), fact(next)]
  const days = calendar(first)
  const appended = [...first, fact(next + 1)]
  const after = calendar(appended)
  assert.equal(after.get(day(start)), days.get(day(start)))
  assert.notEqual(after.get(day(start + next)), days.get(day(start + next)))
  assert.deepEqual(after, byDay(appended))
  for (const row of [[first[0], fact(1, 66), first[2], first[3]], [first[0], first[2]], first, []]) {
    assert.deepEqual(calendar(row), byDay(row))
  }
})
