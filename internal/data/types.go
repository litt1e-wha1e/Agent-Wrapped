// Package data translates on-device client logs into content-free, local facts.
package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

const (
	Codex         = "Codex"
	Anti          = "Antigravity"
	CodexCLI      = "Codex CLI"
	CodexUnknown  = "Codex · 未知端"
	AntiCLI       = "Antigravity CLI"
	AntiUnknown   = "Antigravity · 未知端"
	Claude        = "Claude Code"
	ClaudeCLI     = "Claude Code CLI"
	ClaudeUnknown = "Claude Code · 未知端"
)

// ClientFamily groups desktop, terminal and unknown channels for a product.
func ClientFamily(channel string) string {
	switch channel {
	case CodexCLI, CodexUnknown:
		return Codex
	case AntiCLI, AntiUnknown:
		return Anti
	case ClaudeCLI, ClaudeUnknown:
		return Claude
	}
	return channel
}

type Settings struct {
	Codex       bool   `json:"codex"`
	Antigravity bool   `json:"antigravity"`
	Claude      bool   `json:"claude"`
	ClaudePath  string `json:"claudePath"`
	AntiCLIPath string `json:"antiCLIPath"`
	CodexPath   string `json:"codexPath"`
	AntiPath    string `json:"antiPath"`
	Tray        bool   `json:"tray"`
	Auto        int    `json:"auto"`
}

// Auto is -1 for event-driven refresh, 0 for manual refresh or an interval in minutes.
func Defaults() Settings { return Settings{Codex: true, Antigravity: true, Claude: true, Auto: -1} }

// SourcesChanged excludes unrelated display and refresh settings.
func (s Settings) SourcesChanged(other Settings) bool {
	s.Auto, s.Tray = other.Auto, other.Tray
	return s != other
}

type Fact struct {
	At     int64          `json:"at"`
	Client string         `json:"client"`
	Thread string         `json:"thread"`
	Turn   string         `json:"turn"`
	Model  string         `json:"model"`
	Kind   string         `json:"kind"`
	Chars  int            `json:"chars"`
	Code   int            `json:"code"`
	Tokens *int64         `json:"tokens,omitempty"`
	Phase  string         `json:"phase,omitempty"`
	Words  map[string]int `json:"words,omitempty"`
	// ID only crosses the local cache boundary for branch/replay de-duplication.
	ID string `json:"id,omitempty"`
}
type Source struct {
	Name      string `json:"name"`
	Files     int    `json:"files"`
	Sessions  int    `json:"sessions"`
	Indexed   int    `json:"indexed"`
	Cached    int    `json:"cached"`
	Filtered  int    `json:"filtered"`
	Failed    int    `json:"failed"`
	Limited   int    `json:"limited"`
	Encrypted int    `json:"encrypted"`
	Lost      int    `json:"lost"`
	Enabled   bool   `json:"enabled"`
	Found     bool   `json:"found"`
	Error     string `json:"error,omitempty"`
}
type Snapshot struct {
	Events   []Fact   `json:"events"`
	Sources  []Source `json:"sources"`
	Updated  int64    `json:"updated"`
	Settings Settings `json:"settings"`
	Error    string   `json:"error,omitempty"`
}
type Progress struct {
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Name  string `json:"name"`
}
type Result struct {
	Events    []Fact `json:"events,omitempty"`
	Filtered  bool   `json:"filtered,omitempty"`
	Limited   bool   `json:"limited,omitempty"`
	Encrypted bool   `json:"encrypted,omitempty"`
	Lost      int    `json:"lost,omitempty"`
}
type Input struct {
	ID, Client, Channel, File, DB, Full, Transcript, Legacy string
	Priority                                                int
}
type Adapter interface {
	Discover(Settings) (Source, []Input)
	Parse(context.Context, Input) (Result, error)
}

func adapters() []Adapter    { return []Adapter{CodexAdapter{}, AntiAdapter{}, ClaudeAdapter{}} }
func hash(s string) string   { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:12]) }
func validTime(t int64) bool { return t >= 946684800000 && t < 4102444800000 }
func timestamp(s string) int64 {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || !validTime(t.UnixMilli()) {
		return 0
	}
	return t.UnixMilli()
}
func safeModel(s string) string {
	s = strings.TrimSpace(s)
	if len(s) == 0 || len(s) > 112 || !utf8.ValidString(s) {
		return ""
	}
	for i, c := range s {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || (i > 0 && strings.ContainsRune(" -_+./:()[]", c)) {
			continue
		}
		return ""
	}
	if strings.Contains(s, "://") || strings.Contains(s, "..") || strings.HasPrefix(s, "sk-") {
		return ""
	}
	// A parsed model may be a small string slice of a very large JSON record.
	return strings.Clone(s)
}
func fileExists(path string) bool { st, e := os.Lstat(path); return e == nil && st.Mode().IsRegular() }
func isDir(path string) bool      { st, e := os.Stat(path); return e == nil && st.IsDir() }
func inputs(m map[string]Input) []Input {
	a := make([]Input, 0, len(m))
	for _, f := range m {
		a = append(a, f)
	}
	sort.Slice(a, func(i, j int) bool {
		if a[i].Priority != a[j].Priority {
			return a[i].Priority > a[j].Priority
		}
		return a[i].ID < a[j].ID
	})
	return a
}
func homeRoot(child string) string { home, _ := os.UserHomeDir(); return filepath.Join(home, child) }
func chars(s string) int {
	if len(s) == 0 {
		return 0
	}
	n := 0
	it := graphemes.FromString(s)
	for it.Next() {
		n++
	}
	return n
}

// Count the body, not delimiters or a fence's language label. This deliberately
// avoids claiming to detect unmarked code or code embedded in tool invocations.
func codeChars(s string) int {
	if !strings.ContainsAny(s, "`~") {
		return 0
	}
	open := ""
	total := 0
	for line := range strings.SplitAfterSeq(s, "\n") {
		left := strings.TrimLeft(line, " ")
		if len(line)-len(left) <= 3 && (strings.HasPrefix(left, "```") || strings.HasPrefix(left, "~~~")) {
			n := 0
			for n < len(left) && left[n] == left[0] {
				n++
			}
			if open == "" {
				open = left[:n]
				continue
			}
			if strings.HasPrefix(left, open) && strings.TrimSpace(left[n:]) == "" {
				open = ""
				continue
			}
		}
		if open != "" {
			total += chars(line)
			continue
		}
		for len(line) > 0 {
			i := strings.IndexByte(line, '`')
			if i < 0 {
				break
			}
			if i > 0 && line[i-1] == '\\' {
				line = line[i+1:]
				continue
			}
			line = line[i:]
			n := 1
			for n < len(line) && line[n] == '`' {
				n++
			}
			marker := line[:n]
			line = line[n:]
			end := strings.Index(line, marker)
			if end < 0 {
				break
			}
			total += chars(line[:end])
			line = line[end+n:]
		}
	}
	return total
}

// Never persist tokens selected freely from prompts. Only counts for this
// reviewed vocabulary may leave the decoder.
var terms = strings.Fields("继续 修复一下 还是不行 重新来 优化一下 帮我 谢谢 代码 模型 数据 设计 页面 布局 界面 交互 优化 测试 部署 实现 调试 问题 版本 方案 组件 样式 前端 后端 系统 应用 开发 脚本 修改 生成 检查 分析 文件 项目 任务 需求 配置 逻辑 接口 程序 动画 颜色 预览 字体 图片 视频 功能 审查 搜索 对话 效果 文档 请求 失败 重试 报错 错误 导出 运行 编译 构建 仓库 性能 计划 本地 更新 修复 统计 详细 总结 解释 代码库 插件 工具 自动 桌面 安装 完整 对比 原因 参考 链接 确认 合并 重构 教程 中文 格式 绘制 流程 安全 提示词 数据库 服务器 算法 需求 直接 结构 按钮 文本 客户端 打包 打开 历史 可视化 解决 github python typescript react golang javascript api codex claude antigravity bug ui css html prompt agent skill windows mcp json sql docker rust node.js vite vue linux java figma tauri")

func termCounts(s string) map[string]int {
	s = strings.ToLower(s)
	var result map[string]int
	for _, term := range terms {
		if n := termFrequency(s, term); n > 0 {
			if result == nil {
				result = make(map[string]int)
			}
			result[term] = n
		}
	}
	return result
}
func termFrequency(text, term string) int {
	if term[0] >= 128 {
		return strings.Count(text, term)
	}
	// English identifiers need a boundary, while 中文React教程 is valid.
	word := func(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' }
	count := 0
	for start := 0; start < len(text); {
		index := strings.Index(text[start:], term)
		if index < 0 {
			break
		}
		index += start
		end := index + len(term)
		if (index == 0 || !word(text[index-1])) && (end == len(text) || !word(text[end])) {
			count++
		}
		start = end
	}
	return count
}
func message(at int64, role, body, id, phase string) Fact {
	f := Fact{At: at, Kind: role, Chars: chars(body), Code: codeChars(body), ID: hash(id), Phase: strings.Clone(phase)}
	if role == "prompt" {
		f.Words = termCounts(body)
	}
	if f.Code > f.Chars {
		f.Code = f.Chars
	}
	return f
}
func sortFacts(events []Fact) {
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.At != b.At {
			return a.At < b.At
		}
		if a.Kind == b.Kind {
			return false
		}
		if a.Kind == "prompt" {
			return true
		}
		return a.Kind == "reply" && b.Kind == "usage"
	})
}
