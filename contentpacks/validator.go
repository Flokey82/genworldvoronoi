package contentpacks

import (
	"fmt"
	"strings"
)

// BuiltinEffectOps lists all sandboxed effect operations natively supported by civ2.
var BuiltinEffectOps = map[string]bool{
	"add_stress":        true,
	"add_opinion":       true,
	"grant_gold":        true,
	"add_popularity":    true,
	"add_karma":         true,
	"add_epithet":       true,
	"add_trait":         true,
	"record_secret":     true,
	"plant_rumor":       true,
	"spawn_artifact":    true,
	"add_tradition":     true,
	"start_feud":        true,
	"kill_person":       true,
	"schedule_followup": true,
}

// BuiltinPredicates lists all built-in condition predicates natively supported by civ2.
var BuiltinPredicates = map[string]bool{
	"has_active_war":     true,
	"has_active_plague":  true,
	"has_trade_routes":   true,
	"has_coastal_city":   true,
	"magic_at_least":     true,
	"min_year":           true,
	"actor_has_trait":    true,
	"city_has_role":      true,
	"culture_has_fungi":  true,
}

// KnownTraits lists valid trait names matching geneticshuman (plus friendly aliases).
var KnownTraits = map[string]bool{
	"Aggressive": true, "Brave": true, "Calm": true, "Careful": true,
	"Careless": true, "Content": true, "Cowardly": true, "Craven": true,
	"Kind": true, "Cruel": true, "Ambitious": true, "Deceptive": true,
	"Honest": true, "Paranoid": true, "Trusting": true, "Generous": true,
	"Greedy": true, "Vengeful": true, "Forgiving": true, "Just": true,
	"Arbitrary": true, "Zealous": true, "Cynical": true, "Gregarious": true,
	"Shy": true, "Diligent": true, "Lazy": true, "Patient": true,
	"Impatient": true, "Humble": true, "Proud": true, "Wrathful": true,
}

// KnownVarPrefixes lists valid top-level template placeholder namespaces.
var KnownVarPrefixes = map[string]bool{
	"actor": true, "target": true, "city": true, "culture": true,
	"bio": true, "weather": true, "world": true, "house": true,
	"ruin": true, "year": true, "place": true, "drink": true,
	"attire": true, "dish": true, "event": true, "totem": true,
	"first_msg": true, "last_msg": true,
}

// Validate runs static checks across all loaded packs and the compiled bundle:
// manifest fields, unresolved #symbol# references, symbol cycles, unknown {var}
// prefixes, unknown traits, invalid role kinds, and unrecognized effect/predicate ops.
func Validate(packs []*LoadedPack, bundle *CompiledBundle, extraPredicates, extraEffects []string) []LintIssue {
	var issues []LintIssue

	validEffects := make(map[string]bool, len(BuiltinEffectOps)+len(extraEffects))
	for k := range BuiltinEffectOps {
		validEffects[k] = true
	}
	for _, k := range extraEffects {
		validEffects[k] = true
	}

	validPreds := make(map[string]bool, len(BuiltinPredicates)+len(extraPredicates))
	for k := range BuiltinPredicates {
		validPreds[k] = true
	}
	for _, k := range extraPredicates {
		validPreds[k] = true
	}

	validMagic := map[string]bool{"": true, "None": true, "Subtle": true, "Mythic": true}
	validRoles := map[string]bool{"person": true, "city": true, "culture": true}

	// Build a global symbol map across all loaded packs so disabled packs don't falsely error
	// when referencing core symbols.
	allSymbols := make(map[string][]PhraseEntry)
	for _, p := range packs {
		for k, pool := range p.Phrases {
			allSymbols[k] = append(allSymbols[k], pool.Entries...)
		}
	}
	if bundle != nil && bundle.Phrases != nil {
		for _, k := range bundle.Phrases.Keys() {
			if _, ok := allSymbols[k]; !ok {
				allSymbols[k] = nil
			}
		}
	}

	checkTemplate := func(packID, file, tpl string) {
		for _, m := range symbolRe.FindAllStringSubmatch(tpl, -1) {
			sym := m[1]
			if _, ok := allSymbols[sym]; !ok {
				issues = append(issues, LintIssue{
					Severity: "error",
					PackID:   packID,
					File:     file,
					Message:  fmt.Sprintf("unresolved grammar symbol #%s#", sym),
				})
			}
		}
		for _, m := range varRe.FindAllStringSubmatch(tpl, -1) {
			v := m[1]
			prefix := v
			if dot := strings.IndexByte(v, '.'); dot > 0 {
				prefix = v[:dot]
			}
			if !KnownVarPrefixes[prefix] {
				issues = append(issues, LintIssue{
					Severity: "warning",
					PackID:   packID,
					File:     file,
					Message:  fmt.Sprintf("unrecognized placeholder namespace {%s}", v),
				})
			}
		}
	}

	// Collect all storylet IDs for validating schedule_followup targets.
	allStoryletIDs := make(map[string]bool)
	for _, p := range packs {
		for _, st := range p.Storylets {
			allStoryletIDs[st.ID] = true
		}
	}

	for _, p := range packs {
		pid := p.Manifest.ID
		if !validMagic[p.Manifest.MinMagic] {
			issues = append(issues, LintIssue{
				Severity: "error",
				PackID:   pid,
				File:     "pack.yaml",
				Message:  fmt.Sprintf("invalid magic_min %q (expected None, Subtle, or Mythic)", p.Manifest.MinMagic),
			})
		}

		// Validate phrases.
		for k, pool := range p.Phrases {
			file := p.PhraseFiles[k]
			if len(pool.Entries) == 0 {
				issues = append(issues, LintIssue{
					Severity: "warning",
					PackID:   pid,
					File:     file,
					Message:  fmt.Sprintf("phrase pool %q has no entries", k),
				})
			}
			for _, e := range pool.Entries {
				checkTemplate(pid, file, e.Text)
			}
		}

		// Validate ballads.
		for _, bal := range p.Ballads {
			if len(bal.Verses) == 0 {
				issues = append(issues, LintIssue{
					Severity: "warning",
					PackID:   pid,
					File:     "registries",
					Message:  fmt.Sprintf("ballad %q has no verses", bal.Title),
				})
			}
			for _, v := range bal.Verses {
				checkTemplate(pid, "registries", v)
			}
		}

		// Validate storylets.
		for _, st := range p.Storylets {
			file := st.SourceFile
			if st.ID == "" {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file, Message: "storylet missing required id",
				})
			}
			if !validMagic[st.MinMagic] {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file,
					Message: fmt.Sprintf("storylet %q has invalid magic_min %q", st.ID, st.MinMagic),
				})
			}
			if len(st.Outcomes) == 0 {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file,
					Message: fmt.Sprintf("storylet %q must define at least one outcome", st.ID),
				})
			}
			for _, cond := range st.When {
				if !validPreds[cond.Check] {
					issues = append(issues, LintIssue{
						Severity: "warning", PackID: pid, File: file,
						Message: fmt.Sprintf("storylet %q uses unknown condition check %q", st.ID, cond.Check),
					})
				}
			}
			for roleName, role := range st.Roles {
				if !validRoles[role.Kind] {
					issues = append(issues, LintIssue{
						Severity: "error", PackID: pid, File: file,
						Message: fmt.Sprintf("storylet %q role %q has invalid kind %q", st.ID, roleName, role.Kind),
					})
				}
				for _, tr := range append(append([]string(nil), role.Filter.TraitsAny...), role.Filter.TraitsNone...) {
					if !KnownTraits[tr] {
						issues = append(issues, LintIssue{
							Severity: "warning", PackID: pid, File: file,
							Message: fmt.Sprintf("storylet %q role %q references unknown trait %q", st.ID, roleName, tr),
						})
					}
				}
			}
			for _, out := range st.Outcomes {
				if len(out.Text) == 0 {
					issues = append(issues, LintIssue{
						Severity: "error", PackID: pid, File: file,
						Message: fmt.Sprintf("storylet %q outcome %q has no text templates", st.ID, out.ID),
					})
				}
				for _, tpl := range out.Text {
					checkTemplate(pid, file, tpl)
				}
				for _, eff := range out.Effects {
					if !validEffects[eff.Op] {
						issues = append(issues, LintIssue{
							Severity: "error", PackID: pid, File: file,
							Message: fmt.Sprintf("storylet %q outcome %q uses unknown effect op %q", st.ID, out.ID, eff.Op),
						})
					}
					if eff.Op == "schedule_followup" {
						if targetID, _ := eff.Params["event"].(string); targetID == "" || !allStoryletIDs[targetID] {
							issues = append(issues, LintIssue{
								Severity: "error", PackID: pid, File: file,
								Message: fmt.Sprintf("storylet %q schedules unknown follow-up event %q", st.ID, targetID),
							})
						}
					}
					for _, pv := range eff.Params {
						if s, ok := pv.(string); ok && (strings.Contains(s, "#") || strings.Contains(s, "{")) {
							checkTemplate(pid, file, s)
						}
					}
				}
			}
		}
	}

	// Detect direct/indirect #symbol# cycles.
	visiting := make(map[string]bool)
	visited := make(map[string]bool)
	var checkCycle func(sym string) bool
	checkCycle = func(sym string) bool {
		if visiting[sym] {
			return true
		}
		if visited[sym] {
			return false
		}
		visiting[sym] = true
		for _, e := range allSymbols[sym] {
			for _, m := range symbolRe.FindAllStringSubmatch(e.Text, -1) {
				if checkCycle(m[1]) {
					visiting[sym] = false
					visited[sym] = true
					return true
				}
			}
		}
		visiting[sym] = false
		visited[sym] = true
		return false
	}
	for sym := range allSymbols {
		if !visited[sym] && checkCycle(sym) {
			issues = append(issues, LintIssue{
				Severity: "error",
				PackID:   "compiled",
				File:     "phrases",
				Message:  fmt.Sprintf("cyclic grammar reference involving #%s#", sym),
			})
		}
	}

	return issues
}
