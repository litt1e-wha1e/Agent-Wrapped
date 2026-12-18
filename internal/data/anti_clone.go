package data

import (
	"strconv"
	"strings"
)

// A CLI /resume import may retain the step sequence under a new UUID.
// Scope the second key to a completed pair: an identical prompt, or even
// identical prompts in two simultaneous terminals, cannot merge by itself.
func antiPairKey(prompt step, items map[int]step, rest []int) string {
	if strings.TrimSpace(prompt.body) == "" || prompt.unknown {
		return ""
	}
	for _, idx := range rest {
		reply := items[idx]
		if reply.user || reply.excluded {
			break
		}
		if strings.TrimSpace(reply.body) != "" {
			return hash("anti-pair:" + prompt.signature() + ":" + reply.signature())
		}
	}
	return ""
}

func (s step) signature() string {
	return strconv.Itoa(s.index) + ":" + strconv.FormatInt(s.at, 10) + ":" + hash(s.body)
}

func (s step) identify(f Fact, pair string) Fact {
	if pair != "" {
		f.ID += "|" + hash(pair+":"+f.Kind+":"+s.signature())
	}
	return f
}

// The cache keeps only opaque hashes. The primary key covers a given
// conversation and step, including partial mirrors. A second key, when
// available, matches cloned events across the desktop/CLI boundary only.
func antiDuplicate(seen map[string]bool, e Fact) bool {
	if e.Client != Anti && e.Client != AntiCLI {
		return false
	}
	primary, clone, ok := strings.Cut(e.ID, "|")
	if !ok {
		return false
	}
	other := Anti
	if e.Client == Anti {
		other = AntiCLI
	}
	duplicate := seen[primary] || seen[other+clone]
	seen[primary], seen[e.Client+clone] = true, true
	return duplicate
}
