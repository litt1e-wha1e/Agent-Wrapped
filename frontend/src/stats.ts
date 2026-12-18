import { CLIENTS, type Fact, type Filter, type Metric, type Range } from './types'

export const months = [
  '一月',
  '二月',
  '三月',
  '四月',
  '五月',
  '六月',
  '七月',
  '八月',
  '九月',
  '十月',
  '十一月',
  '十二月',
]
export const weekdays = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']
export const pad = (v: number) => String(v).padStart(2, '0')
export function day(x: Date | number = new Date()) {
  const a = new Date(x)
  return [a.getFullYear(), pad(a.getMonth() + 1), pad(a.getDate())].join('-')
}
export const asDate = (s: string) => new Date(s + 'T12:00:00')
export const weekday = (s: string) => (asDate(s).getDay() + 6) % 7
export function shift(s: string, n: number) {
  const d = asDate(s)
  d.setDate(d.getDate() + n)
  return day(d)
}
export function dates({ from, to }: Range) {
  const result: string[] = []
  for (let d = from; d <= to && result.length < 37000; d = shift(d, 1)) result.push(d)
  return result
}
export const periods: Record<string, string> = {
  today: '今天',
  yesterday: '昨天',
  week: '近 7 天',
  month: '近 30 天',
  thisMonth: '本月',
  year: '今年',
  all: '全部时间',
  custom: '自定义日期',
}
export function periodRange(period: string, today: string, first: string): Range {
  const from =
    (
      {
        today,
        yesterday: shift(today, -1),
        week: shift(today, -6),
        month: shift(today, -29),
        thisMonth: today.slice(0, 7) + '-01',
        year: today.slice(0, 4) + '-01-01',
        thisWeek: shift(today, -weekday(today)),
        all: first || today,
      } as Record<string, string>
    )[period] || today
  return { from, to: period === 'yesterday' ? from : today }
}
export function reportPeriod(mode: string, offset: number, today: string, custom: Range) {
  if (mode === 'custom') return custom
  let point = today
  if (offset > 0) {
    if (mode === 'today') point = shift(today, -offset)
    else if (mode === 'thisWeek') point = shift(periodRange('thisWeek', today, '').from, 6 - offset * 7)
    else if (mode === 'thisMonth') {
      const d = asDate(today)
      point = day(new Date(d.getFullYear(), d.getMonth() - offset + 1, 0, 12))
    } else point = +today.slice(0, 4) - offset + '-12-31'
  }
  return periodRange(mode, point, '')
}
export const rangeText = (r: Range) =>
  r.from === r.to
    ? r.from.replaceAll('-', '.')
    : [
        r.from.replaceAll('-', '.'),
        r.to.slice(r.from.slice(0, 4) === r.to.slice(0, 4) ? 5 : 0).replaceAll('-', '.'),
      ].join(' – ')
export const nf = (n: number) => Math.round(n).toLocaleString('en-US')
export const short = (n: number) =>
  n >= 1e9 ? trim(n / 1e9) + 'B' : n >= 1e6 ? trim(n / 1e6) + 'M' : n >= 1e4 ? trim(n / 1e3) + 'K' : nf(n)
export const trim = (v: number) => String(Number(v.toFixed(1)))
export const percent = (v: number) => trim(v * 100) + '%'
export const ratio = (out: number, input: number) => (input ? trim(out / input) + ' 倍' : '—')
export const timeText = (min: number) =>
  min < 0
    ? '—'
    : min === 0
      ? '0 分钟'
      : min < 1
        ? '< 1 分钟'
        : (min >= 60 ? Math.floor(min / 60) + ' 小时 ' : '') +
          (Math.floor(min % 60) ? Math.floor(min % 60) + ' 分钟' : '')
export function delay(ms: number | null) {
  if (ms === null) return '—'
  if (ms < 100) return '< 0.1 秒'
  if (ms < 60000) return trim(ms / 1000) + ' 秒'
  if (ms >= 3600000) return timeText(ms / 60000)
  const seconds = Math.round(ms / 1000)
  return Math.floor(seconds / 60) + ' 分' + (seconds % 60 ? ' ' + (seconds % 60) + ' 秒' : '钟')
}
export const metrics: Record<Metric, string> = {
  turns: '对话轮次',
  input: '输入字符',
  output: '回复字符',
  tokens: 'Token 消耗',
  minutes: '活跃时长',
  prompts: 'Prompt 条数',
}
export const labels: Record<string, string> = {
  all: '全部客户端',
  desktop: '全部桌面端',
  cli: '全部 CLI',
  ...Object.fromEntries(CLIENTS.map((c) => [c, c.endsWith(' CLI') || c.includes(' · ') ? c : c + ' 桌面端'])),
}
export const fmtModel = (name: string) =>
  name
    .replace(/^gpt-/i, 'GPT-')
    .replace(/^gemini-/i, 'Gemini ')
    .replace(/^claude-/i, 'Claude ')
    .replace(/-(high|xhigh|medium|low)$/i, ' · $1')
export const cleanModel = (f: Fact) => f.model || '未知模型'
export const key = (e: Fact) => e.client.replace(/( CLI| · 未知端)$/, '') + '|' + e.thread
const turnKey = (e: Fact) => key(e) + '|' + e.turn

export function filterFacts(events: Fact[], filter: Filter, range?: Range) {
  const start = range ? +new Date(range.from + 'T00:00:00') : -Infinity
  const end = range ? +new Date(shift(range.to, 1) + 'T00:00:00') : Infinity
  return events.filter((e) => {
    if (e.at < start || e.at >= end) return false
    if (filter === 'cli') return e.client.endsWith(' CLI')
    if (filter === 'desktop') return !e.client.endsWith(' CLI') && !e.client.includes(' · ')
    return filter === 'all' || filter === e.client
  })
}
export function group<T>(arr: T[], by: (x: T) => string) {
  const map = new Map<string, T[]>()
  for (const e of arr) {
    const k = by(e)
    if (!map.has(k)) map.set(k, [])
    map.get(k)!.push(e)
  }
  return map
}
export function unionMS(periods: [number, number][]) {
  let stop = -Infinity,
    total = 0
  for (const [a, b] of periods.sort((u, v) => u[0] - v[0])) {
    total += Math.max(0, b - Math.max(a, stop))
    stop = Math.max(b, stop)
  }
  return total
}
function durations(rows: Map<string, Fact[]>) {
  const intervals: [number, number][] = [],
    spans: [number, number][] = []
  let longest = 0
  for (const r of rows.values()) {
    let start = r[0].at,
      prev = start,
      first = start
    for (const { at } of r.slice(1)) {
      if (day(at) !== day(prev)) {
        spans.push([first, prev])
        first = at
      }
      if (at - prev <= 600000) {
        // Cut at the local date for day-by-day comparability.
        if (day(at) === day(prev)) intervals.push([prev, at])
      } else start = at
      longest = Math.max(longest, at - start)
      prev = at
    }
    spans.push([first, prev])
  }
  return { minutes: unionMS(intervals) / 60000, span: unionMS(spans) / 60000, longest: longest / 60000 }
}
export function totals(events: Fact[]) {
  const all = events.filter((e) => e.kind !== 'usage')
  const sessions = group(all, key)
  const started = new Map<string, number>(),
    replies = new Map<string, number>(),
    asked = new Map<string, number>(),
    used = new Set<string>(),
    last = new Map<string, string>(),
    seen = new Set<string>()
  let prompts = 0,
    input = 0,
    output = 0,
    inCode = 0,
    outCode = 0,
    tokens = 0,
    entries = 0,
    maxPrompt = 0,
    maxReply = 0,
    latencies = 0,
    wait = 0,
    switches = 0,
    night = 0,
    three = 0,
    shortLong = 0,
    maxSession = 0,
    replyBlocks = 0,
    maxBlock = 0
  const hours = Array(24).fill(0) as number[],
    week = Array(7).fill(0) as number[]
  const words: Record<string, number> = {}
  const hist = new Map<string, number>()
  for (const e of events) {
    const t = turnKey(e),
      s = key(e)
    if (e.kind === 'usage') {
      if (e.tokens != null) {
        tokens += e.tokens
        entries++
        used.add(t)
      }
      continue
    }
    if (e.kind === 'prompt') {
      prompts++
      input += e.chars
      inCode += e.code
      maxPrompt = Math.max(e.chars, maxPrompt)
      const h = new Date(e.at).getHours()
      hours[h]++
      week[(new Date(e.at).getDay() + 6) % 7]++
      if (h < 5) night++
      if (h === 3) three++
      if (!started.has(t)) {
        started.set(t, e.at)
        hist.set(s, (hist.get(s) || 0) + 1)
        maxSession = Math.max(maxSession, hist.get(s)!)
        const lastModel = last.get(s)
        if (e.model && lastModel && e.model !== lastModel) switches++
        last.set(s, e.model)
      }
      asked.set(t, (asked.get(t) || 0) + e.chars)
      for (const [w, n] of Object.entries(e.words || {})) words[w] = (words[w] || 0) + n
    } else {
      replyBlocks++
      maxBlock = Math.max(maxBlock, e.chars)
      output += e.chars
      outCode += e.code
      const first = started.get(t)
      if (!seen.has(t) && first !== undefined && e.at > first) {
        latencies++
        wait += e.at - first
      }
      seen.add(t)
      replies.set(t, (replies.get(t) || 0) + e.chars)
    }
  }
  for (const [t, n] of replies) {
    maxReply = Math.max(n, maxReply)
    const a = asked.get(t) || 0
    if (a && a <= 10 && n >= 1000) shortLong++
  }
  let covered = 0,
    answered = 0
  for (const id of started.keys()) {
    if (used.has(id)) covered++
    if (replies.has(id)) answered++
  }
  return {
    prompts,
    turns: started.size,
    sessions: sessions.size,
    replies: replies.size,
    answered,
    input,
    output,
    inCode,
    outCode,
    replyBlocks,
    maxBlock,
    avgBlock: replyBlocks ? output / replyBlocks : 0,
    maxPrompt,
    maxReply,
    avgPrompt: prompts ? input / prompts : 0,
    avgReply: replies.size ? output / replies.size : 0,
    wait: latencies ? wait / latencies : null,
    latencies,
    switches,
    night,
    three,
    shortLong,
    maxSession,
    hours,
    week,
    words,
    tokens,
    known: entries > 0,
    covered,
    ...durations(sessions),
  }
}
export type Summary = ReturnType<typeof totals>
export const format = (s: Summary, m: Metric) =>
  m === 'tokens' && !s.known ? '未知' : m === 'minutes' ? timeText(s.minutes) : nf(s[m])
export function breakdown(rows: Fact[], fn: (e: Fact) => string) {
  return Array.from(group(rows, fn), ([name, a]) => ({ name, ...totals(a) })).sort(
    (a, b) => b.turns - a.turns || b.output - a.output || a.name.localeCompare(b.name),
  )
}
export function byDay(events: Fact[]) {
  const m = new Map<string, Summary>()
  for (const [d, entries] of group(events, (e) => day(e.at))) m.set(d, totals(entries))
  return m
}

// Desktop snapshots are chronological and their unchanged prefix is immutable.
// Reuse completed days without calculating every model and session on each write.
// Check every reference so a client filter or a corrected middle row is safe.
export function createCalendar() {
  const cache = new WeakMap<Fact, { entries: Fact[]; summary: Summary }>()
  return (events: Fact[]) => {
    const days = new Map<string, Summary>()
    for (let start = 0; start < events.length;) {
      const first = events[start]
      const date = day(first.at)
      const next = +new Date(shift(date, 1) + 'T00:00:00')
      let end = start + 1
      while (end < events.length && events[end].at < next) end++
      let saved = cache.get(first)
      if (
        !saved ||
        saved.entries.length !== end - start ||
        !saved.entries.every((e, i) => events[start + i] === e)
      ) {
        const entries = events.slice(start, end)
        saved = { entries, summary: totals(entries) }
        cache.set(first, saved)
      }
      days.set(date, saved.summary)
      start = end
    }
    return days
  }
}
export function streaks(days: Map<string, Summary>, end: string) {
  const list = Array.from(days)
    .filter(([d, t]) => d <= end && t.turns > 0)
    .map(([d]) => d)
    .sort()
  let recent = 0,
    best = 0,
    last = '',
    peak = ''
  for (const d of list) {
    recent = last && shift(last, 1) === d ? recent + 1 : 1
    best = Math.max(recent, best)
    if (!peak || days.get(d)!.turns > days.get(peak)!.turns) peak = d
    last = d
  }
  if (last && last < shift(end, -1)) recent = 0
  return { recent, best, peak, count: list.length }
}
export const empty = totals([])
export function analyze(events: Fact[], range: Range) {
  const summary = totals(events),
    models = breakdown(events, cleanModel),
    clients = breakdown(events, (e) => e.client)
  const days = byDay(events)
  const streak = streaks(days, range.to)
  const top = models.find((m) => m.name !== '未知模型' && m.turns > 0)
  const hour = summary.hours.indexOf(Math.max(...summary.hours))
  const favoriteDay = summary.week.indexOf(Math.max(...summary.week))
  return { events, range, summary, days, streak, models, clients, top, hour, favoriteDay }
}
export type Report = ReturnType<typeof analyze>
export function persona({ summary: s, models, hour }: Report) {
  if (!s.turns) return '等待启程'
  if (s.night / s.prompts >= 0.28) return '月光开发者'
  if (s.switches >= 4 && models.filter((m) => m.name !== '未知模型' && m.turns).length >= 3) return '模型调度师'
  if (s.avgPrompt >= 260) return '细节建筑师'
  if (s.shortLong && s.avgPrompt <= 52) return '极简指挥家'
  if (s.maxSession >= 30) return '深度探索者'
  if (hour < 10 && hour >= 5) return '晨间开拓者'
  return '灵感收集家'
}
export function awards(d: Report) {
  const s = d.summary
  const make = (name: string, value: number, goal: number, what: string, unit: string, color: string) => ({
    name,
    value,
    goal,
    what,
    unit,
    color,
    earned: value >= goal,
  })
  return [
    make('初次见面', s.answered, 1, '完成一次有回复的对话', '轮', '#a995ff'),
    make('十万字作家', s.input, 1e5, '累计输入 10 万个字符', '字', '#55d5b7'),
    make('百万字读者', s.output, 1e6, '累计收到 100 万个字符', '字', '#ffb069'),
    make('夜猫子', s.three, 1, '凌晨 3 点到 4 点发出提问', '次', '#90acff'),
    make('AI 劳模', d.streak.best, 30, '连续 30 天发送提示', '天', '#ff896e'),
    make('Prompt 工程师', s.maxPrompt, 2001, '单条提示超过 2,000 个字符', '字', '#69c6fa'),
    make('极简主义者', s.shortLong, 1, '用 1–10 个字换来千字回复', '次', '#c09bff'),
    make(
      '模型收藏家',
      d.models.filter((m) => m.name !== '未知模型' && m.turns).length,
      5,
      '向 5 个不同的模型提问',
      '个',
      '#50d7ba',
    ),
    make('赛博话痨', d.days.get(d.streak.peak)?.turns || 0, 201, '一天开启超过 200 轮对话', '轮', '#e990ae'),
  ]
}
function exportMetrics(s: Summary) {
  return {
    sessions: s.sessions,
    turns: s.turns,
    prompts: s.prompts,
    replies: s.replies,
    reply_blocks: s.replyBlocks,
    input_chars: s.input,
    output_chars: s.output,
    input_code: s.inCode,
    output_code: s.outCode,
    input_other_chars: s.input - s.inCode,
    output_other_chars: s.output - s.outCode,
    avg_input: s.prompts ? Math.round(s.avgPrompt) : null,
    avg_output: s.replies ? Math.round(s.avgReply) : null,
    first_reply_ms: s.wait === null ? null : Math.round(s.wait),
    active_seconds_est: Math.round(s.minutes * 60),
    span_seconds: Math.round(s.span * 60),
    tokens: s.known ? s.tokens : null,
    turns_with_tokens: s.covered,
  }
}

export function exportSummary(data: Report) {
  return {
    ...exportMetrics(data.summary),
    active_days: data.streak.count,
    longest_streak: data.streak.best,
    model_switches: data.summary.switches,
    measured_first_replies: data.summary.latencies,
    completed_turns: data.summary.answered,
  }
}

export function exportRows(events: Fact[]) {
  const rows = []
  // A conversation, prompt turn or reply can span days or models. Alongside
  // each group's own counts, attribute one credit on its first appearance in
  // this export so spreadsheets can also reproduce the range's global totals.
  const credits = () => ({ sessions_once: 0, turns_once: 0, replies_once: 0, covered_turns_once: 0 })
  const firsts = new Map<string, ReturnType<typeof credits>>()
  const sessions = new Set<string>(),
    turns = new Set<string>(),
    replies = new Set<string>()
  const used = new Set(events.filter((e) => e.kind === 'usage' && e.tokens != null).map(turnKey))
  const cell = (date: string, client: string, model: string) => JSON.stringify([date, client, model])
  for (const e of events) {
    if (e.kind === 'usage') continue
    const id = cell(day(e.at), e.client, cleanModel(e))
    let counts = firsts.get(id)
    if (!counts) {
      counts = credits()
      firsts.set(id, counts)
    }
    const s = key(e),
      t = turnKey(e)
    if (!sessions.has(s)) {
      sessions.add(s)
      counts.sessions_once++
    }
    if (e.kind === 'prompt' && !turns.has(t)) {
      turns.add(t)
      counts.turns_once++
      if (used.has(t)) counts.covered_turns_once++
    }
    if (e.kind === 'reply' && !replies.has(t)) {
      replies.add(t)
      counts.replies_once++
    }
  }
  for (const [date, list] of group(events, (e) => day(e.at))) {
    for (const [client, byClient] of group(list, (e) => e.client)) {
      for (const s of breakdown(byClient, cleanModel)) {
        rows.push({
          date,
          client,
          model: s.name,
          ...exportMetrics(s),
          ...(firsts.get(cell(date, client, s.name)) || credits()),
        })
      }
    }
  }
  return rows
}
export function csv(rows: ReturnType<typeof exportRows>) {
  if (!rows.length) return ''
  const quote = (x: unknown) => {
    const s = String(x ?? '')
    return '"' + (/^[\s]*[=+\-@]/.test(s) ? "'" : '') + s.replaceAll('"', '""') + '"'
  }
  return (
    '\ufeff' +
    [Object.keys(rows[0]).join(','), ...rows.map((r) => Object.values(r).map(quote).join(','))].join('\r\n') +
    '\r\n'
  )
}
