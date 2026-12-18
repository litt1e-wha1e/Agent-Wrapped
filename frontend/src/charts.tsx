import { ChevronRight } from 'lucide-react'
import { useId, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { Dot, Empty, Floating, Menu, palette, Panel, Seg } from './components'
import { plainKey } from './platform'
import {
  asDate,
  cleanModel,
  dates,
  day,
  empty,
  fmtModel,
  format,
  group,
  metrics,
  nf,
  pad,
  percent,
  shift,
  short,
  totals,
  weekday,
  weekdays,
  type Report,
} from './stats'
import type { Fact, Metric, Range } from './types'

type Points = { key: string; label: string; values: number[] }[]
const linearTicks = (max: number) => {
  const base = Math.pow(10, Math.floor(Math.log10(Math.max(1, max / 4))))
  const step =
    [1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].map((x) => x * base).find((x) => Number.isInteger(x) && x * 4 >= max) ||
    base * 10
  return Array.from({ length: 5 }, (_, i) => step * i)
}
function series(data: { x: number; y: number }[]) {
  if (data.length === 0) return ''
  let d = 'M' + data[0].x + ',' + data[0].y
  // Shape-preserving cubic interpolation avoids invented peaks and negative values.
  const slope = (i: number) => {
    if (i < 1 || i >= data.length - 1) return 0
    const a = data[i].y - data[i - 1].y,
      b = data[i + 1].y - data[i].y
    return a * b <= 0 ? 0 : (2 * a * b) / (a + b)
  }
  for (let i = 1; i < data.length; i++) {
    const p = data[i - 1],
      q = data[i],
      step = (q.x - p.x) / 3
    d +=
      ' C' +
      (p.x + step) +
      ',' +
      (p.y + slope(i - 1) / 3) +
      ' ' +
      (q.x - step) +
      ',' +
      (q.y - slope(i) / 3) +
      ' ' +
      q.x +
      ',' +
      q.y
  }
  return d
}
export function Chart({ points, names }: { points: Points; names: string[] }) {
  const uuid = 'g' + useId().replaceAll(/[^a-zA-Z0-9]/g, '')
  const [index, setIndex] = useState<number | null>(null)
  const r = useRef<HTMLDivElement>(null)
  const n = points.length,
    width = 640,
    height = 155,
    x = (i: number) => (n === 1 ? 320 : (i * width) / (n - 1))
  const [solo, setSolo] = useState<number | null>(null)
  const chosen = (i: number) => solo === null || solo === i
  const ticks = linearTicks(points.reduce((acc, p) => Math.max(...p.values.filter((_, j) => chosen(j)), acc), 0))
  const y = (v: number) => height * (1 - v / ticks[4])
  const pos = index === null ? null : Math.min(index, n - 1)
  const rect = r.current?.getBoundingClientRect()
  const tickStep = Math.max(1, Math.ceil((n - 1) / 6))
  return (
    <div className="chartOuter">
      <div className="legend">
        {names.map((l, i) => (
          <button
            type="button"
            key={l}
            disabled={names.length === 1}
            aria-pressed={chosen(i)}
            title={names.length === 1 ? l : solo === i ? '显示全部序列' : '只看 ' + l}
            onClick={() => setSolo(i === solo ? null : i)}
          >
            <Dot color={palette[i]} />
            {l}
          </button>
        ))}
      </div>
      <div className="chartGrid">
        {ticks.map((t, i) => (
          <span key={i} className="yLabel" style={{ bottom: i * 25 + '%' }}>
            {short(t)}
          </span>
        ))}
        <div
          ref={r}
          className="plot"
          tabIndex={0}
          aria-label={names.join('、') + '，按左右键浏览具体数值'}
          onPointerMove={(e) => {
            const b = e.currentTarget.getBoundingClientRect()
            setIndex(Math.round(Math.min(1, Math.max(0, (e.clientX - b.left) / b.width)) * (n - 1)))
          }}
          onPointerLeave={() => setIndex(null)}
          onFocus={() => setIndex(n - 1)}
          onBlur={() => setIndex(null)}
          onKeyDown={(e) => {
            if (!plainKey(e)) return
            if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
              e.preventDefault()
              setIndex(Math.min(n - 1, Math.max(0, (pos ?? 0) + (e.key === 'ArrowLeft' ? -1 : 1))))
            }
            if (e.key === 'Escape') setIndex(null)
          }}
        >
          <svg className="lines" viewBox={'0 0 ' + width + ' ' + height} preserveAspectRatio="none" aria-hidden>
            {ticks.map((t, i) => (
              <line
                key={i}
                x1="0"
                x2={width}
                y1={y(t)}
                y2={y(t)}
                stroke="var(--grid)"
                strokeDasharray={i ? '4 5' : ''}
                vectorEffect="non-scaling-stroke"
              />
            ))}
            {names.map((_, j) => {
              if (!chosen(j)) return null
              const d = series(points.map((p, i) => ({ x: x(i), y: y(p.values[j]) })))
              return (
                <g key={j}>
                  <defs>
                    <linearGradient id={uuid + j} x2="0" y2="1">
                      <stop stopColor={palette[j]} stopOpacity=".24" />
                      <stop offset="1" stopColor={palette[j]} stopOpacity=".01" />
                    </linearGradient>
                  </defs>
                  <path
                    d={d + ' L' + width + ',' + height + ' L0,' + height + ' Z'}
                    fill={'url(#' + uuid + j + ')'}
                  />
                  <path
                    d={d}
                    fill="none"
                    stroke={palette[j]}
                    strokeWidth="2.45"
                    strokeLinejoin="round"
                    strokeLinecap="round"
                    vectorEffect="non-scaling-stroke"
                  />
                </g>
              )
            })}
          </svg>
          {points.map(
            (p, i) =>
              (i === n - 1 || (i % tickStep === 0 && n - 1 - i > tickStep * 0.6)) && (
                <span key={p.key} className="xLabel" style={{ left: (x(i) / width) * 100 + '%' }}>
                  {p.label}
                </span>
              ),
          )}
          {points.map(
            (p, i) =>
              (n <= 10 || pos === i) &&
              p.values.map(
                (v, j) =>
                  chosen(j) && (
                    <i
                      key={p.key + j}
                      className={'point ' + (i === pos ? 'hover' : '')}
                      style={{
                        left: (x(i) / width) * 100 + '%',
                        top: (y(v) / height) * 100 + '%',
                        background: palette[j],
                      }}
                    />
                  ),
              ),
          )}
          {pos !== null && rect && points[pos] && (
            <>
              <span className="ruler" style={{ left: (x(pos) / width) * 100 + '%' }} />
              <Floating x={rect.left + (rect.width * x(pos)) / width} y={rect.top + rect.height * 0.36}>
                <b>{points[pos].key}</b>
                {names.map(
                  (l, i) =>
                    chosen(i) && (
                      <div className="tipRow" key={l}>
                        <Dot color={palette[i]} />
                        {l}
                        <strong>{nf(points[pos].values[i])}</strong>
                      </div>
                    ),
                )}
              </Floating>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
export function buckets(events: Fact[], range: Range, read: (list: Fact[]) => number[]): Points {
  const days = dates(range)
  const hourly = days.length === 1,
    monthly = days.length > 90
  const key = (e: Fact) => (hourly ? pad(new Date(e.at).getHours()) + ':00' : day(e.at).slice(0, monthly ? 7 : 10))
  const map = group(events, key)
  const keys = hourly
    ? Array.from({ length: 24 }, (_, h) => pad(h) + ':00')
    : Array.from(new Set(days.map((d) => d.slice(0, monthly ? 7 : 10))))
  return keys.map((k) => ({
    key: k,
    label: hourly ? k.slice(0, 2) + '时' : monthly ? k.slice(2).replace('-', '/') : k.slice(5).replace('-', '/'),
    values: read(map.get(k) || []),
  }))
}
export function Trend({ data, models = false }: { data: Report; models?: boolean }) {
  const [mode, setMode] = useState('chars')
  const [model, setModel] = useState('')
  const available = data.models.filter((m) => m.turns)
  const pick = available.some((m) => m.name === model) ? model : ''
  const names = models
    ? pick
      ? [pick]
      : available.slice(0, 3).map((m) => m.name)
    : mode === 'chars'
      ? ['AI 回复', '我的输入']
      : ['对话轮次', 'Prompt 条数']
  const points = useMemo(
    () =>
      buckets(data.events, data.range, (rows) => {
        if (models) return names.map((name) => totals(rows.filter((e) => cleanModel(e) === name)).turns)
        const s = totals(rows)
        return mode === 'chars' ? [s.output, s.input] : [s.turns, s.prompts]
      }),
    [data, models, mode, pick],
  )
  return (
    <Panel
      title={models ? '模型使用趋势' : '对话趋势'}
      extra="trend"
      help={
        models
          ? '每个点代表该模型的提问轮次。可选择任一模型，或点击图例切换显示。'
          : '点击图例单独查看一条曲线，再点一次恢复。单日按小时，超过 90 天按月，其他按日。'
      }
      action={
        models ? (
          <Menu
            compact
            title="趋势模型"
            label={pick ? fmtModel(pick) : '轮次前 3 名'}
            items={[
              { value: '', label: '轮次前 3 名' },
              ...available.map((m) => ({ value: m.name, label: fmtModel(m.name) })),
            ]}
            value={pick}
            change={setModel}
          />
        ) : (
          <Seg label="趋势指标" options={{ chars: '字符数', turns: '对话数' }} value={mode} onChange={setMode} />
        )
      }
    >
      {data.events.length > 0 && names.length ? (
        <Chart key={names.join('|')} points={points} names={names.map(fmtModel)} />
      ) : (
        <Empty>这段时间暂无可见对话</Empty>
      )}
    </Panel>
  )
}
export function Share({ data, more }: { data: Report; more: () => void }) {
  const [over, select] = useState(-1)
  const n = data.summary.turns
  const list = data.models.filter((m) => m.turns > 0).map((m) => ({ name: m.name, n: m.turns }))
  const parts =
    list.length > 4
      ? [...list.slice(0, 3), { name: '其他模型', n: list.slice(3).reduce((a, b) => a + b.n, 0) }]
      : list
  let offset = 0
  return (
    <Panel
      title="模型分布"
      extra="share"
      action={
        <button className="textBtn" onClick={more}>
          全部模型
          <ChevronRight size={14} />
        </button>
      }
    >
      {!n ? (
        <Empty>暂无使用记录</Empty>
      ) : (
        <div className="shareIn">
          <div className="donut">
            <svg viewBox="0 0 116 116" aria-hidden>
              {parts.map((p, i) => {
                const start = offset,
                  portion = (p.n / n) * 100
                offset += portion
                const gap = parts.length > 1 ? Math.min(portion * 0.24, 1.5) : 0
                return (
                  <circle
                    onMouseOver={() => select(i)}
                    onMouseLeave={() => select(-1)}
                    key={i}
                    cx="58"
                    cy="58"
                    r="49"
                    strokeWidth={i === over ? 16 : 13}
                    stroke={palette[i]}
                    pathLength={100}
                    strokeDasharray={portion - gap + ' ' + (100 - portion + gap)}
                    strokeDashoffset={-start - gap / 2}
                    fill="none"
                    opacity={over === -1 || over === i ? 1 : 0.45}
                    transform="rotate(-90 58 58)"
                  />
                )
              })}
            </svg>
            <div>
              <b className="num">
                {over >= 0 && parts[over] ? nf(parts[over].n) : list.filter((x) => x.name !== '未知模型').length}
              </b>
              <span>{over >= 0 ? '对话轮次' : '已识别模型'}</span>
            </div>
          </div>
          <div className="modelLegend">
            {parts.map((p, i) => (
              <div
                key={p.name}
                className="modelRow"
                tabIndex={0}
                title={p.name + ' · ' + nf(p.n) + ' 轮'}
                onMouseEnter={() => select(i)}
                onMouseLeave={() => select(-1)}
                onFocus={() => select(i)}
                onBlur={() => select(-1)}
              >
                <Dot color={palette[i]} />
                <span>{fmtModel(p.name)}</span>
                <b>{percent(p.n / n)}</b>
              </div>
            ))}
          </div>
        </div>
      )}
    </Panel>
  )
}

export function Heatmap({
  days: map,
  today,
  choose,
  selected,
  yearControl = false,
}: {
  days: Report['days']
  today: string
  choose: (day: string) => void
  selected?: string
  yearControl?: boolean
}) {
  const [metric, change] = useState<Metric>('turns')
  const [year, setYear] = useState('rolling')
  const [focus, setFocus] = useState<{ date: string; x: number; y: number } | null>(null)
  const table = useRef<HTMLDivElement>(null)
  const from = year === 'rolling' ? shift(today, -364) : year + '-01-01',
    to = year === 'rolling' ? today : year + '-12-31'
  const a = shift(from, -weekday(from)),
    b = shift(to, 6 - weekday(to))
  const list = dates({ from: a, to: b })
  const years = Array.from(new Set([today.slice(0, 4), ...Array.from(map.keys(), (k) => k.slice(0, 4))]))
    .sort()
    .reverse()
  const inside = (d: string) => d >= from && d <= to && d <= today
  const values = list
    .filter(inside)
    .map((d) => map.get(d)?.[metric] || 0)
    .filter(Boolean)
    .sort((a, b) => a - b)
  const max = values[Math.floor(values.length * 0.96)] || 1
  const lev = (n: number) => (n <= 0 ? 0 : Math.min(4, Math.max(1, Math.ceil(Math.sqrt(n / max) * 4))))
  const show = (el: HTMLElement, date: string) => {
    const r = el.getBoundingClientRect()
    setFocus({ date, x: r.left + r.width / 2, y: r.top })
  }
  const keypress = (e: KeyboardEvent<HTMLButtonElement>, i: number) => {
    if (!plainKey(e)) return
    const step = ({ ArrowLeft: -7, ArrowRight: 7, ArrowUp: -1, ArrowDown: 1 } as Record<string, number>)[e.key]
    if (step) {
      e.preventDefault()
      table.current?.querySelectorAll('button')[i + step]?.focus()
    }
    if (e.key === 'Escape') setFocus(null)
  }
  const describe = (d: string) => (!map.has(d) ? '无记录' : format(map.get(d)!, metric))
  const focusDay = focus && map.get(focus.date)
  return (
    <Panel
      extra="heat"
      title={yearControl ? '活跃日历' : '年度热力图'}
      help="按本地自然日统计。颜色深浅按当前日历第 96 百分位缩放，点击日期可查看当日详情。"
      action={
        <div className="flex">
          {yearControl && (
            <Menu
              compact
              label={year === 'rolling' ? '过去 365 天' : year + ' 年'}
              items={[
                { value: 'rolling', label: '过去 365 天' },
                ...years.map((v) => ({ value: v, label: v + ' 年' })),
              ]}
              value={year}
              change={setYear}
            />
          )}
          <Menu
            title="热力图指标"
            compact
            label={metrics[metric]}
            items={(['turns', 'input', 'output', 'tokens', 'minutes'] as Metric[]).map((m) => ({
              value: m,
              label: metrics[m],
            }))}
            value={metric}
            change={(v) => change(v as Metric)}
          />
        </div>
      }
    >
      <div className="calendar">
        <div className="dows">
          {weekdays.map((d, i) => (
            <span key={i}>{i % 2 === 0 && i < 6 ? d : ''}</span>
          ))}
        </div>
        <div
          className="squares"
          ref={table}
          style={{ gridTemplateColumns: 'repeat(' + list.length / 7 + ',minmax(0,1fr))' }}
          onMouseLeave={() => setFocus(null)}
        >
          {list.map((d, i) => {
            const s = map.get(d) || empty,
              visible = inside(d)
            return (
              <button
                key={d}
                className={
                  'squareCell lv' +
                  lev(s[metric]) +
                  (d === selected ? ' selected' : '') +
                  (visible && metric === 'tokens' && !s.known && s.turns ? ' missing' : '')
                }
                disabled={!visible}
                tabIndex={d === to || d === today ? 0 : -1}
                aria-label={d + ' ' + metrics[metric] + ' ' + describe(d)}
                onClick={() => {
                  setFocus(null)
                  choose(d)
                }}
                onFocus={(e) => show(e.target, d)}
                onBlur={() => setFocus(null)}
                onPointerEnter={(e) => visible && show(e.currentTarget, d)}
                onKeyDown={(e) => keypress(e, i)}
              />
            )
          })}
          {list.map(
            (d, i) =>
              d.endsWith('-01') &&
              i < list.length - 11 && (
                <span className="mLabel" key={d} style={{ left: (Math.floor(i / 7) * 700) / list.length + '%' }}>
                  {asDate(d).getMonth() + 1}月
                </span>
              ),
          )}
        </div>
      </div>
      <div className="between heatFoot">
        <span>
          {from.replaceAll('-', '.')} – {(to > today ? today : to).replaceAll('-', '.')}　·　{values.length} 天有
          {metrics[metric]}记录
        </span>
        <div className="scale">
          少
          {[0, 1, 2, 3, 4].map((v) => (
            <i key={v} className={'lv' + v} />
          ))}
          多
        </div>
      </div>
      {focus && (
        <Floating x={focus.x} y={focus.y} tipClass="dayTip">
          <strong>
            {focus.date} · {weekdays[weekday(focus.date)]}
          </strong>
          {focusDay ? (
            (['turns', 'input', 'output', 'tokens', 'minutes'] as Metric[]).map((k) => (
              <div className={'tipRow ' + (metric === k ? 'accent' : '')} key={k}>
                <span>{k === 'minutes' ? '估算活跃' : metrics[k]}</span>
                <strong>{format(focusDay, k)}</strong>
              </div>
            ))
          ) : (
            <div>无记录</div>
          )}
        </Floating>
      )}
    </Panel>
  )
}
export function Bars({ values, names }: { values: number[]; names: string[] }) {
  const max = Math.max(...values, 1)
  const [tip, set] = useState<{ x: number; y: number; i: number } | null>(null)
  const open = (el: HTMLElement, i: number) => {
    const b = el.getBoundingClientRect()
    set({ x: b.x + b.width / 2, y: b.y, i })
  }
  return (
    <div className="bars">
      {values.map((v, i) => (
        <div
          key={i}
          tabIndex={0}
          className="bar"
          aria-label={names[i] + ' ' + v + ' 条提示'}
          onFocus={(e) => open(e.currentTarget, i)}
          onBlur={() => set(null)}
          onPointerEnter={(e) => open(e.currentTarget, i)}
          onPointerLeave={() => set(null)}
        >
          <i className={v === max ? 'hot' : ''} style={{ height: v ? Math.max(2, (v / max) * 100) + '%' : 0 }} />
          {(values.length <= 7 || i % 3 === 0) && <span>{names[i]}</span>}
        </div>
      ))}
      {tip && (
        <Floating x={tip.x} y={tip.y}>
          {names[tip.i]}　{nf(values[tip.i])} 条 Prompt
        </Floating>
      )}
    </div>
  )
}
