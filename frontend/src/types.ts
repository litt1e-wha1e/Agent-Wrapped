export const FAMILIES = ['Codex', 'Antigravity', 'Claude Code'] as const
export type Family = (typeof FAMILIES)[number]
export const CLIENTS = [
  'Codex',
  'Codex CLI',
  'Antigravity',
  'Antigravity CLI',
  'Claude Code',
  'Claude Code CLI',
  'Codex · 未知端',
  'Antigravity · 未知端',
  'Claude Code · 未知端',
] as const
export type Client = (typeof CLIENTS)[number]
export type Fact = {
  at: number
  client: Client
  thread: string
  turn: string
  model: string
  kind: 'prompt' | 'reply' | 'usage'
  chars: number
  code: number
  tokens?: number
  words?: Record<string, number>
  phase?: string
  approx?: boolean
}
export type Source = {
  name: Family
  files: number
  sessions: number
  indexed: number
  cached: number
  filtered: number
  failed: number
  limited: number
  encrypted: number
  lost: number
  enabled: boolean
  found: boolean
  error?: string
}
export type Settings = {
  codex: boolean
  antigravity: boolean
  claude: boolean
  claudePath: string
  antiCLIPath: string
  codexPath: string
  antiPath: string
  tray: boolean
  auto: number
}
export type Snapshot = {
  events: Fact[]
  sources: Source[]
  updated: number
  settings: Settings
  error?: string
}
export type Changes = { snapshot: Snapshot; keep: number }
export type WatchStatus = {
  state: 'live' | 'waiting' | 'fallback' | 'interval' | 'manual' | 'paused' | 'off' | 'error'
}
export type Range = { from: string; to: string }
export type Progress = { done: number; total: number; name: string }
export type Metric = 'turns' | 'input' | 'output' | 'tokens' | 'minutes' | 'prompts'
export type Page = 'overview' | 'models' | 'activity' | 'insights' | 'awards' | 'wrapped' | 'settings'
export type Filter = Client | 'all' | 'desktop' | 'cli'
export type Scope = { filter: Filter; range: Range; period: string }
export const initial: Snapshot = {
  events: [],
  sources: [],
  updated: 0,
  settings: {
    codex: true,
    antigravity: true,
    claude: true,
    claudePath: '',
    antiCLIPath: '',
    codexPath: '',
    antiPath: '',
    tray: false,
    auto: -1,
  },
}
export interface Backend {
  Read(): Promise<Snapshot>
  LiveStatus?(): Promise<WatchStatus>
  Changes?(since: number): Promise<Changes>
  Scan(force: boolean): Promise<Snapshot>
  Configure(s: Settings): Promise<void>
  ChooseFolder(): Promise<string>
  Clear(): Promise<Snapshot>
  Save(kind: string, payload: string): Promise<string>
}
declare global {
  interface Window {
    go?: { main: { App: Backend } }
    runtime?: {
      EventsOn(name: 'progress', fn: (p: Progress) => void): () => void
      EventsOn(name: 'watch-status', fn: (p: WatchStatus) => void): () => void
      EventsOn(name: 'watch-update', fn: (p: { updated: number }) => void): () => void
      WindowShow: () => void
      WindowSetDarkTheme: () => void
      WindowSetLightTheme: () => void
    }
  }
}
