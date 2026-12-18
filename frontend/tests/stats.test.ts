import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  analyze,
  awards,
  byDay,
  csv,
  dates,
  exportRows,
  exportSummary,
  filterFacts,
  periodRange,
  reportPeriod,
  persona,
  shift,
  streaks,
  totals,
  unionMS,
} from '../src/stats'
import { type Fact } from '../src/types'

const d0 = '2026-02-28',
  t0 = +new Date(d0 + 'T03:02:00')
function fact(offset: number, extras: Partial<Fact> = {}): Fact {
  return {
    at: t0 + offset * 1000,
    client: 'Codex',
    model: 'A',
    turn: '1',
    thread: 's',
    kind: 'prompt',
    chars: 5,
    code: 0,
    ...extras,
  }
}
const sample = [
  fact(0, { words: { 继续: 2 } }),
  fact(3, { chars: 2 }),
  fact(4, { kind: 'usage', chars: 0, tokens: 990 }),
  fact(6, { kind: 'reply', chars: 32 }),
  fact(7, { kind: 'reply', chars: 1000, code: 820 }),
  fact(80, { turn: '2', model: 'B' }),
  fact(100, { turn: '2', model: 'B', kind: 'reply', chars: 8 }),
  fact(130, { turn: '2', model: 'B', client: 'Antigravity', chars: 2 }),
]
test('desktop and CLI filters keep uncertain sources separate and share a resumed thread', () => {
  const events: Fact[] = [
    fact(0, { client: 'Claude Code' }),
    fact(1, { client: 'Claude Code CLI', turn: '2' }),
    fact(2, { client: 'Antigravity CLI' }),
    fact(3, { client: 'Codex CLI' }),
    fact(4, { client: 'Codex · 未知端', thread: 'legacy' }),
  ]
  assert.equal(totals(events).sessions, 4)
  assert.equal(totals(events).turns, 5)
  assert.equal(filterFacts(events, 'desktop').length, 1)
  assert.equal(filterFacts(events, 'cli').length, 3)
  assert.equal(filterFacts(events, 'Codex · 未知端').length, 1)
  assert.equal(filterFacts(events, 'Claude Code CLI').length, 1)
  assert.equal(exportRows(events).reduce((n, row) => n + row.sessions_once, 0), 4)
  assert.equal(exportRows(events).length, 5)
})

test('two prompts can belong to one turn, partial replies merge, sessions span different clients', () => {
  const r = totals(sample)
  assert.equal(r.sessions, 2)
  assert.equal(r.prompts, 4)
  assert.equal(r.turns, 3)
  assert.equal(r.answered, 2)
  assert.equal(r.input, 14)
  assert.equal(r.output, 1040)
  assert.equal(r.outCode, 820)
  assert.equal(r.avgPrompt, 3.5)
  assert.equal(r.avgReply, 520)
  assert.equal(r.maxReply, 1032)
  assert.equal(r.replyBlocks, 3)
  assert.equal(r.maxBlock, 1000)
  assert.equal(r.avgBlock, 1040 / 3)
  assert.equal(r.shortLong, 1)
  assert.equal(r.switches, 1)
  assert.equal(r.wait, 13000)
  assert.equal(r.three, 4)
  assert.equal(r.words['继续'], 2)
  assert.equal(r.tokens, 990)
  assert.equal(r.covered, 1)
  assert.equal(r.maxSession, 2)
})
test('no reported usage differs from reported zero', () => {
  assert.equal(totals([fact(0)]).known, false)
  assert.equal(totals([fact(0, { kind: 'usage', tokens: 0 })]).known, true)
  assert.equal(totals([fact(0, { kind: 'reply' })]).wait, null)
})
test('disjoint activity intervals and concurrent sessions do not inflate totals', () => {
  assert.equal(
    unionMS([
      [0, 30],
      [10, 40],
      [40, 50],
      [100, 130],
    ]),
    80,
  )
  const r = totals([fact(0), fact(60, { thread: 'b' }), fact(240), fact(300, { thread: 'b' }), fact(3600)])
  assert.equal(r.span, 60)
  assert.equal(r.minutes, 5)
  assert.equal(r.longest, 4)
})
test('date filters use local calendar boundaries and inclusive end', () => {
  assert.equal(shift('2024-02-28', 1), '2024-02-29')
  assert.equal(shift(d0, 1), '2026-03-01')
  const dates0 = periodRange('week', '2026-03-01', '')
  assert.equal(dates(dates0).length, 7)
  assert.equal(periodRange('thisMonth', '2026-12-10', '').from, '2026-12-01')
  assert.equal(periodRange('thisWeek', '2026-12-10', '').from, '2026-12-07')
  assert.equal(periodRange('year', '2026-12-10', '').from, '2026-01-01')
  assert.equal(periodRange('yesterday', '2026-01-01', '').from, '2025-12-31')
  assert.equal(filterFacts(sample, 'Codex', dates0).length, 7)
  assert.equal(filterFacts(sample, 'Antigravity', dates0).length, 1)
  const last = +new Date(d0 + 'T23:59:59.999')
  assert.equal(
    filterFacts([fact(0, { at: last }), fact(0, { at: last + 1 })], 'all', { from: d0, to: d0 }).length,
    1,
  )
})
test('streaks, achievements, and empty state', () => {
  const rows = Array.from({ length: 31 }, (_, i) =>
    fact(0, { at: +new Date(shift(d0, i) + 'T12:00:00'), turn: String(i) }),
  )
  const r = analyze(rows, { from: d0, to: shift(d0, 30) })
  assert.equal(streaks(r.days, shift(d0, 31)).recent, 31)
  assert.equal(streaks(r.days, shift(d0, 32)).recent, 0)
  assert.equal(awards(r).find((a) => a.name === 'AI 劳模')?.earned, true)
  const z = analyze([], { from: d0, to: d0 })
  assert.equal(awards(z).filter((a) => a.earned).length, 0)
  assert.equal(persona(z), '等待启程')
  assert.equal(byDay([]).size, 0)
})
test('model-day export is aggregate only, spreadsheet text escaped', () => {
  const rows = exportRows(sample)
  assert.equal(rows.length, 3)
  assert.equal(
    rows.reduce((n, r) => n + r.input_chars, 0),
    14,
  )
  assert.ok(!('thread' in rows[0]) && !('words' in rows[0]))
  assert.ok(csv(rows).startsWith('\ufeffdate,client,model,'))
  assert.ok(csv([{ ...rows[0], model: '=1+2' }]).includes("'=1+2"))
})
test('midnight continuation, model change and late token accounting remain additive in exports', () => {
  const events = [
    fact(0),
    fact(1, { kind: 'reply' }),
    fact(86400),
    fact(86401, { kind: 'reply', model: 'B' }),
    fact(86405, { kind: 'usage', tokens: 73, model: 'B' }),
  ]
  const data = analyze(events, { from: d0, to: shift(d0, 1) })
  const summary = exportSummary(data)
  const rows = exportRows(events)
  assert.equal(
    rows.reduce((n, r) => n + r.turns, 0),
    2,
  )
  assert.equal(
    rows.reduce((n, r) => n + r.sessions_once, 0),
    summary.sessions,
  )
  assert.equal(
    rows.reduce((n, r) => n + r.turns_once, 0),
    1,
  )
  assert.equal(
    rows.reduce((n, r) => n + r.replies_once, 0),
    summary.replies,
  )
  assert.equal(
    rows.reduce((n, r) => n + r.covered_turns_once, 0),
    1,
  )
  assert.equal(summary.turns_with_tokens, 1)
  assert.equal(summary.tokens, 73)
  assert.ok(!('words' in summary))
})

test('monthly and weekly reports cross leap days and year boundaries', () => {
  const custom = { from: d0, to: d0 }
  assert.deepEqual(reportPeriod('thisMonth', 1, '2024-03-28', custom), { from: '2024-02-01', to: '2024-02-29' })
  assert.deepEqual(reportPeriod('thisWeek', 1, '2026-01-07', custom), { from: '2025-12-29', to: '2026-01-04' })
  assert.deepEqual(reportPeriod('year', 1, '2026-01-07', custom), { from: '2025-01-01', to: '2025-12-31' })
  assert.deepEqual(reportPeriod('custom', 0, '2026-01-07', custom), custom)
})

test('unknown model breaks the switch sequence and is never the favorite', () => {
  const items = ['', 'A', '', 'B', '', 'B', 'C'].map((model, i) => fact(i, { model, turn: String(i) }))
  const r = analyze(items, { from: d0, to: d0 })
  assert.equal(r.summary.switches, 1)
  assert.equal(r.top?.name, 'B')
  assert.equal(r.top?.turns, 2)
  assert.equal(r.models[0].turns, 3)
  assert.equal(persona(r), '月光开发者')
})

test('strict badge thresholds and reply segments', () => {
  function check(n: number, prompt: number) {
    const rows = Array.from({ length: n }, (_, i) => fact(i, { turn: 't' + i, chars: i ? 5 : prompt }))
    return awards(analyze(rows, { from: d0, to: d0 }))
      .filter((x) => x.earned)
      .map((x) => x.name)
  }
  const below = check(200, 2000),
    above = check(201, 2001)
  for (const label of ['Prompt 工程师', '赛博话痨']) {
    assert.ok(!below.includes(label))
    assert.ok(above.includes(label))
  }
})
