package civ2

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Flokey82/genetics/geneticshuman"
	"github.com/Flokey82/genworldvoronoi/contentpacks"
)

const (
	maxActiveGOAPArcs  = 6
	maxArchivedGOAPArcs = 60
)

// PlanStepRecord records one executed or pending step in a character's dynamic GOAP plan graph.
type PlanStepRecord struct {
	ActionID  string `json:"action_id"`
	Title     string `json:"title"`
	Status    string `json:"status"` // "succeeded", "messy", "failed", "waiting", "disrupted"
	OutcomeID string `json:"outcome_id,omitempty"`
	Message   string `json:"message,omitempty"`
	Year      int64  `json:"year"`
	EventID   int    `json:"event_id,omitempty"`
}

// GOAPArc represents a character's dynamic Goal-Oriented Action Planning story arc,
// including its live symbolic blackboard, replanned detours, co-conspirators, and
// cross-scheme collision history.
type GOAPArc struct {
	ID                 int               `json:"id"`
	GoalID             string            `json:"goal_id"`
	GoalTitle          string            `json:"goal_title"`
	ActorID            int               `json:"actor_id"`
	ActorName          string            `json:"actor_name"`
	TargetID           int               `json:"target_id,omitempty"`
	TargetName         string            `json:"target_name,omitempty"`
	CityID             int               `json:"city_id,omitempty"`
	CityName           string            `json:"city_name,omitempty"`
	RegionID           int               `json:"region_id"`
	CoConspiratorIDs   []int             `json:"co_conspirator_ids,omitempty"`
	CoConspiratorNames []string          `json:"co_conspirator_names,omitempty"`
	Motive             string            `json:"motive"`
	Status             string            `json:"status"` // "Active", "Succeeded", "Failed", "Disrupted", "Abandoned"
	Facts              map[string]bool   `json:"facts,omitempty"`
	Assigned           map[string]string `json:"assigned,omitempty"`
	FailedActionIDs    []string          `json:"failed_action_ids,omitempty"`
	Replans            int               `json:"replans,omitempty"`
	MaxReplans         int               `json:"max_replans,omitempty"`
	PlannedQueue       []string          `json:"planned_queue,omitempty"`
	PlannedTitles      []string          `json:"planned_titles,omitempty"`
	WaitingSinceYear   int64             `json:"waiting_since_year,omitempty"`
	Steps              []PlanStepRecord  `json:"steps,omitempty"`
	StartYear          int64             `json:"start_year"`
	EndYear            int64             `json:"end_year,omitempty"`
	CauseEventID       int               `json:"cause_event_id,omitempty"`
	PubliclyExposed    bool              `json:"publicly_exposed,omitempty"`
	ExposureNote       string            `json:"exposure_note,omitempty"`
}

func storyTitle(ctx *StoryletContext) string {
	if ctx != nil && ctx.Storylet != nil && ctx.Storylet.Title != "" {
		return ctx.Storylet.Title
	}
	if ctx != nil && ctx.Assigned != nil {
		if t := ctx.Assigned["goal_title"]; t != "" {
			return t
		}
	}
	return "Emergent Scheme"
}

func (m *Civ) addVow(p *Person, kind VowKind, targetRef ObjectReference, targetName, desc string) {
	if p == nil || p.Dead() {
		return
	}
	for _, v := range p.Vows {
		if v != nil && v.ResolvedYear == 0 && v.Kind == kind && v.TargetRef == targetRef {
			return
		}
	}
	p.Vows = append(p.Vows, &Vow{
		Kind:        kind,
		TargetRef:   targetRef,
		TargetName:  targetName,
		Description: desc,
		SwornYear:   m.Geo.Calendar.GetYear(),
	})
}

// tickGOAP advances active character GOAP plan graphs and occasionally lets
// motivated notables adopt new multi-step Goals.
func (m *Civ) tickGOAP() {
	b := m.PackBundle()
	if b == nil || len(b.Goals) == 0 || len(b.Actions) == 0 || len(m.People) == 0 {
		return
	}

	// 1. Advance all active GOAP arcs (snapshot list in case disruption/completion modifies slice).
	activeCount := 0
	for _, arc := range m.GOAPArcs {
		if arc == nil || arc.Status != "Active" {
			continue
		}
		m.advanceGOAPArc(arc, b)
		if arc.Status == "Active" {
			activeCount++
		}
	}

	// 2. Periodically adopt a new GOAP goal if under spotlight cap (~30% per year).
	if activeCount < maxActiveGOAPArcs && m.Rand.Float64() < 0.30 {
		m.tryAdoptNewGOAPArc(b)
	}

	// Keep historical archive bounded while preserving all active arcs.
	if len(m.GOAPArcs) > maxArchivedGOAPArcs {
		var kept []*GOAPArc
		completed := 0
		for i := len(m.GOAPArcs) - 1; i >= 0; i-- {
			arc := m.GOAPArcs[i]
			if arc.Status == "Active" || completed < maxArchivedGOAPArcs-maxActiveGOAPArcs {
				kept = append(kept, arc)
				if arc.Status != "Active" {
					completed++
				}
			}
		}
		for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
			kept[i], kept[j] = kept[j], kept[i]
		}
		m.GOAPArcs = kept
	}
}

func (m *Civ) hasActiveGOAPArc(personID int) bool {
	for _, arc := range m.GOAPArcs {
		if arc != nil && arc.Status == "Active" && arc.ActorID == personID {
			return true
		}
	}
	return false
}

func (m *Civ) tryAdoptNewGOAPArc(b *contentpacks.CompiledBundle) *GOAPArc {
	curYear := m.Geo.Calendar.GetYear()
	// Sample up to 16 living adult non-imprisoned notables without an active GOAP arc.
	var candidates []*Person
	for _, p := range m.People {
		if p == nil || p.Dead() || p.Age < ageOfAdulthood {
			continue
		}
		if p.HasStatus("imprisoned", curYear) || m.hasActiveGOAPArc(p.ID) {
			continue
		}
		candidates = append(candidates, p)
	}
	if len(candidates) == 0 {
		return nil
	}
	m.Rand.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})
	if len(candidates) > 12 {
		candidates = candidates[:12]
	}

	type goalCand struct {
		actor  *Person
		target *Person
		city   *City
		goal   *contentpacks.GoalDef
		score  float64
	}
	var best []goalCand
	totalScore := 0.0

	for _, actor := range candidates {
		city := actor.City
		if city == nil {
			city = m.Cities.Get(actor.Region)
		}
		if city == nil {
			continue
		}
		for i := range b.Goals {
			g := &b.Goals[i]
			if !m.magicAtLeast(g.MinMagic) {
				continue
			}
			if !m.matchesPersonFilter(actor, g.ActorFilter) {
				continue
			}
			target := m.bindGOAPTarget(actor, city, g.TargetRole)
			if g.TargetRole != "" && g.TargetRole != "none" && target == nil {
				continue
			}
			ctx := m.makeGOAPContext(actor, target, nil, city, nil, nil)
			if len(g.When) > 0 && !m.evaluateConditions(g.When, ctx) {
				continue
			}
			// Skip if goal is already satisfied!
			facts := m.buildPersonFactSet(actor, target, city, nil)
			if facts.Satisfies(g.Desired) {
				continue
			}
			score := g.Priority
			if score <= 0 {
				score = 10
			}
			for _, pm := range g.PriorityModifiers {
				if pm.Mult > 0 && m.evalWeightMod(pm.If, ctx) {
					score *= pm.Mult
				}
			}
			if score <= 0.1 {
				continue
			}
			best = append(best, goalCand{actor: actor, target: target, city: city, goal: g, score: score})
			totalScore += score
		}
	}
	if len(best) == 0 || totalScore <= 0 {
		return nil
	}
	// Weighted draw among candidate (actor, goal) pairs.
	r := m.Rand.Float64() * totalScore
	acc := 0.0
	chosen := best[len(best)-1]
	for _, gc := range best {
		acc += gc.score
		if r <= acc {
			chosen = gc
			break
		}
	}
	return m.StartGOAPArc(chosen.actor, chosen.target, chosen.city, chosen.goal)
}

// StartGOAPArc plans and activates a dynamic multi-step GOAP arc for actor toward goal.
// Returns nil if no valid Action plan exists from actor's current state.
func (m *Civ) StartGOAPArc(actor, target *Person, city *City, goal *contentpacks.GoalDef) *GOAPArc {
	b := m.PackBundle()
	if b == nil || actor == nil || actor.Dead() || goal == nil {
		return nil
	}
	if city == nil {
		city = actor.City
		if city == nil {
			city = m.Cities.Get(actor.Region)
		}
	}
	if target == nil && goal.TargetRole != "" && goal.TargetRole != "none" {
		target = m.bindGOAPTarget(actor, city, goal.TargetRole)
	}

	curYear := m.Geo.Calendar.GetYear()
	assigned := map[string]string{
		"actor":      actor.Name(),
		"[actor]":    actor.Name(),
		"owner":      actor.FirstName,
		"[owner]":    actor.FirstName,
		"goal_title": goal.Title,
	}
	if target != nil {
		assigned["target"] = target.Name()
		assigned["[target]"] = target.Name()
	}
	if city != nil {
		assigned["city"] = city.Name
		assigned["[city]"] = city.Name
	}

	ctx := m.makeGOAPContext(actor, target, nil, city, assigned, nil)
	// Evaluate goal assign: rules in deterministic order (e.g. grudge_item: "[animal]").
	if len(goal.Assign) > 0 {
		keys := make([]string, 0, len(goal.Assign))
		for k := range goal.Assign {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			val := b.Phrases.ExpandWithState(goal.Assign[k], ctx.Vars, ctx.Tags, assigned, m.Rand)
			clean := strings.TrimSuffix(strings.TrimPrefix(k, "["), "]")
			assigned[clean] = val
			assigned["["+clean+"]"] = val
		}
	}

	// Build expressive motive from existing Grudge / Vow / goal templates!
	motive := m.buildGOAPMotive(actor, target, goal, ctx, b)
	ctx.Vars["motive"] = motive
	ctx.Vars["grudge"] = motive
	assigned["motive"] = motive
	assigned["[motive]"] = motive

	startFacts := m.buildPersonFactSet(actor, target, city, nil)
	plan := m.planGOAPForContext(startFacts, goal.Desired, b.Actions, ctx, nil)
	if !plan.Found || len(plan.Actions) == 0 {
		return nil
	}

	m.nextGOAPArcID++
	arc := &GOAPArc{
		ID:         m.nextGOAPArcID,
		GoalID:     goal.ID,
		GoalTitle:  goal.Title,
		ActorID:    actor.ID,
		ActorName:  actor.Name(),
		RegionID:   actor.Region,
		Motive:     motive,
		Status:     "Active",
		Facts:      make(map[string]bool),
		Assigned:   assigned,
		MaxReplans: 2,
		StartYear:  curYear,
	}
	if target != nil {
		arc.TargetID = target.ID
		arc.TargetName = target.Name()
	}
	if city != nil {
		arc.CityID = city.ID
		arc.CityName = city.Name
		arc.RegionID = city.ID
	}
	for _, act := range plan.Actions {
		arc.PlannedQueue = append(arc.PlannedQueue, act.ID)
		arc.PlannedTitles = append(arc.PlannedTitles, act.Title)
	}

	// Record opening causal seed event!
	var parts []ObjectReference
	parts = append(parts, actor.Ref())
	if target != nil {
		parts = append(parts, target.Ref())
	}
	if city != nil {
		parts = append(parts, city.Ref())
	}
	startMsg := fmt.Sprintf("%s set out on a scheme (%s) in %s: %s.", actor.Name(), goal.Title, arc.CityName, motive)
	ev := m.History.AddCausalEvent("goap_start", startMsg, actor.Ref(), EventMeta{
		Participants: parts,
		RegionID:     arc.RegionID,
		Tags:         append([]string{"goap", "plan"}, goal.Tags...),
		DramaWeight:  goal.DramaWeight,
	})
	arc.CauseEventID = ev.EventID
	m.GOAPArcs = append(m.GOAPArcs, arc)
	return arc
}

func (m *Civ) buildGOAPMotive(actor, target *Person, goal *contentpacks.GoalDef, ctx *StoryletContext, b *contentpacks.CompiledBundle) string {
	// 1. Check real personal grudges against target first!
	if target != nil {
		for _, g := range actor.Grudges {
			if g.AgainstID == target.ID && g.Reason != "" {
				return fmt.Sprintf("revenge against %s (%s)", target.Name(), g.Reason)
			}
		}
		for _, v := range actor.Vows {
			if v != nil && v.ResolvedYear == 0 && v.TargetRef == target.Ref() && v.Description != "" {
				return v.Description
			}
		}
	}
	if len(goal.MotiveTemplates) > 0 {
		tpl := goal.MotiveTemplates[m.Rand.Intn(len(goal.MotiveTemplates))]
		return b.Phrases.ExpandWithState(tpl, ctx.Vars, ctx.Tags, ctx.Assigned, m.Rand)
	}
	if goal.Description != "" {
		return goal.Description
	}
	return goal.Title
}

func (m *Civ) bindGOAPTarget(actor *Person, city *City, targetRole string) *Person {
	switch targetRole {
	case "", "none":
		return nil
	case "ruler":
		if city != nil {
			if r := entityLeader(city); r != nil && !r.Dead() && r != actor {
				return r
			}
		}
		return nil
	case "beloved":
		// 1. Prefer existing romantic Love/Obsession target if alive!
		if obs := actor.TopObsession(); obs != nil {
			if p := m.findPersonByID(obs.TargetID); p != nil && !p.Dead() && p != actor {
				return p
			}
		}
		// 2. Otherwise pick an eligible unrelated living adult in the same city or culture!
		var fallback *Person
		for _, p := range m.People {
			if p == nil || p == actor || p.Dead() || p.Age < ageOfAdulthood || p.Spouse != nil || isRelated(actor, p) {
				continue
			}
			if p.Gender() == actor.Gender() {
				continue
			}
			if p.City == city {
				return p
			}
			if fallback == nil {
				fallback = p
			}
		}
		return fallback
	case "thief", "rival":
		// 1. Prefer highest-severity living grudge target!
		if g := actor.TopGrudge(); g != nil {
			if p := m.findPersonByID(g.AgainstID); p != nil && !p.Dead() && p != actor {
				return p
			}
		}
		// 2. Check active Vows with a person target!
		for _, v := range actor.Vows {
			if v != nil && v.ResolvedYear == 0 && v.TargetRef.Type == ObjectTypePerson {
				if p := m.findPersonByID(v.TargetRef.ID); p != nil && !p.Dead() && p != actor {
					return p
				}
			}
		}
		// 3. Fall back to nemesis or a rival notable in the realm.
		if actor.Opinions != nil {
			if nem := actor.Opinions.GetNemesis(); nem != nil && !nem.Dead() && nem != actor {
				return nem
			}
		}
		var fallback *Person
		for _, p := range m.People {
			if p != nil && p != actor && !p.Dead() && p.Age >= ageOfAdulthood {
				if p.City == city {
					return p
				}
				if fallback == nil {
					fallback = p
				}
			}
		}
		return fallback
	default:
		return nil
	}
}

func (m *Civ) buildPersonFactSet(actor, target *Person, city *City, blackboard map[string]bool) contentpacks.FactSet {
	fs := make(contentpacks.FactSet)
	for k, v := range blackboard {
		if v {
			fs[k] = true
		}
	}
	curY := m.Geo.Calendar.GetYear()
	if city != nil {
		fs["in_city"] = true
		if m.isRegionCoastal(city.ID) {
			fs["in_coastal_city"] = true
		}
		if m.cityHasCourtRole(city, "Physician") {
			fs["city_has_physician"] = true
		}
	}
	if actor != nil {
		if actor.Gold >= 80 {
			fs["has_gold"] = true
		}
		if len(actor.Artifacts) > 0 {
			fs["has_heirloom"] = true
		}
		if m.isPersonRuler(actor) {
			fs["is_ruler"] = true
		}
		for _, st := range actor.Statuses {
			if st.ExpiresYear == 0 || curY <= st.ExpiresYear {
				fs["status:"+strings.ToLower(st.Tag)] = true
			}
		}
	}
	if target != nil && !target.Dead() {
		fs["has_target"] = true
		if len(target.Artifacts) > 0 {
			fs["target_has_artifact"] = true
		}
	}
	return fs
}

func (m *Civ) planGOAPForContext(start contentpacks.FactSet, desired []string, actions []contentpacks.ActionDef, ctx *StoryletContext, forbidden map[string]bool) contentpacks.PlanResult {
	return contentpacks.PlanGOAP(start, desired, actions, contentpacks.PlanOptions{
		MaxDepth:         6,
		MaxExpansions:    256,
		ForbiddenActions: forbidden,
		CostFn: func(a *contentpacks.ActionDef) float64 {
			if !m.magicAtLeast(a.MinMagic) {
				return math.Inf(1)
			}
			if len(a.When) > 0 && !m.evaluateConditions(a.When, ctx) {
				return math.Inf(1)
			}
			cost := a.BaseCost
			if cost <= 0 {
				cost = 5.0
			}
			for _, cm := range a.CostModifiers {
				if cm.Mult > 0 && m.evalWeightMod(cm.If, ctx) {
					cost *= cm.Mult
				}
			}
			return cost
		},
	})
}

func (m *Civ) makeGOAPContext(actor, target, co *Person, city *City, assigned map[string]string, goal *contentpacks.GoalDef) *StoryletContext {
	regID := 0
	if city != nil {
		regID = city.ID
	} else if actor != nil {
		regID = actor.Region
	}
	ctx := &StoryletContext{
		People:   make(map[string]*Person),
		Cities:   make(map[string]*City),
		Cultures: make(map[string]*Culture),
		RegionID: regID,
		Assigned: assigned,
	}
	if ctx.Assigned == nil {
		ctx.Assigned = make(map[string]string)
	}
	if actor != nil {
		ctx.People["actor"] = actor
	}
	if target != nil {
		ctx.People["target"] = target
	}
	if co != nil {
		ctx.People["co"] = co
	}
	if city != nil {
		ctx.Cities["city"] = city
	}
	ctx.Vars = m.buildTemplateVars(actor, target, city, regID)
	if co != nil {
		ctx.Vars["co.name"] = co.Name()
		ctx.Vars["co.first_name"] = co.FirstName
	}
	ctx.Tags = m.buildTemplateTags(regID, "")
	if goal != nil {
		ctx.Assigned["goal_title"] = goal.Title
	}
	return ctx
}

// advanceGOAPArc executes the next planned step in arc (or waits on WaitUntil, or replans on failure!).
func (m *Civ) advanceGOAPArc(arc *GOAPArc, b *contentpacks.CompiledBundle) {
	curYear := m.Geo.Calendar.GetYear()
	actor := m.findPersonByID(arc.ActorID)
	if actor == nil || actor.Dead() || actor.HasStatus("imprisoned", curYear) {
		arc.Status = "Disrupted"
		arc.EndYear = curYear
		return
	}
	goal := b.GoalsByID[arc.GoalID]
	if goal == nil {
		arc.Status = "Abandoned"
		arc.EndYear = curYear
		return
	}
	var target *Person
	if arc.TargetID > 0 {
		target = m.findPersonByID(arc.TargetID)
		if target == nil || target.Dead() {
			arc.Status = "Disrupted"
			arc.EndYear = curYear
			return
		}
	}
	city := m.Cities.Get(arc.CityID)
	if city == nil {
		city = actor.City
	}
	var co *Person
	for _, cid := range arc.CoConspiratorIDs {
		if p := m.findPersonByID(cid); p != nil && !p.Dead() && !p.HasStatus("imprisoned", curYear) {
			co = p
			break
		}
	}

	ctx := m.makeGOAPContext(actor, target, co, city, arc.Assigned, goal)
	ctx.CauseEventID = arc.CauseEventID
	ctx.Vars["motive"] = arc.Motive
	ctx.Vars["grudge"] = arc.Motive

	// Check if goal is already satisfied!
	liveFacts := m.buildPersonFactSet(actor, target, city, arc.Facts)
	if liveFacts.Satisfies(goal.Desired) {
		arc.Status = "Succeeded"
		arc.EndYear = curYear
		arc.PlannedQueue = nil
		arc.PlannedTitles = nil
		return
	}

	if len(arc.PlannedQueue) == 0 {
		if !m.replanGOAPArc(arc, actor, target, city, goal, ctx, b) {
			arc.Status = "Abandoned"
			arc.EndYear = curYear
		}
		return
	}

	actID := arc.PlannedQueue[0]
	act := b.ActionsByID[actID]
	if act == nil {
		arc.PlannedQueue = arc.PlannedQueue[1:]
		if len(arc.PlannedTitles) > 0 {
			arc.PlannedTitles = arc.PlannedTitles[1:]
		}
		return
	}

	// Verify symbolic preconditions still hold; if world state changed, replan immediately!
	if !liveFacts.Satisfies(act.Requires) {
		if !m.replanGOAPArc(arc, actor, target, city, goal, ctx, b) {
			arc.Status = "Failed"
			arc.EndYear = curYear
		}
		return
	}

	// Patient wait_until check on the current action!
	if len(act.WaitUntil) > 0 && !m.evaluateConditions(act.WaitUntil, ctx) {
		if arc.WaitingSinceYear == 0 {
			arc.WaitingSinceYear = curYear
		}
		maxW := act.MaxWaitYears
		if maxW <= 0 {
			maxW = 5
		}
		if int(curYear-arc.WaitingSinceYear) < maxW {
			return // Still patiently waiting for the right moment!
		}
		// Timed out waiting — mark failed & replan!
		arc.WaitingSinceYear = 0
		arc.FailedActionIDs = append(arc.FailedActionIDs, act.ID)
		arc.Steps = append(arc.Steps, PlanStepRecord{
			ActionID: act.ID,
			Title:    act.Title,
			Status:   "failed",
			Message:  fmt.Sprintf("%s waited too long for the right moment to %s and had to rethink the plan.", actor.Name(), strings.ToLower(act.Title)),
			Year:     curYear,
		})
		if !m.replanGOAPArc(arc, actor, target, city, goal, ctx, b) {
			arc.Status = "Abandoned"
			arc.EndYear = curYear
		}
		return
	}
	arc.WaitingSinceYear = 0

	// Recruit a co-conspirator if this action requests one!
	if act.RecruitsCoConspirator && co == nil {
		if rec := m.recruitGOAPCoConspirator(actor, target, city, curYear); rec != nil {
			co = rec
			ctx.People["co"] = co
			ctx.Vars["co.name"] = co.Name()
			ctx.Vars["co.first_name"] = co.FirstName
			arc.CoConspiratorIDs = append(arc.CoConspiratorIDs, co.ID)
			arc.CoConspiratorNames = append(arc.CoConspiratorNames, co.Name())
		}
	}

	// Pre-evaluate action assign: tokens.
	if len(act.Assign) > 0 {
		aKeys := make([]string, 0, len(act.Assign))
		for k := range act.Assign {
			aKeys = append(aKeys, k)
		}
		sort.Strings(aKeys)
		for _, k := range aKeys {
			val := b.Phrases.ExpandWithState(act.Assign[k], ctx.Vars, ctx.Tags, arc.Assigned, m.Rand)
			clean := strings.TrimSuffix(strings.TrimPrefix(k, "["), "]")
			arc.Assigned[clean] = val
			arc.Assigned["["+clean+"]"] = val
		}
	}

	// Pick conditional branching outcome (reusing exact Storylet branching rules!).
	chosen, ok := m.pickBranchingOutcome(act.Outcomes, ctx)
	if !ok {
		arc.PlannedQueue = arc.PlannedQueue[1:]
		if len(arc.PlannedTitles) > 0 {
			arc.PlannedTitles = arc.PlannedTitles[1:]
		}
		return
	}

	if chosen.Tone != "" {
		ctx.Tags["tone"] = chosen.Tone
	}
	tpl := chosen.Text[m.Rand.Intn(len(chosen.Text))]
	msg := b.Phrases.ExpandWithState(tpl, ctx.Vars, ctx.Tags, arc.Assigned, m.Rand)

	var parts []ObjectReference
	parts = append(parts, actor.Ref())
	if target != nil {
		parts = append(parts, target.Ref())
	}
	if co != nil {
		parts = append(parts, co.Ref())
	}
	if city != nil {
		parts = append(parts, city.Ref())
	}
	evType := chosen.EventType
	if evType == "" {
		evType = "goap_step"
	}
	tags := append([]string{"goap"}, act.Tags...)
	tags = append(tags, chosen.Tags...)
	ev := m.History.AddCausalEvent(evType, msg, actor.Ref(), EventMeta{
		Participants: parts,
		RegionID:     arc.RegionID,
		CauseEventID: arc.CauseEventID,
		Tags:         tags,
		DramaWeight:  act.DramaWeight,
	})
	arc.CauseEventID = ev.EventID

	// Execute outcome effects (note: may kill/imprison actor or target, triggering collisions!).
	for _, eff := range chosen.Effects {
		m.applyStoryletEffect(eff, ctx, b, ev.EventID)
	}

	resKind := strings.ToLower(strings.TrimSpace(chosen.Result))
	if resKind == "" {
		resKind = "success"
	}

	stepRec := PlanStepRecord{
		ActionID:  act.ID,
		Title:     act.Title,
		OutcomeID: chosen.ID,
		Message:   msg,
		Year:      curYear,
		EventID:   ev.EventID,
	}

	switch resKind {
	case "success", "messy":
		if resKind == "messy" {
			stepRec.Status = "messy"
		} else {
			stepRec.Status = "succeeded"
		}
		// Apply promised symbolic facts to blackboard.
		for _, cFact := range act.Consumes {
			delete(arc.Facts, strings.TrimSpace(cFact))
		}
		for _, pFact := range act.Provides {
			pFact = strings.TrimSpace(pFact)
			if strings.HasPrefix(pFact, "!") {
				delete(arc.Facts, strings.TrimSpace(pFact[1:]))
			} else if pFact != "" {
				arc.Facts[pFact] = true
			}
		}
		for _, f := range chosen.AddFacts {
			arc.Facts[strings.TrimSpace(f)] = true
		}
		for _, f := range chosen.RemoveFacts {
			delete(arc.Facts, strings.TrimSpace(f))
		}
		arc.Steps = append(arc.Steps, stepRec)
		arc.PlannedQueue = arc.PlannedQueue[1:]
		if len(arc.PlannedTitles) > 0 {
			arc.PlannedTitles = arc.PlannedTitles[1:]
		}

		// Did this step achieve the entire Goal?
		afterFacts := m.buildPersonFactSet(actor, target, city, arc.Facts)
		if afterFacts.Satisfies(goal.Desired) {
			arc.Status = "Succeeded"
			arc.EndYear = curYear
			arc.PlannedQueue = nil
			arc.PlannedTitles = nil
			if target != nil {
				actor.ClearGrudgeAgainst(target.ID)
			}
		}

	case "abort":
		stepRec.Status = "failed"
		arc.Steps = append(arc.Steps, stepRec)
		arc.Status = "Failed"
		arc.EndYear = curYear
		arc.PlannedQueue = nil
		arc.PlannedTitles = nil

	case "failure":
		stepRec.Status = "failed"
		arc.Steps = append(arc.Steps, stepRec)
		for _, f := range chosen.AddFacts {
			arc.Facts[strings.TrimSpace(f)] = true
		}
		for _, f := range chosen.RemoveFacts {
			delete(arc.Facts, strings.TrimSpace(f))
		}
		// If the failure killed or imprisoned the actor, arc is already disrupted!
		if arc.Status != "Active" || actor.Dead() || actor.HasStatus("imprisoned", curYear) {
			arc.Status = "Disrupted"
			arc.EndYear = curYear
			arc.PlannedQueue = nil
			arc.PlannedTitles = nil
			return
		}
		// Blacklist failed action & dynamically replan around the setback!
		arc.FailedActionIDs = append(arc.FailedActionIDs, act.ID)
		if !m.replanGOAPArc(arc, actor, target, city, goal, ctx, b) {
			arc.Status = "Failed"
			arc.EndYear = curYear
			arc.PlannedQueue = nil
			arc.PlannedTitles = nil
		}
	}

	m.Archive.RecordPerson(actor)
	if target != nil {
		m.Archive.RecordPerson(target)
	}
}

func (m *Civ) replanGOAPArc(arc *GOAPArc, actor, target *Person, city *City, goal *contentpacks.GoalDef, ctx *StoryletContext, b *contentpacks.CompiledBundle) bool {
	if arc.MaxReplans <= 0 {
		arc.MaxReplans = 2
	}
	if arc.Replans >= arc.MaxReplans {
		return false
	}
	forbidden := make(map[string]bool, len(arc.FailedActionIDs))
	for _, id := range arc.FailedActionIDs {
		forbidden[id] = true
	}
	liveFacts := m.buildPersonFactSet(actor, target, city, arc.Facts)
	res := m.planGOAPForContext(liveFacts, goal.Desired, b.Actions, ctx, forbidden)
	if !res.Found || len(res.Actions) == 0 {
		return false
	}
	arc.Replans++
	arc.PlannedQueue = nil
	arc.PlannedTitles = nil
	for _, a := range res.Actions {
		arc.PlannedQueue = append(arc.PlannedQueue, a.ID)
		arc.PlannedTitles = append(arc.PlannedTitles, a.Title)
	}
	return true
}

func (m *Civ) pickBranchingOutcome(outcomes []contentpacks.OutcomeDef, ctx *StoryletContext) (contentpacks.OutcomeDef, bool) {
	var eligible, fallbacks []contentpacks.OutcomeDef
	for _, out := range outcomes {
		if len(out.When) > 0 && !m.evaluateConditions(out.When, ctx) {
			continue
		}
		if out.Fallback {
			fallbacks = append(fallbacks, out)
		} else {
			eligible = append(eligible, out)
		}
	}
	pool := eligible
	if len(pool) == 0 {
		pool = fallbacks
	}
	if len(pool) == 0 {
		return contentpacks.OutcomeDef{}, false
	}
	weights := make([]float64, len(pool))
	totalW := 0.0
	for i, out := range pool {
		w := out.Weight
		if w <= 0 {
			w = 10
		}
		for _, mod := range out.Modifiers {
			if mod.Mult > 0 && m.evalWeightMod(mod.If, ctx) {
				w *= mod.Mult
			}
		}
		weights[i] = w
		totalW += w
	}
	if totalW <= 0 {
		return pool[0], true
	}
	r := m.Rand.Float64() * totalW
	acc := 0.0
	for i, w := range weights {
		acc += w
		if r <= acc {
			return pool[i], true
		}
	}
	return pool[len(pool)-1], true
}

func (m *Civ) recruitGOAPCoConspirator(actor, target *Person, city *City, curYear int64) *Person {
	var fallback *Person
	for _, p := range m.People {
		if p == nil || p == actor || p == target || p.Dead() || p.Age < ageOfAdulthood {
			continue
		}
		if p.HasStatus("imprisoned", curYear) {
			continue
		}
		if p.City == city {
			if p.Traits.HasTrait(geneticshuman.TraitCruel) || p.Traits.HasTrait(geneticshuman.TraitDeceptive) || p.Traits.HasTrait(geneticshuman.TraitAmbitious) {
				return p
			}
			if fallback == nil {
				fallback = p
			}
		}
	}
	return fallback
}

// onPersonIncapacitated handles dramatic Cross-Scheme Collisions whenever a person is
// killed or imprisoned (whether by natural causes, personal cruelty, or another schemer!).
// Active GOAP arcs where victim was the actor, a co-conspirator, or the target react dynamically.
func (m *Civ) onPersonIncapacitated(victim *Person, kind, reason string, perpetrator *Person, causeEventID int) {
	if victim == nil || len(m.GOAPArcs) == 0 {
		return
	}
	curYear := m.Geo.Calendar.GetYear()
	b := m.PackBundle()

	for _, arc := range m.GOAPArcs {
		if arc == nil || arc.Status != "Active" {
			continue
		}

		// CASE 1: Victim was the scheming ACTOR of an active GOAP arc!
		if arc.ActorID == victim.ID {
			arc.Status = "Disrupted"
			arc.EndYear = curYear
			arc.PlannedQueue = nil
			arc.PlannedTitles = nil

			// Does the unfinished scheme become public knowledge, or die quietly in the dark?
			exposeChance := 0.45
			city := m.Cities.Get(arc.CityID)
			if m.cityHasCourtRole(city, "Spymaster") {
				exposeChance += 0.25
			}
			if len(arc.CoConspiratorIDs) > 0 {
				exposeChance += 0.15
			}
			if kind == "imprisoned" {
				exposeChance += 0.15
			}

			var msg string
			if m.Rand.Float64() < exposeChance {
				arc.PubliclyExposed = true
				byClause := ""
				if perpetrator != nil && perpetrator != victim {
					byClause = fmt.Sprintf(" after being %s by %s", kind, perpetrator.Name())
				}
				arc.ExposureNote = fmt.Sprintf("Search of %s's quarters%s exposed the unfinished '%s' plot (%s)!", victim.Name(), byClause, arc.GoalTitle, arc.Motive)
				msg = arc.ExposureNote

				// Co-conspirators suffer severe fallout!
				var exposedNames []string
				for _, cid := range arc.CoConspiratorIDs {
					co := m.findPersonByID(cid)
					if co == nil || co.Dead() {
						continue
					}
					co.Popularity.Add(-0.35)
					co.AddStatus(PersonStatus{
						Tag:         "suspected_conspirator",
						Label:       "Implicated Conspirator",
						SinceYear:   curYear,
						ExpiresYear: curYear + 12,
						Source:      arc.GoalTitle,
					})
					if target := m.findPersonByID(arc.TargetID); target != nil && !target.Dead() {
						if target.Opinions != nil {
							target.Opinions.AddOpinion(co, -0.85, nil)
						}
						target.AddGrudge(co, fmt.Sprintf("conspired with %s in %s", victim.Name(), arc.GoalTitle), curYear, 0.85)
					}
					exposedNames = append(exposedNames, co.Name())
					m.Archive.RecordPerson(co)
				}
				if len(exposedNames) > 0 {
					msg += fmt.Sprintf(" Implicated co-conspirators (%s) suffered disgrace!", strings.Join(exposedNames, ", "))
				}
				ev := m.History.AddCausalEvent("scandal", msg, victim.Ref(), EventMeta{
					RegionID:     arc.RegionID,
					CauseEventID: causeEventID,
					Tags:         []string{"goap", "collision", "scandal", "exposed"},
					DramaWeight:  8.9,
				})
				arc.Steps = append(arc.Steps, PlanStepRecord{
					ActionID: "collision.exposed",
					Title:    "Plot Unmasked in Aftermath",
					Status:   "disrupted",
					Message:  msg,
					Year:     curYear,
					EventID:  ev.EventID,
				})
			} else {
				msg = fmt.Sprintf("When %s was %s, their half-finished '%s' scheme died quietly in the shadows — never discovered.", victim.Name(), kind, arc.GoalTitle)
				arc.Steps = append(arc.Steps, PlanStepRecord{
					ActionID: "collision.buried",
					Title:    "Secret Buried",
					Status:   "disrupted",
					Message:  msg,
					Year:     curYear,
				})
			}
			continue
		}

		// CASE 2: Victim was a CO-CONSPIRATOR in someone else's active GOAP arc!
		isCo := false
		for _, cid := range arc.CoConspiratorIDs {
			if cid == victim.ID {
				isCo = true
				break
			}
		}
		if isCo {
			leader := m.findPersonByID(arc.ActorID)
			delete(arc.Facts, "has_allies")
			// If imprisoned, might flip under interrogation and expose the leader!
			if kind == "imprisoned" && leader != nil && !leader.Dead() && !victim.Traits.HasTrait(geneticshuman.TraitBrave) && m.Rand.Float64() < 0.55 {
				arc.PubliclyExposed = true
				arc.ExposureNote = fmt.Sprintf("Under interrogation, %s confessed %s's '%s' plot!", victim.Name(), leader.Name(), arc.GoalTitle)
				leader.Popularity.Add(-0.30)
				leader.AddStatus(PersonStatus{
					Tag:         "wanted",
					Label:       "Wanted by the Watch",
					SinceYear:   curYear,
					ExpiresYear: curYear + 10,
					Source:      "Betrayed by " + victim.Name(),
				})
				leader.AddGrudge(victim, "betrayed their conspiracy under interrogation", curYear, 0.90)
				ev := m.History.AddCausalEvent("scandal", arc.ExposureNote, leader.Ref(), EventMeta{
					Participants: []ObjectReference{leader.Ref(), victim.Ref()},
					RegionID:     arc.RegionID,
					CauseEventID: causeEventID,
					Tags:         []string{"goap", "collision", "betrayal"},
					DramaWeight:  8.5,
				})
				arc.Steps = append(arc.Steps, PlanStepRecord{
					ActionID: "collision.co_flipped",
					Title:    "Accomplice Flipped",
					Status:   "failed",
					Message:  arc.ExposureNote,
					Year:     curYear,
					EventID:  ev.EventID,
				})
				m.Archive.RecordPerson(leader)
			} else if leader != nil && !leader.Dead() {
				msg := fmt.Sprintf("With accomplice %s %s, %s cut ties and scrambled to replan '%s'.", victim.Name(), kind, leader.Name(), arc.GoalTitle)
				arc.Steps = append(arc.Steps, PlanStepRecord{
					ActionID: "collision.co_lost",
					Title:    "Accomplice Lost",
					Status:   "failed",
					Message:  msg,
					Year:     curYear,
				})
			}
			continue
		}

		// CASE 3: Victim was the TARGET of someone else's active GOAP arc (e.g. another assassin beat them to it!).
		if arc.TargetID == victim.ID && (perpetrator == nil || perpetrator.ID != arc.ActorID) {
			leader := m.findPersonByID(arc.ActorID)
			if leader == nil || leader.Dead() {
				arc.Status = "Disrupted"
				arc.EndYear = curYear
				continue
			}
			arc.Status = "Disrupted"
			arc.EndYear = curYear
			arc.PlannedQueue = nil
			arc.PlannedTitles = nil

			var msg string
			if perpetrator != nil {
				if leader.Traits.HasTrait(geneticshuman.TraitAmbitious) || leader.Traits.HasTrait(geneticshuman.TraitAggressive) || m.Rand.Float64() < 0.50 {
					leader.AddGrudge(perpetrator, fmt.Sprintf("stole their vengeance against %s", victim.Name()), curYear, 0.70)
					if leader.Opinions != nil {
						leader.Opinions.AddOpinion(perpetrator, -0.60, nil)
					}
					msg = fmt.Sprintf("%s's '%s' scheme was abruptly derailed when %s beat them to %s (%s) — %s swore a fresh grudge for the stolen kill!",
						leader.Name(), arc.GoalTitle, perpetrator.Name(), victim.Name(), reason, leader.Name())
				} else {
					msg = fmt.Sprintf("Before %s could finish '%s', %s %s %s (%s); %s raised a quiet cup and moved on.",
						leader.Name(), arc.GoalTitle, perpetrator.Name(), kind, victim.Name(), reason, leader.Name())
				}
			} else {
				msg = fmt.Sprintf("%s's '%s' plot against %s collapsed when %s was %s (%s) before the final blow could fall.",
					leader.Name(), arc.GoalTitle, victim.Name(), victim.Name(), kind, reason)
			}
			ev := m.History.AddCausalEvent("goap_collision", msg, leader.Ref(), EventMeta{
				Participants: []ObjectReference{leader.Ref(), victim.Ref()},
				RegionID:     arc.RegionID,
				CauseEventID: causeEventID,
				Tags:         []string{"goap", "collision", "irony"},
				DramaWeight:  8.7,
			})
			arc.Steps = append(arc.Steps, PlanStepRecord{
				ActionID: "collision.target_gone",
				Title:    "Target Pre-empted",
				Status:   "disrupted",
				Message:  msg,
				Year:     curYear,
				EventID:  ev.EventID,
			})
			_ = b
			m.Archive.RecordPerson(leader)
		}
	}
}

// onPersonDeposed notifies active GOAP arcs targeting a ruler who was just usurped by someone else.
func (m *Civ) onPersonDeposed(oldLeader, usurper *Person, city *City, causeEventID int) {
	if oldLeader == nil || usurper == nil {
		return
	}
	b := m.PackBundle()
	if b == nil {
		return
	}
	curYear := m.Geo.Calendar.GetYear()
	for _, arc := range m.GOAPArcs {
		if arc == nil || arc.Status != "Active" || arc.TargetID != oldLeader.ID || arc.ActorID == usurper.ID {
			continue
		}
		goal := b.GoalsByID[arc.GoalID]
		if goal != nil && goal.TargetRole == "ruler" {
			// Redirect the coup scheme onto the brand-new usurper!
			arc.TargetID = usurper.ID
			arc.TargetName = usurper.Name()
			arc.Assigned["target"] = usurper.Name()
			arc.Assigned["[target]"] = usurper.Name()
			arc.Steps = append(arc.Steps, PlanStepRecord{
				ActionID: "collision.retarget",
				Title:    "Shifted Sights to New Usurper",
				Status:   "messy",
				Message:  fmt.Sprintf("After %s usurped %s, %s quietly redirected '%s' against the new ruler!", usurper.Name(), oldLeader.Name(), arc.ActorName, arc.GoalTitle),
				Year:     curYear,
				EventID:  causeEventID,
			})
		}
	}
}
