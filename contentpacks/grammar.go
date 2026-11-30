package contentpacks

import (
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	symbolRe = regexp.MustCompile(`#([a-zA-Z0-9_.\-]+)#`)
	varRe    = regexp.MustCompile(`\{([a-zA-Z0-9_.\-]+)(?:\|([a-zA-Z]+))?\}`)
)

// PhraseBank renders Tracery-style grammar templates (#symbol#) with {var}
// interpolation, context tag filtering (when:), weighted choice, and an LRU
// anti-repetition window so chronicles stay varied and vivid.
type PhraseBank struct {
	mu     sync.Mutex
	pools  map[string][]PhraseEntry
	recent map[string][]string // key -> recently selected templates
}

// NewPhraseBank initializes an empty PhraseBank.
func NewPhraseBank() *PhraseBank {
	return &PhraseBank{
		pools:  make(map[string][]PhraseEntry),
		recent: make(map[string][]string),
	}
}

// Set replaces or appends entries for key.
func (pb *PhraseBank) Set(key string, entries []PhraseEntry, replace bool) {
	pb.mu.Lock()
	defer pb.mu.Unlock()
	if replace || pb.pools[key] == nil {
		cp := make([]PhraseEntry, len(entries))
		copy(cp, entries)
		pb.pools[key] = cp
		return
	}
	pb.pools[key] = append(pb.pools[key], entries...)
}

// HasKey reports whether the phrase bank contains at least one entry for key.
func (pb *PhraseBank) HasKey(key string) bool {
	if pb == nil {
		return false
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	return len(pb.pools[key]) > 0
}

// Keys returns all defined phrase keys in deterministic sorted order.
func (pb *PhraseBank) Keys() []string {
	if pb == nil {
		return nil
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	out := make([]string, 0, len(pb.pools))
	for k := range pb.pools {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Render selects a context-matching entry for key, expands all #symbol# and {var}
// placeholders, and returns (rendered, true). Returns ("", false) if key has no match.
func (pb *PhraseBank) Render(key string, vars, tags map[string]string, rng *rand.Rand) (string, bool) {
	if pb == nil {
		return "", false
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	tpl, ok := pb.pickTemplate(key, tags, rng)
	if !ok {
		return "", false
	}
	return pb.expandDepth(tpl, vars, tags, rng, 0), true
}

// RenderOr renders key or falls back to expanding fallback if key is absent.
func (pb *PhraseBank) RenderOr(key, fallback string, vars, tags map[string]string, rng *rand.Rand) string {
	if s, ok := pb.Render(key, vars, tags, rng); ok {
		return s
	}
	return pb.ExpandText(fallback, vars, tags, rng)
}

// ExpandText expands #symbol# grammar fragments and {var|mod} placeholders in tpl.
func (pb *PhraseBank) ExpandText(tpl string, vars, tags map[string]string, rng *rand.Rand) string {
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	if pb == nil {
		return interpolateVars(tpl, vars)
	}
	return pb.expandDepth(tpl, vars, tags, rng, 0)
}

func (pb *PhraseBank) expandDepth(tpl string, vars, tags map[string]string, rng *rand.Rand, depth int) string {
	cur := tpl
	if depth < 12 && strings.Contains(cur, "#") {
		cur = symbolRe.ReplaceAllStringFunc(cur, func(match string) string {
			sym := match[1 : len(match)-1]
			sub, ok := pb.pickTemplate(sym, tags, rng)
			if !ok {
				return match
			}
			return pb.expandDepth(sub, vars, tags, rng, depth+1)
		})
	}
	return interpolateVars(cur, vars)
}

func (pb *PhraseBank) pickTemplate(key string, tags map[string]string, rng *rand.Rand) (string, bool) {
	pb.mu.Lock()
	defer pb.mu.Unlock()

	all := pb.pools[key]
	if len(all) == 0 {
		return "", false
	}

	// Prefer entries whose `when:` conditions match tags; fall back to unconditional entries.
	var specific, generic []PhraseEntry
	for _, e := range all {
		if len(e.When) == 0 {
			generic = append(generic, e)
		} else if matchesWhen(e.When, tags) {
			specific = append(specific, e)
		}
	}
	cands := specific
	if len(cands) == 0 {
		cands = generic
	}
	if len(cands) == 0 {
		cands = all
	}

	// Anti-repetition LRU filter when multiple candidates are available.
	hist := pb.recent[key]
	filtered := cands
	if len(cands) > 1 && len(hist) > 0 {
		recentSet := make(map[string]bool, len(hist))
		for _, h := range hist {
			recentSet[h] = true
		}
		var fresh []PhraseEntry
		for _, c := range cands {
			if !recentSet[c.Text] {
				fresh = append(fresh, c)
			}
		}
		if len(fresh) > 0 {
			filtered = fresh
		}
	}

	// Weighted pick.
	totalW := 0.0
	for _, c := range filtered {
		w := c.Weight
		if w <= 0 {
			w = 1.0
		}
		totalW += w
	}
	r := rng.Float64() * totalW
	chosen := filtered[len(filtered)-1].Text
	acc := 0.0
	for _, c := range filtered {
		w := c.Weight
		if w <= 0 {
			w = 1.0
		}
		acc += w
		if r <= acc {
			chosen = c.Text
			break
		}
	}

	// Record in LRU window (cap at min(4, len(cands)-1)).
	maxKeep := len(cands) - 1
	if maxKeep > 4 {
		maxKeep = 4
	}
	if maxKeep > 0 {
		hist = append(hist, chosen)
		if len(hist) > maxKeep {
			hist = hist[len(hist)-maxKeep:]
		}
		pb.recent[key] = hist
	}

	return chosen, true
}

func matchesWhen(when map[string][]string, tags map[string]string) bool {
	if len(tags) == 0 {
		return false
	}
	for k, allowed := range when {
		actual, ok := tags[k]
		if !ok {
			return false
		}
		matched := false
		for _, a := range allowed {
			if strings.EqualFold(a, actual) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func interpolateVars(tpl string, vars map[string]string) string {
	if len(vars) == 0 || !strings.Contains(tpl, "{") {
		return tpl
	}
	return varRe.ReplaceAllStringFunc(tpl, func(match string) string {
		parts := varRe.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		val, ok := vars[parts[1]]
		if !ok {
			return match
		}
		if len(parts) >= 3 && parts[2] != "" {
			switch strings.ToLower(parts[2]) {
			case "cap":
				val = capitalizeFirst(val)
			case "lower":
				val = strings.ToLower(val)
			case "upper":
				val = strings.ToUpper(val)
			case "a":
				val = withIndefiniteArticle(val)
			}
		}
		return val
	})
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func withIndefiniteArticle(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return s
	}
	low := strings.ToLower(trimmed)
	if strings.HasPrefix(low, "a ") || strings.HasPrefix(low, "an ") || strings.HasPrefix(low, "the ") {
		return trimmed
	}
	switch low[0] {
	case 'a', 'e', 'i', 'o', 'u':
		return "an " + trimmed
	default:
		return "a " + trimmed
	}
}
