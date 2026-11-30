package civ2

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Flokey82/genworldvoronoi/contentpacks"
)

// ScheduledStorylet holds a delayed or condition-gated ("wait for the perfect moment")
// follow-up storylet queued by an earlier event.
type ScheduledStorylet struct {
	StoryletID     string                      `json:"storylet_id"`
	FireYear       int64                       `json:"fire_year"`                // Earliest year it may trigger
	ExpiresYear    int64                       `json:"expires_year,omitempty"`   // If WaitUntil never becomes true by this year, abort or fire TimeoutEventID
	WaitUntil      []contentpacks.ConditionDef `json:"wait_until,omitempty"`     // Patient trigger: waits until ALL conditions hold (e.g. storm, earthquake, war, stress)!
	TimeoutEventID string                      `json:"timeout_event_id,omitempty"`
	BoundPeopleIDs map[string]int              `json:"bound_people_ids,omitempty"`
	BoundCityID    int                         `json:"bound_city_id,omitempty"`
	RegionID       int                         `json:"region_id"`
	CauseEventID   int                         `json:"cause_event_id"`
	Assigned       map[string]string           `json:"assigned,omitempty"` // Stored [var] tokens carried from the parent storylet!
}

// FiredStoryletRecord summarizes a declarative pack event that fired in the world.
type FiredStoryletRecord struct {
	Year       int64  `json:"year"`
	PackID     string `json:"pack_id"`
	StoryletID string `json:"storylet_id"`
	Title      string `json:"title"`
	OutcomeID  string `json:"outcome_id"`
	Message    string `json:"message"`
	RegionID   int    `json:"region_id"`
	EventID    int    `json:"event_id"`
}

// StoryletRuntime tracks cooldowns, occurrence counts, delayed follow-up queues,
// and recent firing logs for declarative pack events.
type StoryletRuntime struct {
	LastFiredYear map[string]int64      `json:"last_fired_year,omitempty"`
	Occurrences   map[string]int        `json:"occurrences,omitempty"`
	Scheduled     []*ScheduledStorylet  `json:"scheduled,omitempty"`
	RecentFired   []FiredStoryletRecord `json:"recent_fired,omitempty"`
}

func NewStoryletRuntime() *StoryletRuntime {
	return &StoryletRuntime{
		LastFiredYear: make(map[string]int64),
		Occurrences:   make(map[string]int),
	}
}

// tickStorylets fires any due scheduled follow-ups and samples eligible
// declarative storylets from all enabled content packs.
func (m *Civ) tickStorylets() {
	b := m.PackBundle()
	if b == nil || len(b.Storylets) == 0 || len(m.People) == 0 {
		return
	}
	if m.Storylets == nil {
		m.Storylets = NewStoryletRuntime()
	}
	curYear := m.Geo.Calendar.GetYear()

	// 1. Fire any scheduled or patient `wait_until` follow-up events that are due this year!
	// Drain the queue into a local slice so multi-stage follow-ups (A -> B -> C) appended
	// during executeStorylet are preserved cleanly.
	pending := m.Storylets.Scheduled
	m.Storylets.Scheduled = nil
	for _, sched := range pending {
		if sched.FireYear > curYear {
			m.Storylets.Scheduled = append(m.Storylets.Scheduled, sched)
			continue
		}
		st, ok := b.StoryletsByID[sched.StoryletID]
		if !ok || !m.magicAtLeast(st.MinMagic) {
			continue
		}
		ctx := &StoryletContext{
			Storylet:     st,
			People:       make(map[string]*Person),
			Cities:       make(map[string]*City),
			Cultures:     make(map[string]*Culture),
			RegionID:     sched.RegionID,
			CauseEventID: sched.CauseEventID,
			Assigned:     make(map[string]string, len(sched.Assigned)),
		}
		for k, v := range sched.Assigned {
			ctx.Assigned[k] = v
		}
		aliveBound := true
		for roleName, pid := range sched.BoundPeopleIDs {
			p := m.findPersonByID(pid)
			if p == nil || p.Dead() {
				aliveBound = false
				break
			}
			ctx.People[roleName] = p
		}
		if !aliveBound {
			continue
		}
		if sched.BoundCityID > 0 {
			if c := m.Cities.Get(sched.BoundCityID); c != nil {
				ctx.Cities["city"] = c
			}
		}
		// Patient conspiracy / opportunity check: if WaitUntil is specified, wait until conditions hold!
		if len(sched.WaitUntil) > 0 && !m.evaluateConditions(sched.WaitUntil, ctx) {
			if sched.ExpiresYear > 0 && curYear >= sched.ExpiresYear {
				// Opportunity never arrived: optionally fire timeout fallback storylet!
				if sched.TimeoutEventID != "" {
					if tst, tok := b.StoryletsByID[sched.TimeoutEventID]; tok {
						ctx.Storylet = tst
						m.executeStorylet(tst, ctx, b)
					}
				}
				continue
			}
			m.Storylets.Scheduled = append(m.Storylets.Scheduled, sched)
			continue
		}
		m.executeStorylet(st, ctx, b)
	}

	// 2. Sample at most 1 new non-followup storylet per year (~22% chance).
	if m.Rand.Float64() > 0.22 {
		return
	}

	type weightedCand struct {
		st  *contentpacks.StoryletDef
		ctx *StoryletContext
		w   float64
	}
	var cands []weightedCand
	totalW := 0.0

	for i := range b.Storylets {
		st := &b.Storylets[i]
		if st.FollowupOnly || !m.magicAtLeast(st.MinMagic) {
			continue
		}
		if st.MaxOccurrences > 0 && m.Storylets.Occurrences[st.ID] >= st.MaxOccurrences {
			continue
		}
		if st.CooldownYears > 0 {
			if lastY, ok := m.Storylets.LastFiredYear[st.ID]; ok && curYear-lastY < st.CooldownYears {
				continue
			}
		}
		ctx, ok := m.bindStoryletRoles(st)
		if !ok {
			continue
		}
		if !m.evaluateConditions(st.When, ctx) {
			continue
		}
		w := st.Weight
		if w <= 0 {
			w = 10
		}
		cands = append(cands, weightedCand{st: st, ctx: ctx, w: w})
		totalW += w
	}

	if len(cands) == 0 || totalW <= 0 {
		return
	}

	r := m.Rand.Float64() * totalW
	acc := 0.0
	chosen := cands[len(cands)-1]
	for _, c := range cands {
		acc += c.w
		if r <= acc {
			chosen = c
			break
		}
	}
	m.executeStorylet(chosen.st, chosen.ctx, b)
}

func (m *Civ) bindStoryletRoles(st *contentpacks.StoryletDef) (*StoryletContext, bool) {
	ctx := &StoryletContext{
		Storylet: st,
		People:   make(map[string]*Person),
		Cities:   make(map[string]*City),
		Cultures: make(map[string]*Culture),
		RegionID: -1,
	}

	// Bind roles in dependency order: actor first, then city/culture, then derived targets.
	order := []string{"actor", "city", "culture", "target"}
	seen := make(map[string]bool)
	for _, rn := range order {
		if rd, ok := st.Roles[rn]; ok {
			seen[rn] = true
			if !m.bindOneRole(rn, rd, ctx) {
				return nil, false
			}
		}
	}
	for rn, rd := range st.Roles {
		if seen[rn] {
			continue
		}
		if !m.bindOneRole(rn, rd, ctx) {
			return nil, false
		}
	}

	if ctx.RegionID < 0 {
		if c := ctx.Cities["city"]; c != nil {
			ctx.RegionID = c.ID
		} else if p := ctx.People["actor"]; p != nil {
			ctx.RegionID = p.Region
		} else {
			ctx.RegionID = 0
		}
	}
	return ctx, true
}

func (m *Civ) bindOneRole(name string, rd contentpacks.RoleDef, ctx *StoryletContext) bool {
	switch rd.Kind {
	case "person":
		var pool []*Person
		switch rd.From {
		case "actor.rival":
			actor := ctx.People["actor"]
			if actor == nil {
				return false
			}
			if actor.Opinions != nil {
				if nem := actor.Opinions.GetNemesis(); nem != nil && !nem.Dead() {
					pool = append(pool, nem)
				}
			}
			if len(pool) == 0 {
				for _, p := range m.People {
					if p != actor && !p.Dead() && p.Age >= ageOfAdulthood && (actor.City == nil || p.City == actor.City || p.Culture == actor.Culture) {
						pool = append(pool, p)
					}
				}
			}
		case "actor.spouse":
			if actor := ctx.People["actor"]; actor != nil && actor.Spouse != nil && !actor.Spouse.Dead() {
				pool = append(pool, actor.Spouse)
			}
		case "actor.ruler", "city.ruler":
			c := ctx.Cities["city"]
			if c == nil && ctx.People["actor"] != nil {
				c = ctx.People["actor"].City
			}
			if c != nil {
				if ruler := entityLeader(c); ruler != nil && !ruler.Dead() {
					pool = append(pool, ruler)
				}
			}
		default:
			pool = m.People
		}
		var matches []*Person
		for _, p := range pool {
			if p == nil || m.personAlreadyBound(p, ctx) {
				continue
			}
			if m.matchesPersonFilter(p, rd.Filter) {
				matches = append(matches, p)
			}
		}
		if len(matches) == 0 {
			return false
		}
		picked := matches[m.Rand.Intn(len(matches))]
		ctx.People[name] = picked
		if ctx.RegionID < 0 {
			ctx.RegionID = picked.Region
		}
		return true

	case "city":
		var pool []*City
		if rd.From == "actor.city" {
			if actor := ctx.People["actor"]; actor != nil && actor.City != nil {
				pool = []*City{actor.City}
			} else if len(m.Cities.Objects) > 0 {
				pool = m.Cities.Objects
			}
		} else {
			pool = m.Cities.Objects
		}
		var matches []*City
		for _, c := range pool {
			if c != nil && m.matchesCityFilter(c, rd.Filter) {
				matches = append(matches, c)
			}
		}
		if len(matches) == 0 {
			return false
		}
		picked := matches[m.Rand.Intn(len(matches))]
		ctx.Cities[name] = picked
		ctx.RegionID = picked.ID
		return true

	case "culture":
		if rd.From == "actor.culture" {
			if actor := ctx.People["actor"]; actor != nil && actor.Culture != nil {
				ctx.Cultures[name] = actor.Culture
				return true
			}
		}
		if len(m.Cultures.Objects) == 0 {
			return false
		}
		picked := m.Cultures.Objects[m.Rand.Intn(len(m.Cultures.Objects))]
		ctx.Cultures[name] = picked
		return true
	}
	return false
}

func (m *Civ) personAlreadyBound(p *Person, ctx *StoryletContext) bool {
	for _, existing := range ctx.People {
		if existing == p {
			return true
		}
	}
	return false
}

func (m *Civ) matchesPersonFilter(p *Person, f contentpacks.RoleFilter) bool {
	aliveWanted := true
	if f.Alive != nil {
		aliveWanted = *f.Alive
	}
	if aliveWanted && p.Dead() {
		return false
	}
	if !aliveWanted && !p.Dead() {
		return false
	}
	if f.MinAge > 0 && p.Age < f.MinAge {
		return false
	}
	if f.MaxAge > 0 && p.Age > f.MaxAge {
		return false
	}
	if f.MinStress > 0 && p.Stress < f.MinStress {
		return false
	}
	if len(f.TraitsAny) > 0 {
		matched := false
		for _, tn := range f.TraitsAny {
			if tr, ok := traitByName(tn); ok && p.Traits.HasTrait(tr) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	for _, tn := range f.TraitsNone {
		if tr, ok := traitByName(tn); ok && p.Traits.HasTrait(tr) {
			return false
		}
	}
	curYear := m.Geo.Calendar.GetYear()
	if len(f.HasStatusAny) > 0 {
		okSt := false
		for _, tag := range f.HasStatusAny {
			if p.HasStatus(tag, curYear) {
				okSt = true
				break
			}
		}
		if !okSt {
			return false
		}
	}
	for _, tag := range f.HasStatusNone {
		if p.HasStatus(tag, curYear) {
			return false
		}
	}
	if f.IsRuler != nil {
		isR := m.isPersonRuler(p)
		if *f.IsRuler != isR {
			return false
		}
	}
	if len(f.EducationAny) > 0 {
		okEd := false
		for _, ed := range f.EducationAny {
			if strings.EqualFold(ed, p.Education) {
				okEd = true
				break
			}
		}
		if !okEd {
			return false
		}
	}
	if len(f.CourtRoleAny) > 0 {
		okR := false
		for _, cr := range f.CourtRoleAny {
			if strings.EqualFold(cr, string(p.CourtRole)) {
				okR = true
				break
			}
		}
		if !okR {
			return false
		}
	}
	if f.MinLey > 0 {
		if p.Region < 0 || p.Region >= len(m.LeyIntensity) || m.LeyIntensity[p.Region] < f.MinLey {
			return false
		}
	}
	return true
}

func (m *Civ) matchesCityFilter(c *City, f contentpacks.RoleFilter) bool {
	if f.MinPop > 0 && c.Population < f.MinPop {
		return false
	}
	if f.Coastal && !m.isRegionCoastal(c.ID) {
		return false
	}
	if f.MinLey > 0 {
		if c.ID < 0 || c.ID >= len(m.LeyIntensity) || m.LeyIntensity[c.ID] < f.MinLey {
			return false
		}
	}
	if len(f.ClimatesAny) > 0 {
		cl := string(m.ClassifyRegionClimate(c.ID))
		okC := false
		for _, want := range f.ClimatesAny {
			if strings.EqualFold(want, cl) {
				okC = true
				break
			}
		}
		if !okC {
			return false
		}
	}
	return true
}

func (m *Civ) evaluateConditions(conds []contentpacks.ConditionDef, ctx *StoryletContext) bool {
	for _, c := range conds {
		res := m.evaluateOneCondition(c, ctx)
		if c.Not {
			res = !res
		}
		if !res {
			return false
		}
	}
	return true
}

func (m *Civ) evaluateOneCondition(c contentpacks.ConditionDef, ctx *StoryletContext) bool {
	if fn, ok := m.customPredicates[c.Check]; ok {
		return fn(m, ctx, c.Args)
	}
	switch c.Check {
	case "has_active_war":
		for _, w := range m.Wars {
			if w.Active {
				return true
			}
		}
		return false
	case "has_active_plague":
		for _, pl := range m.Plagues {
			if pl.Active {
				return true
			}
		}
		return false
	case "has_trade_routes":
		return len(m.TradeRoutes) > 0
	case "has_coastal_city":
		if city := ctx.Cities["city"]; city != nil {
			return m.isRegionCoastal(city.ID)
		}
		for _, ct := range m.Cities.Objects {
			if m.isRegionCoastal(ct.ID) {
				return true
			}
		}
		return false
	case "has_recent_festival":
		within := int64(asFloat(c.Args["within_years"], 3))
		curY := m.Geo.Calendar.GetYear()
		for _, fe := range m.Festivals {
			if curY-fe.Year <= within {
				return true
			}
		}
		return false
	case "weather_is":
		want, _ := c.Args["kind"].(string)
		return m.checkWeatherCondition(want, ctx.RegionID)
	case "recent_disaster":
		want, _ := c.Args["kind"].(string)
		within := int64(asFloat(c.Args["within_years"], 3))
		localOnly, _ := c.Args["local_only"].(bool)
		return m.hasRecentDisaster(want, within, localOnly, ctx.RegionID)
	case "magic_at_least":
		lvl, _ := c.Args["level"].(string)
		return m.magicAtLeast(lvl)
	case "min_year":
		minY := int64(asFloat(c.Args["year"], 0))
		return m.Geo.Calendar.GetYear() >= minY
	case "actor_has_trait":
		actor := ctx.People["actor"]
		tn, _ := c.Args["trait"].(string)
		if tr, ok := traitByName(tn); ok && actor != nil {
			return actor.Traits.HasTrait(tr)
		}
		return false
	case "target_has_trait":
		target := ctx.People["target"]
		tn, _ := c.Args["trait"].(string)
		if tr, ok := traitByName(tn); ok && target != nil {
			return target.Traits.HasTrait(tr)
		}
		return false
	case "actor_has_status":
		actor := ctx.People["actor"]
		tag, _ := c.Args["tag"].(string)
		return actor != nil && actor.HasStatus(tag, m.Geo.Calendar.GetYear())
	case "target_has_status":
		target := ctx.People["target"]
		tag, _ := c.Args["tag"].(string)
		return target != nil && target.HasStatus(tag, m.Geo.Calendar.GetYear())
	case "actor_is_ruler":
		return m.isPersonRuler(ctx.People["actor"])
	case "target_is_ruler":
		return m.isPersonRuler(ctx.People["target"])
	case "actor_min_stress":
		actor := ctx.People["actor"]
		return actor != nil && actor.Stress >= asFloat(c.Args["min"], 50)
	case "target_min_stress":
		target := ctx.People["target"]
		return target != nil && target.Stress >= asFloat(c.Args["min"], 50)
	case "actor_has_grudge":
		actor := ctx.People["actor"]
		return actor != nil && len(actor.Grudges) > 0
	case "actor_has_vow":
		actor := ctx.People["actor"]
		want, _ := c.Args["kind"].(string)
		if actor == nil {
			return false
		}
		for _, v := range actor.Vows {
			if v != nil && v.ResolvedYear == 0 && (want == "" || strings.EqualFold(string(v.Kind), want)) {
				return true
			}
		}
		return false
	case "actor_has_obsession":
		actor := ctx.People["actor"]
		return actor != nil && actor.TopObsession() != nil
	case "actor_is_single":
		actor := ctx.People["actor"]
		return actor != nil && actor.Spouse == nil && actor.Age >= ageOfAdulthood
	case "target_is_single":
		target := ctx.People["target"]
		return target != nil && target.Spouse == nil && target.Age >= ageOfAdulthood
	case "city_has_role":
		roleName, _ := c.Args["role"].(string)
		return m.cityHasCourtRole(ctx.Cities["city"], roleName)
	case "culture_has_fungi":
		if m.Bio == nil {
			return false
		}
		eco := m.Bio.GetRegionalEcology([]int{ctx.RegionID})
		return len(eco.EdibleFungi) > 0
	default:
		return false
	}
}

func (m *Civ) isPersonRuler(p *Person) bool {
	if p == nil || p.Dead() {
		return false
	}
	if p.City != nil && entityLeader(p.City) == p {
		return true
	}
	for _, e := range m.Empires.Objects {
		if entityLeader(e) == p {
			return true
		}
	}
	for _, cs := range m.CityStates.Objects {
		if entityLeader(cs) == p {
			return true
		}
	}
	return false
}

func (m *Civ) checkWeatherCondition(kind string, regionID int) bool {
	w := m.Geo.Weather
	want := strings.ToLower(strings.TrimSpace(kind))
	hasStorm, hasBlizzard, hasDrought := false, false, false
	if w != nil {
		for _, st := range w.Storms {
			if st == nil {
				continue
			}
			hasStorm = true
			if st.Kind == 2 {
				hasBlizzard = true
			}
		}
		hasDrought = len(w.Droughts) > 0
	}
	cloud := 0.35
	if regionID >= 0 && regionID < len(m.Geo.CloudCover) {
		cloud = m.Geo.CloudCover[regionID]
	}
	switch want {
	case "storm", "cyclone":
		return hasStorm || m.hasRecentDisaster("Cyclone", 1, false, regionID) || m.hasRecentDisaster("Storm", 1, false, regionID)
	case "blizzard":
		return hasBlizzard || m.hasRecentDisaster("Blizzard", 1, false, regionID)
	case "drought":
		return hasDrought || m.hasRecentDisaster("Drought", 1, false, regionID)
	case "bad", "harsh":
		return hasStorm || hasBlizzard || hasDrought || cloud > 0.65
	case "good", "clear", "fair":
		return !hasStorm && !hasBlizzard && !hasDrought && cloud <= 0.55
	case "rain", "cloudy":
		return cloud > 0.55
	default:
		return true
	}
}

func (m *Civ) hasRecentDisaster(kind string, withinYears int64, localOnly bool, regionID int) bool {
	if withinYears < 0 {
		withinYears = 3
	}
	curY := m.Geo.Calendar.GetYear()
	want := strings.ToLower(strings.TrimSpace(kind))
	for i := len(m.RecentDisasters) - 1; i >= 0; i-- {
		d := m.RecentDisasters[i]
		if curY-d.Year > withinYears {
			break
		}
		if localOnly && d.RegionID != regionID {
			continue
		}
		if want == "" || want == "any" || strings.Contains(strings.ToLower(d.Kind), want) {
			return true
		}
	}
	return false
}

func (m *Civ) cityHasCourtRole(c *City, roleName string) bool {
	if c == nil || c.GoverningPeople == nil || c.GoverningPeople.Court == nil {
		return false
	}
	for _, cm := range c.GoverningPeople.Court.Members {
		if cm != nil && cm.Person != nil && !cm.Person.Dead() && strings.EqualFold(string(cm.Role), roleName) {
			return true
		}
	}
	return false
}

func (m *Civ) evalWeightMod(expr string, ctx *StoryletContext) bool {
	parts := strings.SplitN(expr, ":", 2)
	if len(parts) != 2 {
		return false
	}
	lhs, rhs := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	switch lhs {
	case "actor.trait":
		if p := ctx.People["actor"]; p != nil {
			if tr, ok := traitByName(rhs); ok {
				return p.Traits.HasTrait(tr)
			}
		}
	case "actor.not_trait":
		if p := ctx.People["actor"]; p != nil {
			if tr, ok := traitByName(rhs); ok {
				return !p.Traits.HasTrait(tr)
			}
		}
	case "target.trait":
		if p := ctx.People["target"]; p != nil {
			if tr, ok := traitByName(rhs); ok {
				return p.Traits.HasTrait(tr)
			}
		}
	case "actor.status":
		if p := ctx.People["actor"]; p != nil {
			return p.HasStatus(rhs, m.Geo.Calendar.GetYear())
		}
	case "target.status":
		if p := ctx.People["target"]; p != nil {
			return p.HasStatus(rhs, m.Geo.Calendar.GetYear())
		}
	case "actor.education":
		if p := ctx.People["actor"]; p != nil {
			return strings.EqualFold(p.Education, rhs)
		}
	case "actor.not_education":
		if p := ctx.People["actor"]; p != nil {
			return !strings.EqualFold(p.Education, rhs)
		}
	case "city.has_role":
		return m.cityHasCourtRole(ctx.Cities["city"], rhs)
	case "city.coastal":
		if c := ctx.Cities["city"]; c != nil {
			return m.isRegionCoastal(c.ID) == (rhs != "false")
		}
	case "actor.has_grudge":
		if p := ctx.People["actor"]; p != nil {
			return (len(p.Grudges) > 0) == (rhs != "false")
		}
	case "actor.has_vow":
		if p := ctx.People["actor"]; p != nil {
			for _, v := range p.Vows {
				if v != nil && v.ResolvedYear == 0 && (rhs == "any" || rhs == "true" || strings.EqualFold(string(v.Kind), rhs)) {
					return true
				}
			}
		}
	case "actor.has_heirloom":
		if p := ctx.People["actor"]; p != nil {
			return (len(p.Artifacts) > 0) == (rhs != "false")
		}
	case "actor.low_reputation":
		if p := ctx.People["actor"]; p != nil {
			return (float64(p.Popularity) < 0.45) == (rhs != "false")
		}
	case "actor.is_ruler":
		if p := ctx.People["actor"]; p != nil {
			return m.isPersonRuler(p) == (rhs != "false")
		}
	case "actor.has_obsession":
		if p := ctx.People["actor"]; p != nil {
			return (p.TopObsession() != nil) == (rhs != "false")
		}
	case "actor.is_single":
		if p := ctx.People["actor"]; p != nil {
			return (p.Spouse == nil && p.Age >= ageOfAdulthood) == (rhs != "false")
		}
	case "weather":
		return m.checkWeatherCondition(rhs, ctx.RegionID)
	case "disaster":
		return m.hasRecentDisaster(rhs, 3, false, ctx.RegionID)
	case "world.magic":
		return strings.EqualFold(m.MagicLevel.String(), rhs)
	}
	return false
}

func (m *Civ) executeStorylet(st *contentpacks.StoryletDef, ctx *StoryletContext, b *contentpacks.CompiledBundle) {
	if len(st.Outcomes) == 0 {
		return
	}
	actor := ctx.People["actor"]
	target := ctx.People["target"]
	city := ctx.Cities["city"]
	ctx.Vars = m.buildTemplateVars(actor, target, city, ctx.RegionID)
	ctx.Tags = m.buildTemplateTags(ctx.RegionID, "")
	if ctx.Assigned == nil {
		ctx.Assigned = make(map[string]string)
	}
	// Seed convenient fixed genstory tokens from bound world entities if not already set.
	seedFixed := func(k, v string) {
		if v == "" {
			return
		}
		if _, exists := ctx.Assigned[k]; !exists {
			ctx.Assigned[k] = v
			ctx.Assigned["["+k+"]"] = v
		}
	}
	if actor != nil {
		seedFixed("actor", actor.Name())
		seedFixed("owner", actor.FirstName)
		seedFixed("hero", actor.Name())
	}
	if target != nil {
		seedFixed("target", target.Name())
	}
	if city != nil {
		seedFixed("city", city.Name)
	}
	// Pre-evaluate storylet `assign:` rules in deterministic key order!
	if len(st.Assign) > 0 {
		aKeys := make([]string, 0, len(st.Assign))
		for k := range st.Assign {
			aKeys = append(aKeys, k)
		}
		sort.Strings(aKeys)
		for _, k := range aKeys {
			val := b.Phrases.ExpandWithState(st.Assign[k], ctx.Vars, ctx.Tags, ctx.Assigned, m.Rand)
			cleanKey := strings.TrimSuffix(strings.TrimPrefix(k, "["), "]")
			ctx.Assigned[cleanKey] = val
			ctx.Assigned["["+cleanKey+"]"] = val
		}
	}

	// Filter outcome branches by per-outcome `when:` conditions!
	// Non-fallback eligible outcomes take priority; `fallback: true` outcomes catch the rest.
	var eligible, fallbacks []contentpacks.OutcomeDef
	for _, out := range st.Outcomes {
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
		return
	}

	// Roll outcome using base weights * matching trait/status/weather/court modifiers.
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
		return
	}
	r := m.Rand.Float64() * totalW
	acc := 0.0
	chosen := pool[len(pool)-1]
	for i, w := range weights {
		acc += w
		if r <= acc {
			chosen = pool[i]
			break
		}
	}

	if chosen.Tone != "" {
		ctx.Tags["tone"] = chosen.Tone
	}

	// Render prose through the PhraseBank (expands [var/pool:mod], #symbols#, and {vars} while storing Assigned state!).
	tpl := chosen.Text[m.Rand.Intn(len(chosen.Text))]
	msg := b.Phrases.ExpandWithState(tpl, ctx.Vars, ctx.Tags, ctx.Assigned, m.Rand)

	// Record causal event first so effects (like schedule_followup or record_secret) can link to it!
	primaryRef := ObjectReference{Type: ObjectTypeCity, ID: ctx.RegionID}
	var parts []ObjectReference
	if actor != nil {
		primaryRef = actor.Ref()
		parts = append(parts, actor.Ref())
	}
	if target != nil {
		parts = append(parts, target.Ref())
	}
	if city != nil {
		parts = append(parts, city.Ref())
	}
	evType := chosen.EventType
	if evType == "" {
		evType = "storylet"
	}
	tags := append([]string(nil), st.Tags...)
	tags = append(tags, chosen.Tags...)
	ev := m.History.AddCausalEvent(evType, msg, primaryRef, EventMeta{
		Participants: parts,
		RegionID:     ctx.RegionID,
		CauseEventID: ctx.CauseEventID,
		Tags:         tags,
		DramaWeight:  st.DramaWeight,
	})

	// Execute outcome effects.
	for _, eff := range chosen.Effects {
		m.applyStoryletEffect(eff, ctx, b, ev.EventID)
	}

	// Update runtime stats & recent feed.
	curYear := m.Geo.Calendar.GetYear()
	m.Storylets.LastFiredYear[st.ID] = curYear
	m.Storylets.Occurrences[st.ID]++
	m.Storylets.RecentFired = append(m.Storylets.RecentFired, FiredStoryletRecord{
		Year:       curYear,
		PackID:     st.PackID,
		StoryletID: st.ID,
		Title:      st.Title,
		OutcomeID:  chosen.ID,
		Message:    msg,
		RegionID:   ctx.RegionID,
		EventID:    ev.EventID,
	})
	if len(m.Storylets.RecentFired) > 40 {
		m.Storylets.RecentFired = m.Storylets.RecentFired[len(m.Storylets.RecentFired)-40:]
	}
	if actor != nil {
		m.Archive.RecordPerson(actor)
	}
	if target != nil {
		m.Archive.RecordPerson(target)
	}
}

func (m *Civ) applyStoryletEffect(eff contentpacks.EffectDef, ctx *StoryletContext, b *contentpacks.CompiledBundle, eventID int) {
	if fn, ok := m.customEffects[eff.Op]; ok {
		_ = fn(m, ctx, eff.Params)
		return
	}

	expandStr := func(key string) string {
		s, _ := eff.Params[key].(string)
		if s == "" {
			return ""
		}
		return b.Phrases.ExpandWithState(s, ctx.Vars, ctx.Tags, ctx.Assigned, m.Rand)
	}
	resolvePerson := func(key string) *Person {
		role, _ := eff.Params[key].(string)
		if role == "" {
			role = "actor"
		}
		return ctx.People[role]
	}

	switch eff.Op {
	case "add_stress":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			delta := asFloat(eff.Params["delta"], 10)
			reason := expandStr("reason")
			if delta >= 0 {
				m.addStress(p, delta, reason)
			} else {
				p.Stress = math.Max(0, p.Stress+delta)
			}
		}
	case "add_opinion":
		from := resolvePerson("from")
		to := resolvePerson("to")
		if from != nil && to != nil && from.Opinions != nil {
			from.Opinions.AddOpinion(to, asFloat(eff.Params["delta"], 0), nil)
		}
	case "grant_gold":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			p.Gold = math.Max(0, p.Gold+asFloat(eff.Params["delta"], 0))
		}
	case "add_popularity":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			p.Popularity.Add(asFloat(eff.Params["delta"], 0))
		}
	case "add_karma":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			p.Karma.Add(asFloat(eff.Params["delta"], 0))
		}
	case "damage_reputation":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			amt := parseRepAmount(eff.Params["amount"], 0.22)
			p.Popularity.Add(-amt)
		}
	case "boost_reputation":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			amt := parseRepAmount(eff.Params["amount"], 0.22)
			p.Popularity.Add(amt)
		}
	case "add_epithet":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			ep := expandStr("epithet")
			if ep != "" && p.NickName == "" {
				p.NickName = ep
			}
		}
	case "set_epithet":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			ep := expandStr("epithet")
			force, _ := eff.Params["force"].(bool)
			if ep != "" && (force || p.NickName == "") {
				p.NickName = ep
			}
		}
	case "add_trait":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			tn, _ := eff.Params["trait"].(string)
			if tr, ok := traitByName(tn); ok {
				p.Traits |= tr
			}
		}
	case "remove_trait":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			tn, _ := eff.Params["trait"].(string)
			if tr, ok := traitByName(tn); ok {
				p.Traits &^= tr
			}
		}
	case "add_status":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			tag := expandStr("tag")
			label := expandStr("label")
			dur := int64(asFloat(eff.Params["duration_years"], 0))
			curY := m.Geo.Calendar.GetYear()
			var exp int64
			if dur > 0 {
				exp = curY + dur
			}
			p.AddStatus(PersonStatus{
				Tag:         tag,
				Label:       label,
				SinceYear:   curY,
				ExpiresYear: exp,
				Source:      storyTitle(ctx),
			})
		}
	case "remove_status":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			p.RemoveStatus(expandStr("tag"))
		}
	case "set_var":
		k, _ := eff.Params["key"].(string)
		val := expandStr("value")
		if k != "" {
			clean := strings.TrimSuffix(strings.TrimPrefix(k, "["), "]")
			ctx.Assigned[clean] = val
			ctx.Assigned["["+clean+"]"] = val
		}
	case "usurp_throne":
		usurper := resolvePerson("who")
		city := ctx.Cities["city"]
		if city == nil && usurper != nil {
			city = usurper.City
		}
		if usurper != nil && !usurper.Dead() && city != nil && city.GoverningPeople != nil && city.GoverningPeople.Leadership != nil {
			oldLeader := city.GoverningPeople.Leadership.Leader
			city.GoverningPeople.Leadership.Leader = usurper
			usurper.City = city
			if usurper.Title == "" {
				usurper.Title = "Ruler"
			}
			usurper.Popularity.Add(0.15)
			if oldLeader != nil && oldLeader != usurper && !oldLeader.Dead() {
				oldLeader.AddStatus(PersonStatus{
					Tag:       "deposed",
					Label:     "Deposed Ruler",
					SinceYear: m.Geo.Calendar.GetYear(),
					Source:    storyTitle(ctx),
				})
				if oldLeader.Opinions != nil {
					oldLeader.Opinions.AddOpinion(usurper, -0.95, nil)
				}
				oldLeader.AddGrudge(usurper, "usurped their throne", m.Geo.Calendar.GetYear(), 1.0)
				m.Archive.RecordPerson(oldLeader)
				m.onPersonDeposed(oldLeader, usurper, city, eventID)
			}
		}
	case "gain_archenemy":
		p := resolvePerson("who")
		rival := resolvePerson("target")
		if rival == nil || rival == p || rival.Dead() {
			// Pick a random living notable in the realm as a brand-new archenemy!
			for _, cand := range m.People {
				if cand != nil && cand != p && !cand.Dead() && cand.Age >= ageOfAdulthood {
					rival = cand
					if p != nil && cand.City == p.City {
						break
					}
				}
			}
		}
		if p != nil && rival != nil && !p.Dead() && !rival.Dead() {
			if p.Opinions != nil {
				p.Opinions.AddOpinion(rival, -0.95, nil)
			}
			if rival.Opinions != nil {
				rival.Opinions.AddOpinion(p, -0.95, nil)
			}
			ctx.People["target"] = rival
			ctx.Assigned["archenemy"] = rival.Name()
			ctx.Assigned["[archenemy]"] = rival.Name()
			m.Archive.RecordPerson(rival)
		}
	case "trigger_mental_break":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			reason := expandStr("reason")
			if reason == "" {
				reason = "shattering royal madness"
			}
			m.addStress(p, 110, reason)
		}
	case "record_secret":
		if subj := resolvePerson("subject"); subj != nil {
			kind := expandStr("kind")
			if kind == "" {
				kind = "DarkSecret"
			}
			m.recordSecret(kind, subj, expandStr("summary"), nil, eventID)
		}
	case "plant_rumor":
		if target := resolvePerson("target"); target != nil {
			isTrue, _ := eff.Params["is_true"].(bool)
			m.plantRumor(target, ctx.People["actor"], expandStr("text"), isTrue, 0, eventID)
		}
	case "spawn_artifact":
		if owner := resolvePerson("owner"); owner != nil && !owner.Dead() {
			name := expandStr("name")
			mat := expandStr("material")
			eng := expandStr("engraving")
			if name == "" {
				name = "Heirloom Relic"
			}
			if mat == "" {
				mat = "burnished bronze"
			}
			art := m.createLegendaryArtifact(owner, ArtifactKindRelic, name, mat, eventID, eng, "")
			m.Artifacts = append(m.Artifacts, art)
			owner.Artifacts = append(owner.Artifacts, art)
		}
	case "add_tradition":
		cult := m.GetCulture(ctx.RegionID)
		if cult != nil {
			id := expandStr("id")
			name := expandStr("name")
			desc := expandStr("description")
			if id == "" {
				id = strings.ToLower(strings.ReplaceAll(name, " ", "_"))
			}
			if name != "" {
				cult.AddTradition(CultureTradition{
					ID:          id,
					Name:        name,
					Description: desc,
					OriginYear:  m.Geo.Calendar.GetYear(),
				})
			}
		}
	case "start_feud":
		pA := resolvePerson("who")
		pB := resolvePerson("target")
		if pA != nil && pB != nil && pA.LastName != "" && pB.LastName != "" && pA.LastName != pB.LastName {
			hA := m.findHouseByLastName(pA.LastName)
			hB := m.findHouseByLastName(pB.LastName)
			if hA != nil && hB != nil && !m.hasHouseFeud(hA.ID, hB.ID) {
				m.HouseFeuds = append(m.HouseFeuds, &HouseFeud{
					ID:           len(m.HouseFeuds) + 1,
					Name:         fmt.Sprintf("The Blood Feud of %s and %s", hA.Name, hB.Name),
					HouseAID:     hA.ID,
					HouseAName:   hA.Name,
					HouseBID:     hB.ID,
					HouseBName:   hB.Name,
					StartYear:    m.Geo.Calendar.GetYear(),
					Cause:        expandStr("cause"),
					CauseEventID: eventID,
					RegionID:     ctx.RegionID,
					Active:       true,
				})
			}
		}
	case "kill_person":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			cause := expandStr("cause")
			if cause == "" {
				cause = "a sudden tragedy"
			}
			m.killPersonWithKiller(p, cause, ctx.People["actor"])
		}
	case "imprison_person":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			dur := int64(asFloat(eff.Params["duration_years"], 5))
			if dur <= 0 {
				dur = 5
			}
			reason := expandStr("reason")
			if reason == "" {
				reason = "arrested by the city watch"
			}
			curY := m.Geo.Calendar.GetYear()
			p.AddStatus(PersonStatus{
				Tag:         "imprisoned",
				Label:       "Imprisoned",
				SinceYear:   curY,
				ExpiresYear: curY + dur,
				Source:      reason,
			})
			p.Popularity.Add(-0.20)
			m.Archive.RecordPerson(p)
			// Trigger cross-scheme disruption if the arrested person was scheming or a co-conspirator!
			perp := ctx.People["actor"]
			if perp == p {
				perp = nil
			}
			m.onPersonIncapacitated(p, "imprisoned", reason, perp, eventID)
		}
	case "release_person":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			p.RemoveStatus("imprisoned")
			m.Archive.RecordPerson(p)
		}
	case "steal_artifact":
		from := resolvePerson("from")
		to := resolvePerson("to")
		if from != nil && to != nil && from != to && !to.Dead() && len(from.Artifacts) > 0 {
			art := from.Artifacts[0]
			from.transferArtifact(m, art, to)
			from.AddGrudge(to, fmt.Sprintf("stole %s", art.NameWithArticle()), m.Geo.Calendar.GetYear(), 0.85)
			if from.Opinions != nil {
				from.Opinions.AddOpinion(to, -0.80, nil)
			}
			m.Archive.RecordPerson(from)
			m.Archive.RecordPerson(to)
		}
	case "record_grudge":
		who := resolvePerson("who")
		against := resolvePerson("against")
		if against == nil {
			against = ctx.People["target"]
		}
		reason := expandStr("reason")
		if reason == "" {
			reason = "a bitter slight"
		}
		sev := asFloat(eff.Params["severity"], 0.65)
		if who != nil && against != nil && who != against && !who.Dead() {
			who.AddGrudge(against, reason, m.Geo.Calendar.GetYear(), sev)
			if who.Opinions != nil {
				who.Opinions.AddOpinion(against, -0.55*sev, nil)
			}
			m.Archive.RecordPerson(who)
		}
	case "marry_person":
		pA := resolvePerson("who")
		pB := resolvePerson("target")
		if pA != nil && pB != nil && pA != pB && !pA.Dead() && !pB.Dead() && pA.Spouse == nil && pB.Spouse == nil {
			pA.Spouse = pB
			pB.Spouse = pA
			pA.RemoveStatus("lovesick_obsessed")
			pA.RemoveStatus("heartbroken")
			if pA.Opinions != nil {
				pA.Opinions.AddOpinion(pB, 0.85, nil)
			}
			if pB.Opinions != nil {
				pB.Opinions.AddOpinion(pA, 0.85, nil)
			}
			pA.SetObsession(pB, "Love", "wedded bliss", m.Geo.Calendar.GetYear(), 0.9)
			pA.Stress = math.Max(0, pA.Stress-30)
			m.Archive.RecordPerson(pA)
			m.Archive.RecordPerson(pB)
		}
	case "set_obsession":
		who := resolvePerson("who")
		target := resolvePerson("target")
		kind := expandStr("kind")
		if kind == "" {
			kind = "Obsession"
		}
		reason := expandStr("reason")
		if reason == "" {
			reason = "consuming infatuation"
		}
		intensity := asFloat(eff.Params["intensity"], 0.75)
		if who != nil && target != nil && who != target && !who.Dead() {
			who.SetObsession(target, kind, reason, m.Geo.Calendar.GetYear(), intensity)
			if strings.EqualFold(kind, "Obsession") {
				who.AddStatus(PersonStatus{
					Tag:         "lovesick_obsessed",
					Label:       "Lovesick & Obsessed",
					SinceYear:   m.Geo.Calendar.GetYear(),
					ExpiresYear: m.Geo.Calendar.GetYear() + 14,
					Source:      "Fixated on " + target.Name(),
				})
			}
			m.Archive.RecordPerson(who)
		}
	case "flip_obsession_to_hate":
		who := resolvePerson("who")
		target := resolvePerson("target")
		reason := expandStr("reason")
		if reason == "" {
			reason = "scorned love turned to venomous hatred"
		}
		if who != nil && target != nil && who != target && !who.Dead() {
			curY := m.Geo.Calendar.GetYear()
			who.RemoveStatus("lovesick_obsessed")
			who.SetObsession(target, "Hatred", reason, curY, 1.0)
			who.AddGrudge(target, reason, curY, 0.95)
			if who.Opinions != nil {
				who.Opinions.AddOpinion(target, -0.95, nil)
			}
			m.addVow(who, VowVengeance, target.Ref(), target.Name(), fmt.Sprintf("ruin %s after %s", target.Name(), reason))
			m.Archive.RecordPerson(who)
		}
	case "schedule_followup":
		targetEvent, _ := eff.Params["event"].(string)
		if targetEvent == "" {
			return
		}
		dMin := int(asFloat(eff.Params["delay_min"], 1))
		dMax := int(asFloat(eff.Params["delay_max"], float64(dMin+2)))
		if dMax < dMin {
			dMax = dMin
		}
		delay := dMin
		if dMax > dMin {
			delay += m.Rand.Intn(dMax - dMin + 1)
		}
		boundPeople := make(map[string]int, len(ctx.People))
		for k, p := range ctx.People {
			if p != nil {
				boundPeople[k] = p.ID
			}
		}
		cityID := 0
		if c := ctx.Cities["city"]; c != nil {
			cityID = c.ID
		}
		assignedCopy := make(map[string]string, len(ctx.Assigned))
		for k, v := range ctx.Assigned {
			assignedCopy[k] = v
		}
		var waitConds []contentpacks.ConditionDef
		if rawWait, ok := eff.Params["wait_until"].([]any); ok {
			for _, item := range rawWait {
				if mp, ok := item.(map[string]any); ok {
					chk, _ := mp["check"].(string)
					neg, _ := mp["not"].(bool)
					args, _ := mp["args"].(map[string]any)
					if chk != "" {
						waitConds = append(waitConds, contentpacks.ConditionDef{Check: chk, Args: args, Not: neg})
					}
				}
			}
		}
		var expYear int64
		if maxW := int64(asFloat(eff.Params["max_wait_years"], 0)); maxW > 0 {
			expYear = m.Geo.Calendar.GetYear() + int64(delay) + maxW
		}
		timeoutEv, _ := eff.Params["on_timeout"].(string)
		m.Storylets.Scheduled = append(m.Storylets.Scheduled, &ScheduledStorylet{
			StoryletID:     targetEvent,
			FireYear:       m.Geo.Calendar.GetYear() + int64(delay),
			ExpiresYear:    expYear,
			WaitUntil:      waitConds,
			TimeoutEventID: timeoutEv,
			BoundPeopleIDs: boundPeople,
			BoundCityID:    cityID,
			RegionID:       ctx.RegionID,
			CauseEventID:   eventID,
			Assigned:       assignedCopy,
		})
	}
}

func parseRepAmount(v any, def float64) float64 {
	if s, ok := v.(string); ok {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "light", "minor":
			return 0.12
		case "moderate", "medium":
			return 0.24
		case "severe", "major":
			return 0.40
		}
	}
	return asFloat(v, def)
}

func asFloat(v any, def float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return def
	}
}
