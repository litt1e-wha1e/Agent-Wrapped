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

// Bind the entire turn to the first copy of its prompt, in source priority
// order, before sorting by event time. Only the snapshot is rewritten. The
// unmerged cache entries remain usable if an original is later removed.
func mergeAntiCopies(all []Fact) []Fact {
	type owner struct{ client, thread, turn string }
	owners := map[string]owner{}
	matched := false
	for i := range all {
		f := &all[i]
		if f.Kind != "prompt" || (f.Client != Anti && f.Client != AntiCLI) || f.Turn == "" {
			continue
		}
		// Turn already hashes the conversation and user step. Across
		// different UUIDs require a matching pair on the other channel.
		_, clone, paired := strings.Cut(f.ID, "|")
		keep, ok := owners[f.Turn]
		if !ok && paired {
			other := Anti
			if f.Client == Anti {
				other = AntiCLI
			}
			keep, ok = owners[other+clone]
		}
		if ok {
			matched = true
		} else {
			keep = owner{f.Client, f.Thread, f.Turn}
		}
		owners[f.Turn] = keep
		if paired {
			owners[f.Client+clone] = keep
		}
	}
	if !matched {
		return all
	}

	out := all[:0]
	seen := map[string]int{}
	for _, f := range all {
		if keep, ok := owners[f.Turn]; ok && (f.Client == Anti || f.Client == AntiCLI) {
			f.Client, f.Thread, f.Turn = keep.client, keep.thread, keep.turn
			primary, clone, paired := strings.Cut(f.ID, "|")
			index, exists := seen[primary]
			if paired {
				// Scope supplementary facts to the matched pair, preserving
				// unrelated turns and subsequent CLI-only continuations.
				key := f.Turn + "|" + clone
				if !exists {
					index, exists = seen[key]
				}
				if !exists {
					index = len(out)
				}
				seen[key] = index
			}
			if exists {
				seen[primary] = index
				if out[index].Model == "" {
					out[index].Model = f.Model
				}
				continue
			}
			seen[primary] = len(out)
		}
		out = append(out, f)
	}
	return out
}
