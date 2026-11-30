package contentpacks

import (
	"fmt"
	"strings"

	"github.com/Flokey82/go_gens/genstory"
)

// BuiltinEffectOps lists all sandboxed effect operations natively supported by civ2.
var BuiltinEffectOps = map[string]bool{
	"add_stress":           true,
	"add_opinion":          true,
	"grant_gold":           true,
	"add_popularity":       true,
	"add_karma":            true,
	"damage_reputation":    true,
	"boost_reputation":     true,
	"add_epithet":          true,
	"set_epithet":          true,
	"add_trait":            true,
	"remove_trait":         true,
	"add_status":           true,
	"remove_status":        true,
	"set_var":              true,
	"usurp_throne":         true,
	"gain_archenemy":       true,
	"trigger_mental_break": true,
	"record_secret":        true,
	"plant_rumor":          true,
	"spawn_artifact":       true,
	"add_tradition":        true,
	"start_feud":           true,
	"kill_person":          true,
	"imprison_person":      true,
	"release_person":       true,
	"steal_artifact":        true,
	"record_grudge":         true,
	"marry_person":          true,
	"set_obsession":         true,
	"flip_obsession_to_hate": true,
	"schedule_followup":     true,
}

// BuiltinPredicates lists all built-in condition predicates natively supported by civ2.
var BuiltinPredicates = map[string]bool{
	"has_active_war":      true,
	"has_active_plague":   true,
	"has_trade_routes":    true,
	"has_coastal_city":    true,
	"has_recent_festival": true,
	"magic_at_least":      true,
	"min_year":            true,
	"weather_is":          true,
	"recent_disaster":     true,
	"actor_has_trait":     true,
	"target_has_trait":    true,
	"actor_has_status":    true,
	"target_has_status":   true,
	"actor_is_ruler":      true,
	"target_is_ruler":     true,
	"actor_min_stress":    true,
	"target_min_stress":   true,
	"actor_has_grudge":    true,
	"actor_has_vow":       true,
	"actor_has_obsession": true,
	"actor_is_single":     true,
	"target_is_single":    true,
	"city_has_role":       true,
	"culture_has_fungi":   true,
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
	"actor": true, "target": true, "co": true, "city": true, "culture": true,
	"bio": true, "weather": true, "world": true, "house": true,
	"ruin": true, "year": true, "place": true, "drink": true,
	"attire": true, "dish": true, "event": true, "totem": true,
	"motive": true, "grudge": true,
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

	// Build a global symbol & generator map across all loaded packs so disabled packs don't falsely error
	// when referencing core symbols or generators.
	allSymbols := make(map[string][]PhraseEntry)
	allGenerators := make(map[string]GeneratorDef)
	for _, p := range packs {
		for k, pool := range p.Phrases {
			allSymbols[k] = append(allSymbols[k], pool.Entries...)
		}
		for k, gen := range p.Generators {
			allGenerators[k] = gen
		}
	}
	if bundle != nil && bundle.Phrases != nil {
		for _, k := range bundle.Phrases.Keys() {
			if _, ok := allSymbols[k]; !ok {
				allSymbols[k] = nil
			}
		}
	}

	checkTemplateWithLocals := func(packID, file, tpl string, localPools map[string][]string, assignedKeys map[string]bool) {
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
		if strings.Contains(tpl, "[") && strings.Contains(tpl, "]") {
			if toks, err := genstory.ExtractGrammarTokens(tpl); err == nil {
				for _, tok := range toks {
					for _, mod := range tok.Modifiers {
						low := strings.ToLower(strings.TrimSpace(mod))
						if low != "" && low != "cap" {
							if _, ok := genstory.DefaultModifiers[low]; !ok {
								issues = append(issues, LintIssue{
									Severity: "error",
									PackID:   packID,
									File:     file,
									Message:  fmt.Sprintf("unknown genstory modifier :%s in token %s", mod, tok.FullToken),
								})
							}
						}
					}
					bare := strings.TrimSuffix(strings.TrimPrefix(tok.Token, "["), "]")
					hasExplicitPool := bare != tok.Pool
					if hasExplicitPool {
						_, inSym := allSymbols[tok.Pool]
						_, inGen := allGenerators[tok.Pool]
						_, inBuiltin := BuiltinWordPools[tok.Pool]
						inDyn := BuiltinDynamicGenerators[tok.Pool]
						inLocal := localPools != nil && len(localPools[tok.Pool]) > 0
						if !inSym && !inGen && !inBuiltin && !inDyn && !inLocal {
							issues = append(issues, LintIssue{
								Severity: "error",
								PackID:   packID,
								File:     file,
								Message:  fmt.Sprintf("unresolved pool/generator %q in token %s", tok.Pool, tok.FullToken),
							})
						}
					} else {
						// Bare [var]: ok if in assignedKeys, localPools, global pools, generators, or builtins (or follow-up!).
						_ = assignedKeys
					}
				}
			}
		}
	}
	checkTemplate := func(packID, file, tpl string) {
		checkTemplateWithLocals(packID, file, tpl, nil, nil)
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

		// Validate declarative nested generators.
		for gName, gen := range p.Generators {
			file := p.GeneratorFiles[gName]
			if len(gen.Templates) == 0 {
				issues = append(issues, LintIssue{
					Severity: "warning",
					PackID:   pid,
					File:     file,
					Message:  fmt.Sprintf("generator %q has no templates", gName),
				})
			}
			for _, tpl := range gen.Templates {
				checkTemplateWithLocals(pid, file, tpl.Text, gen.Pools, nil)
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
				for _, cond := range out.When {
					if !validPreds[cond.Check] {
						issues = append(issues, LintIssue{
							Severity: "warning", PackID: pid, File: file,
							Message: fmt.Sprintf("storylet %q outcome %q uses unknown condition check %q", st.ID, out.ID, cond.Check),
						})
					}
				}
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
						if timeoutID, _ := eff.Params["on_timeout"].(string); timeoutID != "" && !allStoryletIDs[timeoutID] {
							issues = append(issues, LintIssue{
								Severity: "error", PackID: pid, File: file,
								Message: fmt.Sprintf("storylet %q references unknown on_timeout event %q", st.ID, timeoutID),
							})
						}
						if rawWait, ok := eff.Params["wait_until"].([]any); ok {
							for _, item := range rawWait {
								if mp, ok := item.(map[string]any); ok {
									if chk, _ := mp["check"].(string); chk != "" && !validPreds[chk] {
										issues = append(issues, LintIssue{
											Severity: "warning", PackID: pid, File: file,
											Message: fmt.Sprintf("storylet %q wait_until uses unknown condition check %q", st.ID, chk),
										})
									}
								}
							}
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

		// Collect all actions across loaded packs for static GOAP reachability checks.
		var allActions []ActionDef
		for _, op := range packs {
			allActions = append(allActions, op.Actions...)
		}

		// Validate GOAP goals.
		for _, g := range p.Goals {
			file := g.SourceFile
			if g.ID == "" {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file, Message: "GOAP goal missing required id",
				})
			}
			if !validMagic[g.MinMagic] {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file,
					Message: fmt.Sprintf("GOAP goal %q has invalid magic_min %q", g.ID, g.MinMagic),
				})
			}
			if len(g.Desired) == 0 {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file,
					Message: fmt.Sprintf("GOAP goal %q must define at least one desired fact", g.ID),
				})
			} else if !CheckGoalReachability(g, allActions) {
				issues = append(issues, LintIssue{
					Severity: "warning", PackID: pid, File: file,
					Message: fmt.Sprintf("GOAP goal %q desired facts %v are not reachable from loaded actions", g.ID, g.Desired),
				})
			}
			for _, cond := range g.When {
				if !validPreds[cond.Check] {
					issues = append(issues, LintIssue{
						Severity: "warning", PackID: pid, File: file,
						Message: fmt.Sprintf("GOAP goal %q uses unknown condition check %q", g.ID, cond.Check),
					})
				}
			}
			for _, tpl := range g.MotiveTemplates {
				checkTemplate(pid, file, tpl)
			}
		}

		// Validate GOAP actions.
		validResults := map[string]bool{"": true, "success": true, "messy": true, "failure": true, "abort": true}
		for _, act := range p.Actions {
			file := act.SourceFile
			if act.ID == "" {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file, Message: "GOAP action missing required id",
				})
			}
			if !validMagic[act.MinMagic] {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file,
					Message: fmt.Sprintf("GOAP action %q has invalid magic_min %q", act.ID, act.MinMagic),
				})
			}
			if len(act.Provides) == 0 {
				issues = append(issues, LintIssue{
					Severity: "warning", PackID: pid, File: file,
					Message: fmt.Sprintf("GOAP action %q has no provides facts (planner will never pick it)", act.ID),
				})
			}
			if len(act.Outcomes) == 0 {
				issues = append(issues, LintIssue{
					Severity: "error", PackID: pid, File: file,
					Message: fmt.Sprintf("GOAP action %q must define at least one outcome", act.ID),
				})
			}
			for _, cond := range append(append([]ConditionDef(nil), act.When...), act.WaitUntil...) {
				if !validPreds[cond.Check] {
					issues = append(issues, LintIssue{
						Severity: "warning", PackID: pid, File: file,
						Message: fmt.Sprintf("GOAP action %q uses unknown condition check %q", act.ID, cond.Check),
					})
				}
			}
			for _, out := range act.Outcomes {
				if !validResults[strings.ToLower(strings.TrimSpace(out.Result))] {
					issues = append(issues, LintIssue{
						Severity: "error", PackID: pid, File: file,
						Message: fmt.Sprintf("GOAP action %q outcome %q has invalid result %q", act.ID, out.ID, out.Result),
					})
				}
				for _, cond := range out.When {
					if !validPreds[cond.Check] {
						issues = append(issues, LintIssue{
							Severity: "warning", PackID: pid, File: file,
							Message: fmt.Sprintf("GOAP action %q outcome %q uses unknown condition check %q", act.ID, out.ID, cond.Check),
						})
					}
				}
				if len(out.Text) == 0 {
					issues = append(issues, LintIssue{
						Severity: "error", PackID: pid, File: file,
						Message: fmt.Sprintf("GOAP action %q outcome %q has no text templates", act.ID, out.ID),
					})
				}
				for _, tpl := range out.Text {
					checkTemplate(pid, file, tpl)
				}
				for _, eff := range out.Effects {
					if !validEffects[eff.Op] {
						issues = append(issues, LintIssue{
							Severity: "error", PackID: pid, File: file,
							Message: fmt.Sprintf("GOAP action %q outcome %q uses unknown effect op %q", act.ID, out.ID, eff.Op),
						})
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
