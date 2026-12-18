import {
  ArrowDown,
  ArrowLeftRight,
  ArrowRight,
  ArrowUp,
  BookOpen,
  Bot,
  Check,
  ChevronLeft,
  ChevronRight,
  Code2,
  Crown,
  Feather,
  Flame,
  Keyboard,
  LockKeyhole,
  MessageSquareText,
  MessagesSquare,
  MoonStar,
  Orbit,
  Sparkles,
  Timer,
  Zap,
} from 'lucide-react'
import { Fragment, useState } from 'react'
import { Bars, Heatmap, Share, Trend } from './charts'
import { Count, Dot, Empty, Info, palette, Panel, Seg } from './components'
import {
  awards,
  delay,
  fmtModel,
  labels,
  nf,
  pad,
  percent,
  rangeText,
  shift,
  short,
  streaks,
  timeText,
  trim,
  weekdays,
  type Report,
  type Summary,
} from './stats'

type Props = { data: Report }
function StatsRow({ data }: { data: Report }) {
  const s = data.summary
  const tokenDetail = s.turns ? '有用量记录的轮次 ' + nf(s.covered) + ' / ' + nf(s.turns) : '仅显示有记录的用量'
  const cols = [
    {
      title: '对话轮次',
      icon: MessagesSquare,
      metric: s.turns,
      extra: nf(s.sessions) + ' 个会话 · ' + nf(s.prompts) + ' 条 Prompt',
      note: '每个有用户输入的回合计 1 轮。同一轮可含多条追加提示，跨日会话在选定范围去重。',
    },
    {
      title: '我输入的字符',
      icon: Keyboard,
      metric: s.input,
      extra: s.prompts ? '每条平均 ' + nf(s.avgPrompt) + ' 字' : '暂无输入',
      note: '按 Unicode 字素簇计数，包括空白和标点。粘贴内容也算输入。',
    },
    {
      title: 'AI 回复的字符',
      icon: Bot,
      metric: s.output,
      extra: s.replies ? '每轮回复平均 ' + nf(s.avgReply) + ' 字' : '暂无回复',
      note: s.replyBlocks
        ? nf(s.replyBlocks) +
          ' 条可见消息，平均每条 ' +
          nf(s.avgBlock) +
          ' 字。同轮进度与最终回复合并计算每轮均值。'
        : '仅统计可见进度和最终回复，不含工具与内部推理。',
    },
    {
      title: 'Token 消耗',
      icon: Zap,
      metric: s.known ? s.tokens : null,
      extra: tokenDetail,
      note: '仅汇总客户端报告的用量，可能包含上下文、工具、缓存和推理。没有数据时不按字符估算。',
    },
  ]
  return (
    <section className="statsRow panel">
      {cols.map(({ title, icon: Icon, metric, extra, note }, i) => (
        <article key={title}>
          <div className="statLabel">
            <Icon size={17} color={palette[[0, 1, 3, 2][i]]} />
            {title}
            <Info text={note} />
          </div>
          <div className="big" title={metric !== null ? nf(metric) : '没有用量记录'}>
            {metric === null ? '未知' : metric >= 1e9 ? short(metric) : <Count n={metric} />}
          </div>
          <div className="meta">{extra}</div>
        </article>
      ))}
    </section>
  )
}
export function Overview({
  data,
  history,
  today,
  onDay,
  goReport,
  goModels,
}: {
  data: Report
  history: Report['days']
  today: string
  onDay: (d: string) => void
  goReport: () => void
  goModels: () => void
}) {
  const s = data.summary
  const st = streaks(history, data.range.to)
  return (
    <>
      <section className="scene">
        <h2>
          {st.recent > 0 && s.turns > 0 ? (
            <>
              连续活跃 <span>{st.recent}</span> 天 <Flame size={25} fill="#ffb067" stroke="#ffb067" />
            </>
          ) : s.turns > 0 ? (
            <>
              活跃了 <span>{data.streak.count}</span> 天
            </>
          ) : (
            '等一场新对话'
          )}
        </h2>
        <p>
          {s.input && s.output
            ? '你每写 1 个字，AI 就回复 ' + trim(s.output / s.input) + ' 个字。'
            : s.turns
              ? '已记录 ' + nf(s.prompts) + ' 条提示，暂时没有可比较的回复。'
              : '当前时间段没有找到提问，可以换个日期或检查数据源。'}
        </p>
        <button className="sceneBtn" onClick={goReport}>
          <Sparkles size={15} />
          我的回顾
          <ArrowRight size={15} />
        </button>
      </section>
      <StatsRow data={data} />
      <div className="pair">
        <Trend data={data} />
        <Share data={data} more={goModels} />
      </div>
      <Heatmap days={history} today={today} choose={onDay} />
      <Detail s={s} />
    </>
  )
}
function Detail({ s }: { s: Summary }) {
  return (
    <div className="pair equal">
      <Panel
        title="文字构成"
        help="识别 Markdown 代码围栏和行内反引号中的代码，去掉标记后的代码正文单独统计。未标记代码可能归入其他文字。"
      >
        <div className="legend padded">
          <span>
            <Dot color="var(--primary)" />
            普通文字与标记
          </span>
          <span>
            <Dot color="var(--mint)" />
            代码正文
          </span>
        </div>
        {[
          { l: '我的输入', n: s.input, c: s.inCode },
          { l: 'AI 回复', n: s.output, c: s.outCode },
        ].map(({ l, n, c }) => (
          <div key={l} className="composition">
            <div className="between">
              <b>{l}</b>
              <span>
                {nf(n - c)} 字　·　代码 {nf(c)} 字
              </span>
            </div>
            <div className="track">
              {!!n && (
                <>
                  <i style={{ width: percent((n - c) / n) }} />
                  <i style={{ width: percent(c / n), background: 'var(--mint)' }} />
                </>
              )}
            </div>
          </div>
        ))}
      </Panel>
      <Panel
        title="对话时长"
        help="每日各会话首末可见消息之间取时间并集。相邻间隔不超过 10 分钟的片段计入估算活跃，重叠时间只算一次。孤立消息不虚增时长。"
      >
        <dl className="rows">
          {[
            ['对话总跨度', timeText(s.span)],
            ['估算活跃', timeText(s.minutes)],
            ['最长连续对话', timeText(s.longest)],
            ['到首条可见回复的平均用时', delay(s.wait)],
          ].map(([a, b]) => (
            <div key={a}>
              <dt>{a}</dt>
              <dd>{b}</dd>
            </div>
          ))}
        </dl>
      </Panel>
    </div>
  )
}

type SortKey = 'turns' | 'input' | 'output' | 'avgReply' | 'wait' | 'tokens'
export function Models({ data }: { data: Report }) {
  const [kind, setKind] = useState('model')
  const [expanded, setExpanded] = useState('')
  const [sort, setSort] = useState<SortKey>('turns')
  const [desc, setDesc] = useState(true)
  const total = data.summary.turns
  const list = (kind === 'model' ? data.models : data.clients).slice().sort((a, b) => {
    if (a[sort] === null) return b[sort] === null ? 0 : 1
    if (b[sort] === null) return -1
    return (a[sort]! - b[sort]!) * (desc ? -1 : 1)
  })
  const cols: [SortKey, string][] = [
    ['turns', '轮次 / 占比'],
    ['input', '输入字符'],
    ['output', '回复字符'],
    ['avgReply', '平均回复'],
    ['wait', '平均响应'],
    ['tokens', 'Token'],
  ]
  return (
    <>
      <section className="simpleStats panel">
        <div>
          <span>
            <Crown />
            最常用模型
          </span>
          <strong title={data.top?.name}>{data.top ? fmtModel(data.top.name) : '—'}</strong>
        </div>
        <div>
          <span>
            <Orbit />
            已识别模型
          </span>
          <strong>{data.models.filter((m) => m.name !== '未知模型' && m.turns).length} 个</strong>
        </div>
        <div>
          <span>
            <ArrowLeftRight />
            模型切换
            <Info text="同一会话中相邻且已知模型的用户轮次发生切换。不会跨会话猜测。" />
          </span>
          <strong>{data.summary.switches} 次</strong>
        </div>
        <div>
          <span>
            <Timer />
            首条回复平均用时
          </span>
          <strong>{delay(data.summary.wait)}</strong>
        </div>
      </section>
      <Panel
        title={kind === 'model' ? '模型排行' : '客户端对比'}
        extra="tablePanel"
        action={
          <Seg label="比较维度" options={{ model: '模型', client: '客户端' }} value={kind} onChange={setKind} />
        }
      >
        {!list.length ? (
          <Empty>本段时间没有可比较的记录</Empty>
        ) : (
          <div className="scrollX">
            <table>
              <thead>
                <tr>
                  <th>{kind === 'model' ? '模型' : '客户端'}</th>
                  {cols.map(([k, l]) => (
                    <th key={k} aria-sort={sort === k ? (desc ? 'descending' : 'ascending') : 'none'}>
                      <button
                        onClick={() => {
                          if (sort === k) setDesc(!desc)
                          else {
                            setSort(k)
                            setDesc(true)
                          }
                        }}
                      >
                        {l}
                        {sort === k ? desc ? <ArrowDown size={12} /> : <ArrowUp size={12} /> : null}
                      </button>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {list.map((m) => {
                  const ix = (kind === 'model' ? data.models : data.clients).indexOf(m)
                  const open = expanded === kind + m.name
                  return (
                    <Fragment key={m.name}>
                      <tr>
                        <td>
                          <button
                            aria-expanded={open}
                            className="expandModel"
                            onClick={() => setExpanded(open ? '' : kind + m.name)}
                          >
                            <ChevronRight size={14} />
                            <Dot color={palette[ix % palette.length]} />
                            <strong title={m.name}>
                              {kind === 'client' ? labels[m.name] || m.name : fmtModel(m.name)}
                            </strong>
                          </button>
                        </td>
                        <td>
                          <b>{nf(m.turns)}</b>
                          <small> {total ? percent(m.turns / total) : '—'}</small>
                        </td>
                        <td>{nf(m.input)}</td>
                        <td>{nf(m.output)}</td>
                        <td>{m.replies ? nf(m.avgReply) : '—'}</td>
                        <td title={m.latencies + ' 轮可测量'}>{delay(m.wait)}</td>
                        <td title={m.known ? nf(m.tokens) : '没有用量记录'}>
                          {m.known ? short(m.tokens) : '—'}
                        </td>
                      </tr>
                      {open && (
                        <tr className="moreRow">
                          <td colSpan={cols.length + 1}>
                            <dl>
                              {[
                                ['涉及会话', nf(m.sessions) + ' 个'],
                                ['Prompt 数量', nf(m.prompts) + ' 条'],
                                ['平均输入', m.prompts ? nf(m.avgPrompt) + ' 字' : '—'],
                                ['输入代码', nf(m.inCode) + ' 字'],
                                ['回复代码', nf(m.outCode) + ' 字'],
                                ['有 Token 记录', nf(m.covered) + ' / ' + nf(m.turns) + ' 轮'],
                              ].map(([l, v]) => (
                                <div key={l}>
                                  <dt>{l}</dt>
                                  <dd>{v}</dd>
                                </div>
                              ))}
                            </dl>
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <p className="footnote">
          点击名称查看会话、Prompt
          和代码明细。占比按提问轮次计算。平均响应从本轮首次提交计至首条可见回复，只统计时间戳齐全的轮次。
        </p>
      </Panel>
      <Trend data={data} models />
      <Detail s={data.summary} />
    </>
  )
}
export function Activity({
  history,
  data,
  today,
  pick,
}: {
  history: Report['days']
  data: Report
  today: string
  pick: (d: string) => void
}) {
  const { summary: s, range } = data
  return (
    <>
      <Heatmap
        days={history}
        today={today}
        choose={pick}
        selected={range.from === range.to ? range.from : undefined}
        yearControl
      />
      <section className="dayStrip panel">
        <div className="flex">
          {range.from === range.to && (
            <button className="icon" aria-label="前一天" onClick={() => pick(shift(range.from, -1))}>
              <ChevronLeft size={17} />
            </button>
          )}
          <strong>{rangeText(range)}</strong>
          {range.from === range.to && (
            <button
              className="icon"
              aria-label="后一天"
              disabled={range.to >= today}
              onClick={() => pick(shift(range.to, 1))}
            >
              <ChevronRight size={17} />
            </button>
          )}
        </div>
        <span>
          <b>{nf(s.turns)}</b> 轮对话
        </span>
        <span>
          输入 <b>{nf(s.input)}</b> 字
        </span>
        <span>
          回复 <b>{nf(s.output)}</b> 字
        </span>
        <span>
          活跃约 <b>{timeText(s.minutes)}</b>
        </span>
      </section>
      <div className="pair equal">
        <Panel title="一天中的提问分布" action={<span className="meta">本机时间</span>}>
          <Bars values={s.hours} names={s.hours.map((_, i) => pad(i) + '时')} />
          <p className="footnote">
            {s.prompts
              ? '最活跃时段  ' +
                pad(data.hour) +
                ':00 – ' +
                pad(data.hour) +
                ':59，合计 ' +
                nf(s.hours[data.hour]) +
                ' 条提示。'
              : '暂无提问记录'}
          </p>
        </Panel>
        <Panel title="每周提问分布">
          <Bars values={s.week} names={weekdays} />
          <p className="footnote">
            {s.prompts
              ? weekdays[data.favoriteDay] +
                ' 发出的提示最多，占 ' +
                percent(s.week[data.favoriteDay] / s.prompts) +
                '。'
              : '暂无提问记录'}
          </p>
        </Panel>
      </div>
      <Detail s={s} />
    </>
  )
}

export function Insights({ data }: Props) {
  const s = data.summary
  const terms = Object.entries(s.words).sort((a, b) => b[1] - a[1])
  const [selected, setWord] = useState('')
  const most = terms.find(([k]) => k === selected) || terms[0]
  const patience = data.models
    .filter((m) => m.name !== '未知模型' && m.latencies >= 3)
    .sort((a, b) => (b.wait ?? 0) - (a.wait ?? 0))[0]
  const peak = data.streak.peak
  return (
    <>
      <div className="pair equal">
        <Panel
          title="你的提问关键词"
          help="本地词表按出现次数统计，限定常用技术词与表达。不会将你的姓名、密钥等自由文本存入词云。"
          extra="wordPanel"
        >
          {terms.length ? (
            <>
              <div className="cloud">
                {terms.slice(0, 30).map(([k, v], i) => (
                  <button
                    onClick={() => setWord(k)}
                    className={most?.[0] === k ? 'on' : ''}
                    title={k + ' · ' + v + ' 次'}
                    key={k}
                    style={{
                      fontSize: Math.round(13 + 19 * Math.sqrt(v / terms[0][1])) + 'px',
                      color: palette[i % 5],
                    }}
                  >
                    {k}
                  </button>
                ))}
              </div>
              <p className="muted">
                「{most[0]}」 出现了 <b>{nf(most[1])}</b> 次
              </p>
            </>
          ) : (
            <Empty>当前提示没有命中本地词表</Empty>
          )}
        </Panel>
        <Panel title="藏在对话里的数字">
          <dl className="rows">
            {[
              ['每输入 1 个字，AI 回复', s.input ? trim(s.output / s.input) + ' 字' : '—'],
              ['回复量折合小说（每本 10 万字）', '约 ' + trim(s.output / 100000) + ' 本'],
              ['提问最多的一天', peak ? peak + ' · ' + nf(data.days.get(peak)!.turns) + ' 轮' : '—'],
              ['零点到清晨 5 点的提示', nf(s.night) + ' 条'],
              ['其中凌晨 3 点到 4 点', nf(s.three) + ' 条'],
              ['最长的连续对话', timeText(s.longest)],
            ].map(([a, b]) => (
              <div key={a}>
                <dt>{a}</dt>
                <dd>{b}</dd>
              </div>
            ))}
          </dl>
        </Panel>
      </div>
      <div className="pair equal">
        <Panel title="口头禅计数" help="按字面匹配，同一条提示中多次出现会分别计数。">
          <div className="phrases">
            {['继续', '修复一下', '还是不行', '重新来', '优化一下', '帮我'].map((k) => (
              <div key={k}>
                <span>“{k}”</span>
                <b>{nf(s.words[k] || 0)} 次</b>
              </div>
            ))}
          </div>
        </Panel>
        <Panel title="个人纪录">
          <dl className="rows">
            <div>
              <dt>最长单条提示</dt>
              <dd>{nf(s.maxPrompt)} 字</dd>
            </div>
            <div>
              <dt>最长单条可见回复</dt>
              <dd>{nf(s.maxBlock)} 字</dd>
            </div>
            <div>
              <dt>最长单轮可见回复</dt>
              <dd>{nf(s.maxReply)} 字</dd>
            </div>
            <div>
              <dt>最深入的会话</dt>
              <dd>{nf(s.maxSession)} 轮</dd>
            </div>
            <div>
              <dt>短问长答</dt>
              <dd>{nf(s.shortLong)} 次</dd>
            </div>
            <div>
              <dt>
                平均等待最久
                <Info text="至少有 3 个可测量轮次。等待时间不能衡量模型优劣或用户的真实耐心。" />
              </dt>
              <dd>{patience ? fmtModel(patience.name) + ' · ' + delay(patience.wait) : '样本不足'}</dd>
            </div>
          </dl>
        </Panel>
      </div>
    </>
  )
}
const badgeIcons = [Sparkles, Feather, BookOpen, MoonStar, Flame, Code2, Zap, Orbit, MessageSquareText]
export function Awards({ data }: Props) {
  const all = awards(data),
    earned = all.filter((a) => a.earned).length
  return (
    <>
      <section className="scene badgesBanner">
        <h2>
          已解锁 <span>{earned}</span> / {all.length} 枚徽章
        </h2>
        <p>按两个客户端的全部可读历史计算。每一个里程碑都有迹可循。</p>
        <div className="badgeLine">
          {all.map((a) => (
            <i key={a.name} style={{ background: a.earned ? a.color : undefined }} />
          ))}
        </div>
      </section>
      <div className="badges">
        {all.map((a, i) => {
          const Icon = badgeIcons[i]
          return (
            <article className={'panel badge ' + (a.earned ? '' : 'locked')} key={a.name}>
              <div className="badgeIcon" style={{ color: a.earned ? a.color : 'var(--muted)' }}>
                <svg viewBox="0 0 80 80" className="badgeShape" aria-hidden>
                  <path
                    d="M36 4 Q40 2 44 4 L69 18 Q73 20 73 25 V55 Q73 60 69 62 L44 76 Q40 78 36 76 L11 62 Q7 60 7 55 V25 Q7 20 11 18Z"
                    fill="currentColor"
                    fillOpacity=".14"
                    stroke="currentColor"
                    strokeWidth="2"
                    strokeOpacity=".55"
                  />
                  <path d="M40 10L66 25V55L40 70L14 55V25Z" stroke="currentColor" fill="none" opacity=".35" />
                </svg>
                <Icon size={30} />
              </div>
              <span className="badgeState">
                {a.earned ? (
                  <>
                    <Check size={14} /> 已达成
                  </>
                ) : (
                  <>
                    <LockKeyhole size={13} /> 未解锁
                  </>
                )}
              </span>
              <h2>{a.name}</h2>
              <p>{a.what}</p>
              <div className="track">
                <i
                  style={{
                    width: percent(Math.min(1, a.value / a.goal)),
                    background: a.earned ? a.color : 'var(--primary)',
                  }}
                />
              </div>
              <small>
                {nf(a.value)} / {nf(a.goal)} {a.unit}
              </small>
            </article>
          )
        })}
      </div>
    </>
  )
}
