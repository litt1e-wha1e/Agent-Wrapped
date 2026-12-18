import { Check, ChevronLeft, ChevronRight, Download, ShieldCheck } from 'lucide-react'
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Seg } from './components'
import { isMac } from './platform'
import {
  type Report,
  analyze,
  awards,
  day,
  filterFacts,
  fmtModel,
  nf,
  pad,
  reportPeriod,
  persona,
  rangeText,
  short,
  trim,
} from './stats'
import type { Fact, Range } from './types'
export const reportNames: Record<string, string> = {
  today: '日报',
  thisWeek: '周报',
  thisMonth: '月报',
  year: '年报',
  custom: '所选时段',
}
const themes = [
  {
    name: '暮色',
    paper: '#191735',
    key: '#bdb1ff',
    ink: '#faf9ff',
    muted: '#c0bdd7',
    rule: '#3b3856',
    sub: '#7edcca',
  },
  {
    name: '晨光',
    paper: '#faf6ef',
    key: '#5b44ae',
    ink: '#211c42',
    muted: '#635b79',
    rule: '#ddd5d7',
    sub: '#147661',
  },
  {
    name: '深海',
    paper: '#0c252e',
    key: '#93f0d6',
    ink: '#ebfffe',
    muted: '#aac7cc',
    rule: '#29505b',
    sub: '#f8c796',
  },
]
function imageLoaded() {
  return new Promise<HTMLImageElement>((resolve, reject) => {
    const im = new window.Image()
    im.onload = () => resolve(im)
    im.onerror = () => reject(new Error('Missing report image'))
    im.src = './twilight.png'
  })
}
const posterFont = isMac
  ? '"Manrope Variable","PingFang SC",-apple-system,sans-serif'
  : '"Manrope Variable","Microsoft YaHei UI","PingFang SC",sans-serif'

export async function paint(
  canvas: HTMLCanvasElement,
  data: Report,
  themeIndex: number,
  mode: string,
  client: string,
  hideModel = false,
) {
  const [img] = await Promise.all([imageLoaded(), document.fonts.ready])
  const c = canvas.getContext('2d')!
  const W = (canvas.width = 1080),
    H = (canvas.height = 1440)
  const theme = themes[themeIndex],
    s = data.summary
  const text = (
    content: string,
    x: number,
    y: number,
    size: number,
    color: string,
    weight = 600,
    limit = 960,
    align: CanvasTextAlign = 'left',
  ) => {
    c.textAlign = align
    c.font = weight + ' ' + size + 'px ' + posterFont
    let v = content
    if (c.measureText(v).width > limit) {
      while (v && c.measureText(v + '…').width > limit) v = v.slice(0, -1)
      v += '…'
    }
    c.fillStyle = color
    c.fillText(v, x, y)
  }
  const line = (y: number) => {
    c.fillStyle = theme.rule
    c.fillRect(68, y, 944, 2)
  }
  const rounded = (x: number, y: number, w: number, h: number, r: number) => {
    c.beginPath()
    if (typeof c.roundRect === 'function') {
      c.roundRect(x, y, w, h, r)
    } else {
      // Older system WebKit versions can draw the same corners with arcTo.
      c.moveTo(x + r, y)
      c.arcTo(x + w, y, x + w, y + h, r)
      c.arcTo(x + w, y + h, x, y + h, r)
      c.arcTo(x, y + h, x, y, r)
      c.arcTo(x, y, x + w, y, r)
      c.closePath()
    }
    c.fill()
  }
  c.fillStyle = theme.paper
  c.fillRect(0, 0, W, H)
  const imgW = 1500
  c.drawImage(img, W - imgW, 0, imgW, 500)
  const grad = c.createLinearGradient(0, 0, 730, 0)
  grad.addColorStop(0, 'rgba(22,17,68,.92)')
  grad.addColorStop(0.65, 'rgba(23,19,69,.55)')
  grad.addColorStop(1, 'rgba(16,11,60,0)')
  c.fillStyle = grad
  c.fillRect(0, 0, W, 500)
  const blend = c.createLinearGradient(0, 395, 0, 501)
  blend.addColorStop(0, theme.paper + '00')
  blend.addColorStop(1, theme.paper)
  c.fillStyle = blend
  c.fillRect(0, 395, 1080, 106)
  c.fillStyle = '#c8bfff'
  rounded(64, 58, 53, 42, 12)
  c.fillStyle = '#272044'
  rounded(70, 65, 41, 27, 7)
  c.fillStyle = '#9ffbfc'
  c.fillRect(80, 72, 5, 13)
  c.fillRect(95, 72, 5, 13)
  text('Agent Wrapped', 135, 93, 37, '#fff', 800)
  text(mode === 'custom' ? '我的 AI 回顾' : '我的 AI ' + reportNames[mode], 62, 234, 77, '#fff', 800, 605)
  text(rangeText(data.range), 68, 303, 34, '#ebe7ff', 650)
  text(client, 68, 363, 27, '#e8e2ff', 550)
  text(persona(data), 64, 575, 67, theme.key, 800)
  const sentence =
    s.output && s.input
      ? '我每输入 1 个字，AI 就回复 ' + trim(s.output / s.input) + ' 个字。'
      : '在 ' + nf(s.sessions) + ' 个会话中，我发出了 ' + nf(s.prompts) + ' 条提示。'
  text(sentence, 68, 643, 36, theme.ink, 550)
  line(699)
  const bits = [
    ['对话轮次', s.turns],
    ['我的输入 · 字', s.input],
    ['AI 回复 · 字', s.output],
  ] as const
  bits.forEach(([label, value], i) => {
    const x = [68, 344, 686][i]
    text(label, x, 775, 29, theme.muted, 550)
    text(value >= 1e8 ? short(value) : nf(value), x, 853, value > 999999 ? 50 : 58, theme.ink, 800, 318)
  })
  line(917)
  const modelLine = hideModel
    ? ['提问次数', nf(s.prompts) + ' 条 Prompt  ·  ' + nf(s.sessions) + ' 个会话']
    : ['最常使用', data.top ? fmtModel(data.top.name) : '型号未知']
  const list = [
    modelLine,
    ['提问高峰', s.prompts ? pad(data.hour) + ':00 – ' + pad(data.hour) + ':59' : '暂无记录'],
    ['本期成就', awards(data).filter((a) => a.earned).length + ' 枚  ·  活跃 ' + data.streak.count + ' 天'],
  ]
  list.forEach(([k, v], i) => {
    const y = 992 + i * 76
    text(k, 68, y, 30, theme.muted, 550)
    text(v, 1012, y, 34, theme.ink, 680, 732, 'right')
  })
  const max = Math.max(...s.hours, 1)
  s.hours.forEach((n, i) => {
    const bh = n ? Math.max(8, (n / max) * 90) : 4
    c.fillStyle = n === max ? theme.sub : n ? theme.key : theme.rule
    rounded(68 + i * 39.6, 1294 - bh, 30, bh, Math.min(5, bh / 2))
  })
  text('00', 68, 1331, 22, theme.muted)
  text('12', 544, 1331, 22, theme.muted)
  text('23', 1010, 1331, 22, theme.muted, 600, 80, 'right')
  text('24 小时提问分布', 68, 1387, 25, theme.muted, 580)
  text('AGENT WRAPPED', 1012, 1387, 24, theme.key, 800, 580, 'right')
}
export function Wrapped({
  source,
  custom,
  today,
  save,
  client,
}: {
  source: Fact[]
  custom: Range
  today: string
  save: (k: string, s: string) => Promise<void>
  client: string
}) {
  const [mode, setMode] = useState('custom'),
    [offset, setOffset] = useState(0),
    [theme, setTheme] = useState(0)
  const [ready, setReady] = useState(false),
    [error, setError] = useState(false)
  const [hideModel, setHideModel] = useState(false)
  const canvas = useRef<HTMLCanvasElement>(null)
  useEffect(() => {
    setMode('custom')
    setOffset(0)
  }, [custom.from, custom.to])
  const data = useMemo(() => {
    const r = reportPeriod(mode, offset, today, custom)
    return analyze(filterFacts(source, 'all', r), r)
  }, [mode, offset, source, today, custom])
  const evidence = {
    等待启程: '选择有提问记录的时段，查看你的专属称号。',
    月光开发者: '至少 28% 的提问发生在午夜到清晨 5 点。',
    模型调度师: '用过至少 3 个已知模型，同一会话内累计切换至少 4 次。',
    细节建筑师: '你平均每条提示写了至少 260 个字符。',
    极简指挥家: '平均提示不超过 52 个字，还用 10 个字以内的提示收到了千字回复。',
    深度探索者: '你和 AI 在同一会话里聊了至少 30 轮。',
    晨间开拓者: '你提问最频繁的时段在早晨 5 点到 10 点之间。',
    灵感收集家: '这段时间你发出了 ' + nf(data.summary.prompts) + ' 条提示，活跃了 ' + data.streak.count + ' 天。',
  }[persona(data)]
  useLayoutEffect(() => {
    let live = true
    setReady(false)
    setError(false)
    const off = document.createElement('canvas')
    paint(off, data, theme, mode, client, hideModel)
      .then(() => {
        if (live && canvas.current) {
          canvas.current.width = off.width
          canvas.current.height = off.height
          canvas.current.getContext('2d')!.drawImage(off, 0, 0)
          setReady(true)
        }
      })
      .catch(() => {
        if (live) setError(true)
      })
      .finally(() => {
        // Release the 1080 × 1440 backing store promptly, including stale renders.
        off.width = off.height = 0
      })
    return () => {
      live = false
    }
  }, [data, theme, mode, client, hideModel])
  function savePoster() {
    if (!canvas.current || !ready) return
    try {
      const png = canvas.current.toDataURL('image/png')
      if (!png.startsWith('data:image/png;base64,')) throw new Error('PNG encoding failed')
      void save('png', png.slice(png.indexOf(',') + 1))
    } catch {
      setReady(false)
      setError(true)
    }
  }
  const enabled = data.summary.turns > 0
  return (
    <div className="reportGrid">
      <div className="preview">
        {!enabled ? (
          <div className="empty">这段时间暂无提问，请更换日期或客户端。</div>
        ) : error ? (
          <div className="empty">报告绘制失败，请重新打开回顾页。</div>
        ) : (
          <canvas
            aria-label={'图片预览，' + persona(data)}
            ref={canvas}
            style={{ visibility: ready ? 'visible' : 'hidden' }}
          />
        )}
      </div>
      <div className="reportControls">
        <div>
          <h2>{persona(data)}</h2>
          <p>{evidence}</p>
        </div>
        <label>报告周期</label>
        <Seg
          label="报告周期"
          options={reportNames}
          value={mode}
          onChange={(s) => {
            setOffset(0)
            setMode(s)
          }}
        />
        <div className="between dateCycle">
          <button
            className="icon"
            title="上一期"
            disabled={mode === 'custom' || data.range.from <= day(source[0]?.at || Date.now())}
            onClick={() => setOffset(offset + 1)}
          >
            <ChevronLeft size={17} />
          </button>
          {rangeText(data.range)}
          <button className="icon" title="下一期" disabled={!offset} onClick={() => setOffset(offset - 1)}>
            <ChevronRight size={17} />
          </button>
        </div>
        <label>配色</label>
        <div className="themeChoices">
          {themes.map((t, i) => (
            <button key={t.name} aria-pressed={theme === i} onClick={() => setTheme(i)}>
              <span style={{ background: t.paper, color: t.key }}>{theme === i && <Check size={17} />}</span>
              {t.name}
            </button>
          ))}
        </div>
        <div className="notice">
          <ShieldCheck size={19} />
          <div>
            <b>仅导出这张图</b>
            <p>不含对话原文、词云、个人账户和文件路径。</p>
          </div>
        </div>
        <div className="between privateSwitch">
          <span>隐藏模型名称</span>
          <button
            type="button"
            className="switch"
            role="switch"
            aria-label="隐藏模型名称"
            aria-checked={hideModel}
            onClick={() => setHideModel(!hideModel)}
          >
            <i />
          </button>
        </div>
        <button
          className="btn primary save"
          disabled={!enabled || !ready}
          onClick={savePoster}
        >
          <Download size={17} />
          保存 PNG
        </button>
        <small>1080 × 1440 px　·　按所选时段计算称号和成就</small>
      </div>
    </div>
  )
}
