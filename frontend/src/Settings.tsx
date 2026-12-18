import { FolderOpen, RefreshCw, RotateCcw, Trash2 } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { version } from '../package.json'
import { Dialog, Dot, Menu, Panel, Seg } from './components'
import { isMac, isLinux, refreshShortcut, trayLabel } from './platform'
import { nf } from './stats'
import { type Settings as Prefs, type Snapshot, type WatchStatus } from './types'

const sources = [
  {
    name: 'Codex',
    toggle: 'codex',
    paths: [['codexPath', 'CODEX_HOME 或 ~/.codex']],
    hint: '选择包含 sessions 或 archived_sessions 的目录。',
  },
  {
    name: 'Antigravity',
    toggle: 'antigravity',
    paths: [
      ['antiPath', '~/.gemini/antigravity 和 antigravity-ide'],
      ['antiCLIPath', '~/.gemini/antigravity-cli'],
    ],
    hint: '选择包含 brain 或 conversations 的目录。',
  },
  {
    name: 'Claude Code',
    toggle: 'claude',
    paths: [['claudePath', 'CLAUDE_CONFIG_DIR、~/.claude 或 ~/.config/claude']],
    hint: '选择 Claude 配置目录或其中的 projects 目录。',
  },
] as const
type PathKey = (typeof sources)[number]['paths'][number][0]

type Props = {
  snap: Snapshot
  watchState?: WatchStatus['state']
  busy: boolean
  theme: string
  motion: boolean
  onMotion: () => void
  onTheme: (s: string) => void
  configure: (s: Prefs, rescan?: boolean) => Promise<void>
  clear: () => void
  force: () => void
  demo: boolean
}
function Toggle({
  on,
  flip,
  label,
  disabled = false,
}: {
  on: boolean
  flip: () => void
  label: string
  disabled?: boolean
}) {
  return (
    <button
      type="button"
      role="switch"
      className="switch"
      aria-label={label}
      aria-checked={on}
      onClick={flip}
      disabled={disabled}
    >
      <i />
    </button>
  )
}
function Row({ label, description, children }: { label: string; description?: string; children: ReactNode }) {
  return (
    <div className="settingRow">
      <div>
        <strong>{label}</strong>
        {description && <p>{description}</p>}
      </div>
      {children}
    </div>
  )
}
const updateDescriptions: Record<WatchStatus['state'], string> = {
  live: '监听本机日志，写入后自动更新统计。连续写入会合并处理，减少后台开销。',
  fallback: `部分目录暂时无法监听。后台会重试，也可按 ${refreshShortcut} 立即刷新。`,
  waiting: '等待客户端创建数据目录。也可以在上方手动选择目录。',
  interval: '按所选间隔检查本地记录，仅重新解析有变化的来源。',
  manual: `启动时同步一次，之后按 ${refreshShortcut} 或点击右上角刷新。`,
  paused: `清空缓存后已暂停自动刷新，按 ${refreshShortcut} 继续。`,
  off: '所有来源已关闭。请先在上方启用数据源。',
  error: `自动刷新暂时不可用。请检查数据源，再按 ${refreshShortcut} 重试。`,
}
export function Settings({
  snap,
  watchState,
  busy,
  theme,
  onTheme,
  motion,
  onMotion,
  configure,
  clear,
  force,
  demo,
}: Props) {
  const [confirm, setConfirm] = useState(false)
  const cfg = snap.settings
  async function select(path: PathKey) {
    const folder = await window.go?.main.App.ChooseFolder()
    if (folder) await configure({ ...cfg, [path]: folder }, true)
  }
  const intervals = [
    { value: '-1', label: '实时监听' },
    { value: '0', label: '只手动刷新' },
    { value: '1', label: '每 1 分钟' },
    { value: '5', label: '每 5 分钟' },
    { value: '15', label: '每 15 分钟' },
    { value: '60', label: '每 60 分钟' },
  ]
  return (
    <>
      <Panel
        title="本地数据源"
        action={
          <button disabled={busy || demo} className="btn small" onClick={force}>
            <RefreshCw size={14} />
            重新索引
          </button>
        }
      >
        {sources.map(({ name, toggle, paths, hint }) => {
          const s = snap.sources?.find((x) => x.name === name)
          const custom = paths.some(([key]) => cfg[key])
          const enabled = cfg[toggle],
            available = s?.found && enabled
          const partial = s && (s.failed || s.limited || s.lost || s.encrypted)
          return (
            <div className="sourceRow" key={name}>
              <div className="between">
                <div className="flex">
                  <b>{name}</b>
                  <small className="flex">
                    <Dot
                      color={
                        !enabled ? 'var(--muted)' : !available || partial ? 'var(--orange)' : 'var(--mint)'
                      }
                    />
                    {!enabled
                      ? '已暂停'
                      : !s
                        ? '未扫描'
                        : !available
                          ? '未找到目录'
                          : partial
                            ? '部分可读'
                            : '本地读取'}
                  </small>
                </div>
                <Toggle
                  label={'读取 ' + name}
                  on={enabled}
                  disabled={busy || demo}
                  flip={() => configure({ ...cfg, [toggle]: !enabled }, true)}
                />
              </div>
              {paths.map(([path, location]) => (
                <div className="sourcePath" key={path}>
                  <code title={cfg[path]}>
                    {path === 'antiCLIPath' ? 'CLI' : path === 'antiPath' ? '桌面端' : '桌面端与 CLI'}
                    {' · '}
                    {cfg[path] || (custom ? '未指定，不读取' : '自动 · ' + location)}
                  </code>
                  <div className="flex">
                    {cfg[path] && (
                      <button
                        className="textBtn"
                        onClick={() => configure({ ...cfg, [path]: '' }, true)}
                        disabled={busy || demo}
                      >
                        <RotateCcw size={14} />
                        {paths.length === 1 ? '恢复默认' : '清除路径'}
                      </button>
                    )}
                    <button
                      className="btn small"
                      aria-label={
                        '选择 ' +
                        name +
                        (path === 'antiCLIPath' ? ' CLI' : path === 'antiPath' ? ' 桌面端' : '') +
                        ' 目录'
                      }
                      disabled={!enabled || busy || demo}
                      onClick={() => select(path)}
                    >
                      <FolderOpen size={15} />
                      选择目录
                    </button>
                  </div>
                </div>
              ))}
              {name === 'Antigravity' && custom && (
                <p>自定义模式仅扫描已指定的目录。清除两条路径后恢复自动发现。</p>
              )}
              <p>
                {!enabled
                  ? '已停用此客户端，重新启用会再次索引。'
                  : s?.error
                    ? s.error
                    : !available
                      ? hint
                      : nf(s.sessions) +
                        ' 个有提问的会话 · ' +
                        nf(s.indexed) +
                        ' 份重新解析 · ' +
                        nf(s.cached) +
                        ' 份缓存命中 · ' +
                        nf(s.filtered) +
                        ' 份已过滤'}
              </p>
              {available && !!(s.failed + s.limited + s.encrypted + s.lost) && (
                <p className="warn">
                  读取失败 {s.failed} 份　降级 {s.limited} 份　加密且无明文 {s.encrypted} 份　跳过异常项{' '}
                  {s.lost} 条
                </p>
              )}
            </div>
          )
        })}
        <p className="footnote">
          仅访问所选客户端的已知记录位置。目录被移走或数据源停用后，成功扫描时会移除对应缓存。
        </p>
      </Panel>
      <Panel title="偏好设置">
        <Row label="外观">
          <Seg
            label="主题"
            value={theme}
            options={{ dark: '深色', light: '浅色', system: '跟随系统' }}
            onChange={onTheme}
          />
        </Row>
        <Row label="数字动画" description="遵循系统的减弱动态效果设置。">
          <Toggle label="数字动画" on={motion} flip={onMotion} />
        </Row>
        <Row
          label="自动刷新"
          description={
            demo
              ? '演示模式不会监听或读取本机记录。'
              : watchState
                ? updateDescriptions[watchState]
                : '启动时同步一次，之后按所选方式更新。'
          }
        >
          <Menu
            compact
            title="自动刷新"
            disabled={busy}
            label={intervals.find((i) => i.value === String(cfg.auto))?.label || '手动'}
            items={intervals}
            value={String(cfg.auto)}
            change={(v) => configure({ ...cfg, auto: Number(v) })}
          />
        </Row>
        <Row
          label={trayLabel}
          description={
            isMac
              ? '关闭窗口后继续在后台统计。可从菜单栏查看今日数据、重新打开窗口或退出应用。'
              : isLinux
                ? '需要支持 StatusNotifier 的桌面托盘。没有可用托盘时，关闭窗口会退出应用。'
                : '关闭窗口后在后台保留今日统计。可从托盘菜单彻底退出。'
          }
        >
          <Toggle
            label={trayLabel}
            on={cfg.tray}
            disabled={busy || demo}
            flip={() => configure({ ...cfg, tray: !cfg.tray })}
          />
        </Row>
      </Panel>
      <Panel title="统计口径与隐私">
        <details>
          <summary>会话、轮次和回复如何计算？</summary>
          <p>
            同一产品的同一会话跨桌面端和 CLI 只计一次。Codex 按会话来源区分，Claude Code
            按本地记录的入口区分。无法确定入口的记录标为未知端。含用户输入的回合计一轮，追加消息单独计入提示条数。可见进度与最终回答合并计算该轮回复字符。仅有主线程的可见人机文本参与统计。Antigravity
            没有独立回合标识时以每次明确用户输入为一轮。
          </p>
        </details>
        <details>
          <summary>字符、Token 和模型数据有什么限制？</summary>
          <p>
            按 Unicode 字素簇计数，包含空格、标点和换行。围栏和行内代码按 Markdown 近似识别。Token
            按客户端记录汇总，范围可能包含工具、上下文和推理，缺失时不从字符反推。模型按记录归属，不确定时归入未知。旧记录或缺少标记的自动输入可能影响精度。
          </p>
        </details>
        <details>
          <summary>什么会被保存在本机？</summary>
          <p>
            仅缓存数字统计、时间、模型、会话哈希和固定词表的命中次数，目录偏好也在本机。不会上传聊天或存储全文。导出的是统计表或当前的分享图。导出后的文件由你自行保管。
          </p>
        </details>
        <Row label="清空统计缓存" description="原始对话和客户端文件保持不变。">
          <button disabled={busy || demo} onClick={() => setConfirm(true)} className="btn small danger">
            <Trash2 size={14} />
            清空缓存
          </button>
        </Row>
      </Panel>
      <p className="footnote">Agent Wrapped　{version}　·　MIT 开源　·　仅在本机计算</p>
      {confirm && (
        <Dialog title="清空统计缓存？" close={() => setConfirm(false)}>
          <p>
            仅清除 Agent Wrapped
            的本机统计缓存，同时暂停实时监听和定时刷新。手动刷新或重新启动后会从原始记录重建。
          </p>
          <div className="actions">
            <button className="btn" onClick={() => setConfirm(false)}>
              取消
            </button>
            <button
              className="btn danger"
              onClick={() => {
                setConfirm(false)
                clear()
              }}
            >
              确认清空
            </button>
          </div>
        </Dialog>
      )}
    </>
  )
}
