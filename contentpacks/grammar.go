package contentpacks

import (
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/Flokey82/go_gens/genlanguage"
	"github.com/Flokey82/go_gens/genreligion"
	"github.com/Flokey82/go_gens/genstory"
	"github.com/Flokey82/go_gens/genstory/genbooks"
	"github.com/Flokey82/go_gens/genstory/genweapons"
)

var (
	symbolRe = regexp.MustCompile(`#([a-zA-Z0-9_.\-]+)#`)
	varRe    = regexp.MustCompile(`\{([a-zA-Z0-9_.\-]+)(?:\|([a-zA-Z]+))?\}`)
)

// BuiltinWordPools exposes rich word banks directly from go_gens (genlanguage,
// genweapons, genreligion) so any pack can write [pet/animal:a], [mat/material],
// [hue/color], [blade/weapon_type], [adj/adjective], etc. out of the box!
var BuiltinWordPools = map[string][]string{
	"animal":         genlanguage.GenBase[genlanguage.GenBaseAnimal],
	"color":          genlanguage.GenBase[genlanguage.GenBaseColor],
	"adjective":      genlanguage.GenBase[genlanguage.GenBaseAdjective],
	"being":          genlanguage.GenBase[genlanguage.GenBaseBeing],
	"number":         genlanguage.GenBase[genlanguage.GenBaseNumber],
	"genitive":       genlanguage.GenBase[genlanguage.GenBaseGenitive],
	"the_genitive":   genlanguage.GenBase[genlanguage.GenBaseTheGenitive],
	"material":       genweapons.WeaponMaterials,
	"weapon_type":    genweapons.WeaponTypes,
	"weapon_name":    genweapons.WeaponNames,
	"weapon_method":  genweapons.WeaponCreationMethods,
	"weapon_quality": genweapons.WeaponMaterialQualities,
	"weapon_age":     genweapons.WeaponAge,
	"faith_prefix":   genreligion.FaitOfSupremePrefixes,
}

// BuiltinDynamicGenerators lists built-in live procedural generators from go_gens.
var BuiltinDynamicGenerators = map[string]bool{
	"book_title":  true,
	"weapon_desc": true,
}

var (
	builtinBookCfg = genbooks.NewSimpleTitleConfig(genbooks.BookVariantTitles)
)

// PhraseBank renders unified templates supporting:
//  1. genstory/grammar.go tokens: [var/pool:mod1:mod2] and [token:mod] with
//     variable assignment, reuse, fixed overrides, nested sub-generators, and all
//     genstory.DefaultModifiers (:a, :title, :nounplural, :past, :quote, etc.)
//  2. Tracery-style #symbol# recursive expansion with when: filters & LRU anti-repetition
//  3. World context {var|mod} interpolation
type PhraseBank struct {
	mu         sync.Mutex
	pools      map[string][]PhraseEntry
	generators map[string]GeneratorDef
	recent     map[string][]string // key -> recently selected templates
}

// NewPhraseBank initializes an empty PhraseBank.
func NewPhraseBank() *PhraseBank {
	return &PhraseBank{
		pools:      make(map[string][]PhraseEntry),
		generators: make(map[string]GeneratorDef),
		recent:     make(map[string][]string),
	}
}

// Set replaces or appends phrase entries for key.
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

// SetGenerator registers or merges a declarative nested sub-generator.
func (pb *PhraseBank) SetGenerator(name string, def GeneratorDef) {
	pb.mu.Lock()
	defer pb.mu.Unlock()
	existing, exists := pb.generators[name]
	if !exists || def.Replace {
		cp := GeneratorDef{
			Title:        def.Title,
			Alliteration: def.Alliteration,
			Mandatory:    append([]string(nil), def.Mandatory...),
			Templates:    append([]PhraseEntry(nil), def.Templates...),
			Pools:        make(map[string][]string, len(def.Pools)),
		}
		for k, v := range def.Pools {
			cp.Pools[k] = append([]string(nil), v...)
		}
		pb.generators[name] = cp
		return
	}
	// Merge templates & local pools into existing generator.
	existing.Templates = append(existing.Templates, def.Templates...)
	if existing.Pools == nil {
		existing.Pools = make(map[string][]string)
	}
	for k, v := range def.Pools {
		existing.Pools[k] = append(existing.Pools[k], v...)
	}
	if def.Title {
		existing.Title = true
	}
	if def.Alliteration {
		existing.Alliteration = true
	}
	pb.generators[name] = existing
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

// HasGenerator reports whether a nested sub-generator with name is registered.
func (pb *PhraseBank) HasGenerator(name string) bool {
	if pb == nil {
		return false
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	_, ok := pb.generators[name]
	return ok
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

// GeneratorNames returns all registered nested sub-generator names sorted.
func (pb *PhraseBank) GeneratorNames() []string {
	if pb == nil {
		return nil
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	out := make([]string, 0, len(pb.generators)+len(BuiltinDynamicGenerators))
	for k := range pb.generators {
		out = append(out, k)
	}
	for k := range BuiltinDynamicGenerators {
		if _, dup := pb.generators[k]; !dup {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// Render selects a context-matching entry for key, expands all [var/pool:mod],
// #symbol#, and {var} placeholders, and returns (rendered, true).
func (pb *PhraseBank) Render(key string, vars, tags map[string]string, rng *rand.Rand) (string, bool) {
	return pb.RenderWithState(key, vars, tags, nil, rng)
}

// RenderWithState renders key while reading/recording persistent [var] assignments
// in assigned (enabling cross-sentence & multi-stage variable reuse).
func (pb *PhraseBank) RenderWithState(key string, vars, tags, assigned map[string]string, rng *rand.Rand) (string, bool) {
	if pb == nil {
		return "", false
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	if assigned == nil {
		assigned = make(map[string]string)
	}
	tpl, ok := pb.pickTemplate(key, tags, rng)
	if !ok {
		return "", false
	}
	return pb.expandDepth(tpl, vars, tags, assigned, nil, rng, 0), true
}

// RenderOr renders key or falls back to expanding fallback if key is absent.
func (pb *PhraseBank) RenderOr(key, fallback string, vars, tags map[string]string, rng *rand.Rand) string {
	if s, ok := pb.Render(key, vars, tags, rng); ok {
		return s
	}
	return pb.ExpandText(fallback, vars, tags, rng)
}

// RenderGenerator invokes a named nested sub-generator (or built-in go_gens generator),
// inheriting any fixed/previously-assigned tokens in assigned and vars.
func (pb *PhraseBank) RenderGenerator(name string, vars, tags, assigned map[string]string, rng *rand.Rand) (string, bool) {
	if pb == nil {
		return "", false
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	if assigned == nil {
		assigned = make(map[string]string)
	}
	return pb.evalGenerator(name, vars, tags, assigned, rng, 0)
}

// ExpandText expands [var/pool:mod], #symbol#, and {var|mod} placeholders in tpl.
func (pb *PhraseBank) ExpandText(tpl string, vars, tags map[string]string, rng *rand.Rand) string {
	return pb.ExpandWithState(tpl, vars, tags, nil, rng)
}

// ExpandWithState expands tpl while sharing and updating the assigned variable map
// (mirroring genstory.Story.Assigned so any [var/pool] picked is saved for reuse!).
func (pb *PhraseBank) ExpandWithState(tpl string, vars, tags, assigned map[string]string, rng *rand.Rand) string {
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	if assigned == nil {
		assigned = make(map[string]string)
	}
	if pb == nil {
		return interpolateVars(tpl, vars)
	}
	return pb.expandDepth(tpl, vars, tags, assigned, nil, rng, 0)
}

func (pb *PhraseBank) expandDepth(tpl string, vars, tags, assigned map[string]string, localPools map[string][]string, rng *rand.Rand, depth int) string {
	cur := tpl
	if depth >= 14 {
		return interpolateVars(cur, vars)
	}

	// 1. Expand genstory/grammar.go bracket tokens: [var/pool:mod1:mod2] and [token:mod]!
	if strings.Contains(cur, "[") && strings.Contains(cur, "]") {
		if tokens, err := genstory.ExtractGrammarTokens(cur); err == nil && len(tokens) > 0 {
			for _, tok := range tokens {
				val, ok := pb.resolveGrammarToken(tok, vars, tags, assigned, localPools, rng, depth)
				if !ok {
					continue
				}
				val = applyAllModifiers(val, tok.Modifiers)
				cur = strings.Replace(cur, tok.FullToken, val, 1)
			}
		}
	}

	// 2. Expand Tracery #symbol# fragments.
	if strings.Contains(cur, "#") {
		cur = symbolRe.ReplaceAllStringFunc(cur, func(match string) string {
			sym := match[1 : len(match)-1]
			sub, ok := pb.pickTemplate(sym, tags, rng)
			if !ok {
				return match
			}
			return pb.expandDepth(sub, vars, tags, assigned, localPools, rng, depth+1)
		})
	}

	// 3. Interpolate {var|mod} placeholders.
	return interpolateVars(cur, vars)
}

func (pb *PhraseBank) resolveGrammarToken(tok genstory.GrammarToken, vars, tags, assigned map[string]string, localPools map[string][]string, rng *rand.Rand, depth int) (string, bool) {
	bareName := strings.TrimSuffix(strings.TrimPrefix(tok.Token, "["), "]")

	// A. Reuse previously assigned (or explicitly pre-fixed!) variable value.
	if v, ok := assigned[tok.Token]; ok {
		return v, true
	}
	if v, ok := assigned[bareName]; ok {
		return v, true
	}
	// If no explicit /pool alias was given, check live world vars too (e.g. [actor.name], [city.name], [owner]).
	if bareName == tok.Pool {
		if v, ok := vars[bareName]; ok && v != "" {
			return v, true
		}
	}

	// B. Resolve from pool: local generator pools -> nested generators -> phrase pools -> built-in go_gens pools!
	var raw string
	var found bool

	if localPools != nil {
		if lp := localPools[tok.Pool]; len(lp) > 0 {
			raw = lp[rng.Intn(len(lp))]
			found = true
		}
	}
	if !found {
		if genOut, ok := pb.evalGenerator(tok.Pool, vars, tags, assigned, rng, depth+1); ok {
			raw = genOut
			found = true
		}
	}
	if !found {
		if picked, ok := pb.pickTemplate(tok.Pool, tags, rng); ok {
			raw = picked
			found = true
		}
	}
	if !found {
		if bp := BuiltinWordPools[tok.Pool]; len(bp) > 0 {
			raw = bp[rng.Intn(len(bp))]
			found = true
		}
	}
	if !found {
		// Last chance: check vars even if an alias matched a var name.
		if v, ok := vars[tok.Pool]; ok && v != "" {
			raw = v
			found = true
		}
	}
	if !found {
		return "", false
	}

	// Recursively expand any nested tokens inside the selected pool item!
	expanded := pb.expandDepth(raw, vars, tags, assigned, localPools, rng, depth+1)

	// Store the expanded value under both "[var]" and "var" for later reuse in this story / follow-up!
	assigned[tok.Token] = expanded
	assigned[bareName] = expanded
	return expanded, true
}

func (pb *PhraseBank) evalGenerator(name string, vars, tags, assigned map[string]string, rng *rand.Rand, depth int) (string, bool) {
	if depth >= 14 {
		return "", false
	}

	// Check built-in live go_gens generators first if not overridden by a pack generator.
	pb.mu.Lock()
	gen, hasPackGen := pb.generators[name]
	pb.mu.Unlock()

	if !hasPackGen {
		switch name {
		case "book_title":
			tg := genstory.NewTextGenerator(rng)
			var prov []genstory.TokenReplacement
			if p := vars["place"]; p != "" {
				prov = append(prov, genstory.TokenReplacement{Token: genbooks.TokenPlace, Replacement: p})
			}
			if g, err := tg.Generate(prov, builtinBookCfg); err == nil && g != nil && g.Text != "" {
				return g.Text, true
			}
			return "Chronicles of the Forgotten Age", true
		case "weapon_desc":
			tg := genstory.NewTextGenerator(rng)
			var prov []genstory.TokenReplacement
			if a := vars["actor.name"]; a != "" {
				prov = append(prov, genstory.TokenReplacement{Token: genweapons.WeaponTokenSmith, Replacement: a})
			}
			if g, err := tg.Generate(prov, genweapons.WeaponsTextConfig); err == nil && g != nil && g.Text != "" {
				return g.Text, true
			}
			return "an ancient forged blade", true
		default:
			return "", false
		}
	}

	if len(gen.Templates) == 0 {
		return "", false
	}

	// Filter templates: match `when:` tags AND skip templates whose mandatory tokens are missing!
	var specific, generic []PhraseEntry
	for _, entry := range gen.Templates {
		if !generatorTemplateSatisfied(entry.Text, gen.Mandatory, vars, assigned) {
			continue
		}
		if len(entry.When) == 0 {
			generic = append(generic, entry)
		} else if matchesWhen(entry.When, tags) {
			specific = append(specific, entry)
		}
	}
	cands := specific
	if len(cands) == 0 {
		cands = generic
	}
	if len(cands) == 0 {
		cands = gen.Templates
	}

	// Weighted pick from candidate templates.
	totalW := 0.0
	for _, c := range cands {
		w := c.Weight
		if w <= 0 {
			w = 1.0
		}
		totalW += w
	}
	r := rng.Float64() * totalW
	chosen := cands[len(cands)-1].Text
	acc := 0.0
	for _, c := range cands {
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

	// Use a child assignment scope seeded with parent assigned values so inner
	// anonymous tokens (like [adj] inside shop_name) don't collide with outer tokens,
	// while explicit pre-assigned values (like [owner] or [hue]) flow right in!
	subAssigned := make(map[string]string, len(assigned))
	for k, v := range assigned {
		subAssigned[k] = v
	}

	// Support optional alliteration across consecutive tokens inside a generator!
	var res string
	if gen.Alliteration && strings.Contains(chosen, "[") {
		res = pb.expandAlliterative(chosen, vars, tags, subAssigned, gen.Pools, rng, depth+1)
	} else {
		res = pb.expandDepth(chosen, vars, tags, subAssigned, gen.Pools, rng, depth+1)
	}

	if gen.Title {
		res = strings.Title(res)
	}
	return res, true
}

func (pb *PhraseBank) expandAlliterative(tpl string, vars, tags, assigned map[string]string, localPools map[string][]string, rng *rand.Rand, depth int) string {
	tokens, err := genstory.ExtractGrammarTokens(tpl)
	if err != nil || len(tokens) == 0 {
		return pb.expandDepth(tpl, vars, tags, assigned, localPools, rng, depth)
	}
	cur := tpl
	var targetLetter byte
	for _, tok := range tokens {
		var val string
		var ok bool
		if targetLetter != 0 {
			// Try up to 12 draws from local or builtin pool for a matching starting letter!
			var pool []string
			if localPools != nil {
				pool = localPools[tok.Pool]
			}
			if len(pool) == 0 {
				pool = BuiltinWordPools[tok.Pool]
			}
			if len(pool) > 0 {
				for _, idx := range rng.Perm(len(pool)) {
					cand := strings.TrimSpace(pool[idx])
					if cand != "" && strings.ToLower(cand[:1])[0] == targetLetter {
						val = pb.expandDepth(cand, vars, tags, assigned, localPools, rng, depth+1)
						ok = true
						break
					}
				}
			}
		}
		if !ok {
			val, ok = pb.resolveGrammarToken(tok, vars, tags, assigned, localPools, rng, depth)
		}
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(val)
		if targetLetter == 0 && trimmed != "" {
			targetLetter = strings.ToLower(trimmed[:1])[0]
		}
		val = applyAllModifiers(val, tok.Modifiers)
		cur = strings.Replace(cur, tok.FullToken, val, 1)
	}
	return pb.expandDepth(cur, vars, tags, assigned, localPools, rng, depth+1)
}

func generatorTemplateSatisfied(tpl string, mandatory []string, vars, assigned map[string]string) bool {
	if len(mandatory) == 0 {
		return true
	}
	mandSet := make(map[string]bool, len(mandatory))
	for _, m := range mandatory {
		m = strings.TrimSuffix(strings.TrimPrefix(m, "["), "]")
		mandSet[m] = true
	}
	tokens, err := genstory.ExtractGrammarTokens(tpl)
	if err != nil {
		return true
	}
	for _, tok := range tokens {
		bare := strings.TrimSuffix(strings.TrimPrefix(tok.Token, "["), "]")
		if mandSet[bare] {
			if _, ok := assigned[tok.Token]; ok {
				continue
			}
			if _, ok := assigned[bare]; ok {
				continue
			}
			if v, ok := vars[bare]; ok && v != "" {
				continue
			}
			return false
		}
	}
	return true
}

func applyAllModifiers(s string, mods []string) string {
	for _, m := range mods {
		low := strings.ToLower(strings.TrimSpace(m))
		if fn, ok := genstory.DefaultModifiers[low]; ok {
			s = fn(s)
			continue
		}
		switch low {
		case "cap":
			s = capitalizeFirst(s)
		}
	}
	return s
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
			val = applyAllModifiers(val, []string{parts[2]})
		}
		return val
	})
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return genlanguage.Capitalize(s)
}
