import '@fontsource-variable/manrope/index.css'
import {
  Boxes,
  CalendarDays,
  ChevronRight,
  CircleCheck,
  Download,
  FileJson,
  FileSpreadsheet,
  HardDrive,
  Layers,
  LayoutDashboard,
  Lightbulb,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Settings2,
  Sparkles,
  Sun,
  TriangleAlert,
  Trophy,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Dialog, Dot, Mark, Menu } from './components'
import { LiveUpdates, statusLabels } from './live'
import { Activity, Awards, Insights, Models, Overview } from './pages'
import { isMac, refreshShortcut, shortcut } from './platform'
import { Settings } from './Settings'
import {
  analyze,
  createCalendar,
  csv,
  day,
  exportRows,
  exportSummary,
  filterFacts,
  labels,
  periodRange,
  periods,
  rangeText,
  shift,
} from './stats'
import './style.css'
import {
  CLIENTS,
  initial,
  type Filter,
  type Page,
  type Settings as Prefs,
  type Progress,
  type Range,
  type Snapshot,
  type WatchStatus,
} from './types'
import { Wrapped } from './Wrapped'

const nav: [Page, string, typeof LayoutDashboard][] = [
  ['overview', '概览', LayoutDashboard],
  ['models', '模型分析', Boxes],
  ['activity', '活动日历', CalendarDays],
  ['insights', '使用洞察', Lightbulb],
  ['awards', '成就徽章', Trophy],
  ['wrapped', '我的回顾', Sparkles],
  ['settings', '设置', Settings2],
]
const headings = {
  overview: '使用概览',
  models: '模型分析',
  activity: '活动日历',
  insights: '使用洞察',
  awards: '成就徽章',
  wrapped: '我的回顾',
  settings: '设置',
}
const dev = import.meta.env.DEV && !window.go
const demo = dev && new URLSearchParams(location.search).has('demo')
const api = window.go?.main.App
const storage = (k: string, def: string) => {
  try {
    return localStorage.getItem(k) || def
  } catch {
    return def
  }
}
function keep(k: string, s: string) {
  try {
    localStorage.setItem(k, s)
  } catch {}
}
const prefersDark = window.matchMedia('(prefers-color-scheme: dark)')
if (isMac) document.documentElement.dataset.platform = 'mac'
document.addEventListener('keydown', () => (document.documentElement.dataset.input = 'keys'))
document.addEventListener('pointerdown', () => (document.documentElement.dataset.input = 'pointer'))

function App() {
  const [snap, setSnap] = useState<Snapshot>(initial)
  const [today, setToday] = useState(day())
  const [busy, setBusy] = useState(true),
    [progress, setProgress] = useState<Progress | null>(null)
  const [error, setError] = useState(''),
    [toast, notify] = useState('')
  const [watchState, setWatchState] = useState<WatchStatus['state']>()
  const statusGeneration = useRef(0)
  const paused = useRef(false)
  const [page, setPage] = useState<Page>('overview'),
    [thin, setThin] = useState(storage('thin', '0') === '1')
  const [theme, setTheme] = useState(storage('theme', 'dark')),
    [darkSystem, setSystem] = useState(prefersDark.matches)
  const dark = theme === 'system' ? darkSystem : theme === 'dark'
  const [motion, setMotion] = useState(storage('motion', 'on') === 'on')
  const [filter, setFilter] = useState<Filter>('all'),
    [period, setPeriod] = useState('week')
  const [custom, setCustom] = useState<Range>({ from: shift(today, -6), to: today }),
    [draft, setDraft] = useState<Range | null>(null)
  const main = useRef<HTMLDivElement>(null)
  const lock = useRef(true)
  const latest = useRef<Snapshot>(initial)
  const first = snap.events.length ? day(snap.events[0].at) : today
  const range = useMemo(
    () => (period === 'custom' ? custom : periodRange(period, today, first)),
    [period, custom, today, first],
  )
  const showFilter = page !== 'settings' && page !== 'awards'
  const needsReport = showFilter && page !== 'wrapped'
  const showCalendar = page === 'overview' || page === 'activity'
  const [calendarFor] = useState(createCalendar)
  const clientItems = useMemo(() => {
    const available = new Set(snap.events.map((event) => event.client))
    const clients = CLIENTS.filter((c) => !c.includes(' · ') || available.has(c) || filter === c)
    return ['all', 'desktop', 'cli', ...clients].map((v) => ({ value: v, label: labels[v] }))
  }, [snap.events, filter])
  const filtered = useMemo(
    () => (!showFilter || filter === 'all' ? snap.events : filterFacts(snap.events, filter)),
    [snap.events, filter, showFilter],
  )
  const history = useMemo(
    () => (showCalendar ? calendarFor(filtered) : null),
    [calendarFor, filtered, showCalendar],
  )
  const data = useMemo(
    () => (needsReport ? analyze(filterFacts(filtered, 'all', range), range) : null),
    [filtered, range, needsReport],
  )
  const all = useMemo(
    () => (page === 'awards' ? analyze(snap.events, { from: first, to: today }) : null),
    [snap.events, first, today, page],
  )
  const hasPartial = !!snap.sources?.some(
    (s) => s.enabled && (s.failed || s.limited || s.encrypted || s.lost || s.error),
  )
  const go = (p: Page) => {
    setPage(p)
    main.current?.scrollTo(0, 0)
  }
  const chooseDay = (d: string) => {
    setCustom({ from: d, to: d })
    setPeriod('custom')
    go('activity')
  }
  const choosePeriod = (v: string) => {
    if (v === 'custom') {
      setDraft({ ...range })
      return
    }
    setPeriod(v)
  }
  const accept = (s: Snapshot) => {
    latest.current = {
      ...s,
      events: s.events || [],
      sources: s.sources || [],
      settings: s.settings || initial.settings,
    }
    setSnap(latest.current)
    setError(s.error || '')
  }
  const [updates] = useState(
    () =>
      new LiveUpdates(
        api,
        () => latest.current,
        accept,
        () => setError(`本机统计暂时无法更新，请按 ${refreshShortcut} 重试。`),
      ),
  )
  function receiveStatus({ state }: WatchStatus) {
    statusGeneration.current++
    setWatchState(state)
  }
  async function checkStatus() {
    if (!api?.LiveStatus) return
    const generation = ++statusGeneration.current
    try {
      const status = await api.LiveStatus()
      if (statusGeneration.current === generation) receiveStatus(status)
    } catch {
      if (statusGeneration.current === generation) setWatchState('error')
    }
  }
  function begin() {
    if (lock.current) return false
    lock.current = true
    updates.block()
    return true
  }
  function finish() {
    lock.current = false
    updates.release(paused.current)
    void checkStatus()
  }
  async function runScan(force = false, manual = false) {
    if (!api) return
    setBusy(true)
    setProgress(null)
    try {
      const s = await api.Scan(force)
      paused.current = false
      accept(s)
      if (manual && !s.error) notify('已更新本地统计')
    } catch {
      setError('本地索引未完成。请打开设置检查数据源并重试。')
    } finally {
      setBusy(false)
    }
  }
  async function scan(force = false, manual = false) {
    if (!api) {
      if (manual) notify('预览环境不会读取本机记录')
      return
    }
    if (!begin()) return
    try {
      await runScan(force, manual)
    } finally {
      finish()
    }
  }
  async function configure(p: Prefs, rescan = false) {
    if (busy) return
    if (!api) {
      accept({ ...latest.current, settings: p })
      return
    }
    if (!begin()) return
    try {
      await api.Configure(p)
      if (rescan) {
        accept({ ...initial, settings: p })
        await runScan()
      } else {
        accept({ ...latest.current, settings: p })
        notify('偏好已保存')
      }
    } catch {
      setError('设置未能保存，请检查目录后重试。')
    } finally {
      finish()
    }
  }
  async function clear() {
    if (!api || !begin()) return
    setBusy(true)
    try {
      const cleared = await api.Clear()
      paused.current = true
      accept(cleared)
      notify('缓存已清空，自动刷新已暂停')
    } catch {
      setError('未能清空本机缓存。')
    } finally {
      setBusy(false)
      finish()
    }
  }
  async function save(kind: string, payload: string) {
    try {
      if (api) {
        if (await api.Save(kind, payload)) notify('已保存 ' + kind.toUpperCase() + ' 文件')
      } else if (dev) {
        const a = document.createElement('a')
        a.href =
          kind === 'png'
            ? 'data:image/png;base64,' + payload
            : URL.createObjectURL(new Blob([payload], { type: 'text/plain;charset=utf-8' }))
        a.download = 'Agent-Wrapped-preview.' + kind
        a.click()
        if (kind !== 'png') setTimeout(() => URL.revokeObjectURL(a.href), 1000)
        notify('已导出预览')
      }
    } catch {
      setError('保存未完成，请确认目标目录可写。')
    }
  }
  function exportData(k: string) {
    if (!data) return
    const rows = exportRows(data.events)
    if (!rows.length) {
      notify('当前时段没有可以导出的数据')
      return
    }
    save(
      k,
      k === 'csv'
        ? csv(rows)
        : JSON.stringify(
            {
              range,
              filter,
              timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
              summary: exportSummary(data),
              rows,
            },
            null,
            2,
          ),
    )
  }
  useEffect(() => {
    const runtime = window.runtime
    const stop = runtime?.EventsOn('progress', setProgress)
    const stopStatus = runtime?.EventsOn('watch-status', receiveStatus)
    const stopUpdates = runtime?.EventsOn('watch-update', ({ updated }) => updates.signal(updated))
    updates.visibility(!document.hidden)
    void checkStatus()
    const init = async () => {
      if (demo) {
        const { fixture } = await import('./demo')
        accept(fixture())
        setBusy(false)
        return
      }
      if (!api) {
        if (!dev) setError('桌面服务未连接，请重新启动应用。')
        setBusy(false)
        return
      }
      try {
        accept(await api.Read())
        await runScan()
      } catch {
        setError('无法打开本机数据库，请检查用户数据目录。')
        setBusy(false)
      } finally {
        finish()
      }
    }
    void init()
    let midnight: number | undefined
    const rollDay = () => {
      window.clearTimeout(midnight)
      if (document.hidden) return
      const now = new Date()
      setToday(day(now))
      const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1)
      midnight = window.setTimeout(rollDay, Math.max(100, +tomorrow - +now + 50))
    }
    const visibility = () => {
      updates.visibility(!document.hidden)
      if (!document.hidden) void checkStatus()
      rollDay()
    }
    rollDay()
    document.addEventListener('visibilitychange', visibility)
    const change = () => setSystem(prefersDark.matches)
    prefersDark.addEventListener('change', change)
    return () => {
      stop?.()
      stopStatus?.()
      stopUpdates?.()
      statusGeneration.current++
      updates.block()
      document.removeEventListener('visibilitychange', visibility)
      window.clearTimeout(midnight)
      prefersDark.removeEventListener('change', change)
    }
  }, [])
  useEffect(() => {
    const root = document.documentElement
    root.dataset.theme = dark ? 'dark' : 'light'
    root.dataset.motion = motion ? 'on' : 'off'
    keep('theme', theme)
    keep('thin', thin ? '1' : '0')
    keep('motion', motion ? 'on' : 'off')
    if (dark) window.runtime?.WindowSetDarkTheme?.()
    else window.runtime?.WindowSetLightTheme?.()
  }, [dark, motion, theme, thin])
  useEffect(() => {
    if (!toast) return
    const t = setTimeout(() => notify(''), 3100)
    return () => clearTimeout(t)
  }, [toast])
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (isMac && !api) return // Keep browser tab and reload shortcuts in the web preview.
      const action = shortcut(e)
      if (action === null || document.querySelector('dialog[open]')) return
      if (
        e.target instanceof HTMLElement &&
        (e.target.isContentEditable || e.target.matches('input, textarea, select'))
      ) return
      e.preventDefault()
      if (e.repeat) return
      if (action === 'refresh') void scan(false, true)
      else go(action === 'settings' ? 'settings' : nav[action][0])
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [])
  const time = snap.updated
    ? new Date(snap.updated).toLocaleTimeString('zh-CN', {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hour12: false,
      })
    : ''
  const state = paused.current ? 'paused' : watchState
  const label = state ? statusLabels[state] : time ? '已同步' : '等待同步'
  const attention = hasPartial || state === 'error' || state === 'fallback'
  const idle = state === 'waiting' || state === 'paused' || state === 'off'
  const statusText = demo ? '演示数据' : busy ? '同步中…' : label + (time && !idle ? ' · ' + time : '')
  const working = busy && !snap.events.length
  const items = nav.map(([id, label, I], index) => (
    <button
      key={id}
      title={isMac && api ? `${label} (⌘${index + 1})` : label}
      aria-keyshortcuts={api ? (isMac ? 'Meta+' : 'Control+') + (index + 1) : undefined}
      aria-label={label}
      aria-current={page === id ? 'page' : undefined}
      className={'navItem ' + (page === id ? 'active' : '')}
      onClick={() => go(id)}
    >
      <I size={19} />
      <span>{label}</span>
    </button>
  ))
  return (
    <div className={'shell ' + (thin ? 'thin' : '')}>
      <aside>
        <button className="logo" title="Agent Wrapped" onClick={() => go('overview')}>
          <Mark />
          <span>
            Agent <b>Wrapped</b>
          </span>
        </button>
        <nav>
          {items.slice(0, 5)}
          <div className="divider" />
          {items[5]}
        </nav>
        <div className="sideBottom">
          <button
            className="local"
            title={'查看数据源 · ' + statusText + (hasPartial ? ' · 部分可读' : '')}
            onClick={() => go('settings')}
          >
            <div>
              <HardDrive size={16} />
              <span>本地数据{hasPartial ? ' · 部分可读' : ''}</span>
            </div>
            <small>
              <Dot color={attention ? 'var(--orange)' : idle ? 'var(--muted)' : 'var(--mint)'} />
              {statusText}
            </small>
          </button>
          {items[6]}
          <div className="sideTools">
            <button
              className="icon"
              title={dark ? '切换浅色模式' : '切换深色模式'}
              aria-label="切换主题"
              onClick={() => setTheme(dark ? 'light' : 'dark')}
            >
              {dark ? <Sun size={18} /> : <Moon size={18} />}
            </button>
            <button
              className="icon collapse"
              title={thin ? '展开导航' : '收起导航'}
              aria-label="折叠导航"
              onClick={() => setThin(!thin)}
            >
              {thin ? <PanelLeftOpen size={17} /> : <PanelLeftClose size={17} />}
            </button>
          </div>
        </div>
      </aside>
      <main ref={main}>
        <div className="content">
          <header>
            <div className="heading">
              <h1>{headings[page]}</h1>
              {demo && <span className="mockLabel">演示数据</span>}
            </div>
            <div className="toolbar">
              {showFilter && (
                <>
                  <Menu
                    title="选择客户端"
                    label={labels[filter]}
                    value={filter}
                    items={clientItems}
                    leading={<Layers size={16} />}
                    change={(v) => setFilter(v as Filter)}
                  />
                  <Menu
                    title="选择时间范围"
                    label={period === 'custom' ? rangeText(range) : periods[period]}
                    value={period}
                    items={Object.entries(periods).map(([value, label]) => ({ value, label }))}
                    leading={<CalendarDays size={16} />}
                    change={choosePeriod}
                  />
                  {page !== 'wrapped' && (
                    <Menu
                      label="导出"
                      title="导出当前统计"
                      items={[
                        { value: 'csv', label: 'CSV 表格', icon: <FileSpreadsheet size={16} /> },
                        { value: 'json', label: 'JSON 数据', icon: <FileJson size={16} /> },
                      ]}
                      leading={<Download size={16} />}
                      change={exportData}
                    />
                  )}
                </>
              )}
              <button
                className="btn square"
                title={busy ? '正在刷新' : `刷新本机数据 (${refreshShortcut})`}
                aria-keyshortcuts={isMac ? 'Meta+R' : 'F5'}
                aria-label="刷新本机数据"
                disabled={busy}
                onClick={() => scan(false, true)}
              >
                <RefreshCw size={16} className={busy ? 'spin' : ''} />
              </button>
            </div>
          </header>
          {error && (
            <div className="error">
              <TriangleAlert size={17} />
              {error}
              <button aria-label="关闭提示" onClick={() => setError('')}>
                <X size={16} />
              </button>
            </div>
          )}
          {busy && (
            <div className="syncLine">
              <div style={{ width: progress?.total ? (100 * progress.done) / progress.total + '%' : '6%' }} />
            </div>
          )}
          {working && page !== 'settings' ? (
            <div className="loading">
              <div className="scene">
                <h2>正在整理本地记录</h2>
                <p>
                  {progress
                    ? progress.name + '　' + progress.done + ' / ' + progress.total
                    : '查找 Codex、Antigravity 和 Claude Code 的本地会话…'}
                </p>
              </div>
              <div className="skel" />
              <div className="skel" />
            </div>
          ) : !snap.events.length && page !== 'settings' ? (
            <div className="welcome">
              <section className="scene">
                <h2>{state === 'paused' ? '缓存已清空' : '从你的第一段对话开始'}</h2>
                <p>{state === 'paused' ? '手动刷新即可重建统计。' : '还没有找到可读取的本地历史记录。'}</p>
                <button className="sceneBtn" onClick={() => go('settings')}>
                  <Settings2 size={16} />
                  查看数据源
                </button>
              </section>
              <PanelMessage />
              <button className="btn" onClick={() => scan(false, true)}>
                <RefreshCw size={15} />
                重新扫描
              </button>
            </div>
          ) : (
            <>
              {page === 'overview' && data && history && (
                <Overview
                  data={data}
                  history={history}
                  today={today}
                  onDay={chooseDay}
                  goReport={() => go('wrapped')}
                  goModels={() => go('models')}
                />
              )}
              {page === 'models' && data && <Models data={data} />}
              {page === 'activity' && history && data && (
                <Activity history={history} data={data} today={today} pick={chooseDay} />
              )}
              {page === 'insights' && data && <Insights data={data} />}
              {page === 'awards' && all && <Awards data={all} />}
              {page === 'wrapped' && (
                <Wrapped
                  source={filtered}
                  custom={range}
                  today={today}
                  save={save}
                  client={labels[filter]}
                />
              )}
              {page === 'settings' && (
                <Settings
                  snap={snap}
                  watchState={state}
                  busy={busy}
                  theme={theme}
                  motion={motion}
                  onMotion={() => setMotion(!motion)}
                  onTheme={setTheme}
                  configure={configure}
                  clear={clear}
                  force={() => scan(true, true)}
                  demo={demo}
                />
              )}
              {hasPartial && page !== 'settings' && (
                <button className="footnote textBtn" onClick={() => go('settings')}>
                  <TriangleAlert size={15} />
                  部分记录无法完整读取，查看数据覆盖情况
                  <ChevronRight size={13} />
                </button>
              )}
            </>
          )}
        </div>
      </main>
      {draft && (
        <Dialog title="自定义日期" close={() => setDraft(null)}>
          <div className="dateInputs">
            {(['from', 'to'] as const).map((k) => (
              <label key={k}>
                {k === 'from' ? '起始日期' : '结束日期'}
                <input
                  type="date"
                  min="2000-01-01"
                  max={today}
                  value={draft[k]}
                  onChange={(e) => setDraft({ ...draft, [k]: e.target.value })}
                />
              </label>
            ))}
          </div>
          {draft.from > draft.to && <p className="warn">起始日期不能晚于结束日期。</p>}
          <div className="actions">
            <button className="btn" onClick={() => setDraft(null)}>
              取消
            </button>
            <button
              disabled={
                !draft.from || !draft.to || draft.from < '2000-01-01' || draft.to > today || draft.from > draft.to
              }
              className="btn primary"
              onClick={() => {
                setCustom(draft)
                setPeriod('custom')
                setDraft(null)
              }}
            >
              应用
            </button>
          </div>
        </Dialog>
      )}
      {toast && (
        <div className="toast" role="status">
          <CircleCheck size={17} />
          {toast}
        </div>
      )}
    </div>
  )
}
function PanelMessage() {
  return (
    <div className="emptyIntro">
      <h2>本机读取，随时可控</h2>
      <p>
        自动查找 Codex、Antigravity 和 Claude Code 桌面端与 CLI 的本机历史。你也可以在设置中指定记录目录。
      </p>
      <p>聊天正文不会离开本机。只有数字摘要会进入本地缓存。</p>
    </div>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
