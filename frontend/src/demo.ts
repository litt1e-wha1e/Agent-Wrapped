import { asDate, day, shift } from './stats'
import { FAMILIES, initial, type Client, type Fact, type Snapshot } from './types'
// Development-only UI fixture. Never combined with user data or included in release builds.
export function fixture(today = day()): Snapshot {
  let seed = 4729
  const dice = () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646
  const events: Fact[] = []
  const models = ['gpt-5.4', 'gemini-3.1-pro', 'gpt-5.3-codex', 'claude-opus-4.6']
  for (let i = 399; i >= 0; i--) {
    if (i > 13 && dice() < (i > 210 ? 0.6 : 0.21)) continue
    const n = i < 7 ? [18, 33, 20, 24, 13, 26, 16][i] : Math.ceil(1 + dice() ** 1.5 * 27)
    for (let j = 0; j < n; j++) {
      const date = asDate(shift(today, -i))
      const session = Math.floor(j / 6)
      const offset = 4 + session * 4 + (i % 7)
      date.setHours(offset % 24, (j % 6) * 8, Math.floor(dice() * 29), 0)
      const a = dice(),
        model = models[a < 0.45 ? 0 : a < 0.73 ? 1 : a < 0.91 ? 2 : 3]
      const cli = (session + i) % 3 === 0
      const client: Client = model.includes('gpt')
        ? cli
          ? 'Codex CLI'
          : 'Codex'
        : model.startsWith('claude')
          ? cli
            ? 'Claude Code CLI'
            : 'Claude Code'
          : cli
            ? 'Antigravity CLI'
            : 'Antigravity'
      const thread = i + '.' + session,
        turn = i + '.' + j
      const at = +date
      const base = { at, client, thread, turn, model, code: 0 }
      const chars = Math.round(23 + dice() ** 2 * 210)
      events.push({
        ...base,
        kind: 'prompt',
        chars,
        words: {
          [[
            '继续',
            '优化',
            '模型',
            '代码',
            '接口',
            '设计',
            '测试',
            '页面',
            '修复一下',
            '方案',
            '布局',
            '颜色',
            '版本',
            '数据',
            '实现',
            '开发',
            '渲染',
            '还是不行',
            '重新来',
            '组件',
          ][Math.floor(dice() ** 1.6 * 20)]]: 1,
        },
      })
      const out = Math.round((400 + dice() * 1500) * (1.1 + Math.sin(i * 2.7) * 0.45))
      events.push({
        ...base,
        at: at + 3000 + Math.round(dice() * 6e4),
        kind: 'reply',
        chars: out,
        code: Math.round(out * dice() * 0.65),
      })
      events.push({
        ...base,
        at: at + 66000,
        kind: 'usage',
        chars: 0,
        tokens: Math.round(dice() * 14886 + 1800),
      })
    }
  }
  events.sort((a, b) => a.at - b.at)
  return {
    ...initial,
    events,
    updated: Date.now(),
    sources: FAMILIES.map((name) => {
      const count = new Set(events.filter((e) => e.client.startsWith(name)).map((e) => e.thread)).size
      return {
        name,
        files: count,
        sessions: count,
        indexed: count,
        cached: 0,
        filtered: 0,
        failed: 0,
        limited: 0,
        lost: 0,
        encrypted: 0,
        enabled: true,
        found: true,
      }
    }),
  }
}
