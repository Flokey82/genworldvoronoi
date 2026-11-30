package civ2

import (
	"fmt"
	"math"
	"strings"

	"github.com/Flokey82/genworldvoronoi/contentpacks"
)

// ScheduledStorylet holds a delayed follow-up storylet queued by an earlier event.
type ScheduledStorylet struct {
	StoryletID     string         `json:"storylet_id"`
	FireYear       int64          `json:"fire_year"`
	BoundPeopleIDs map[string]int `json:"bound_people_ids,omitempty"`
	BoundCityID    int            `json:"bound_city_id,omitempty"`
	RegionID       int            `json:"region_id"`
	CauseEventID   int            `json:"cause_event_id"`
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

	// 1. Fire any scheduled follow-up events that are due this year!
	var remaining []*ScheduledStorylet
	for _, sched := range m.Storylets.Scheduled {
		if sched.FireYear > curYear {
			remaining = append(remaining, sched)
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
		m.executeStorylet(st, ctx, b)
	}
	m.Storylets.Scheduled = remaining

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
	case "target.trait":
		if p := ctx.People["target"]; p != nil {
			if tr, ok := traitByName(rhs); ok {
				return p.Traits.HasTrait(tr)
			}
		}
	case "actor.education":
		if p := ctx.People["actor"]; p != nil {
			return strings.EqualFold(p.Education, rhs)
		}
	case "city.has_role":
		return m.cityHasCourtRole(ctx.Cities["city"], rhs)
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

	// Roll outcome using base weights * matching trait/court modifiers.
	weights := make([]float64, len(st.Outcomes))
	totalW := 0.0
	for i, out := range st.Outcomes {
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
	chosen := st.Outcomes[len(st.Outcomes)-1]
	for i, w := range weights {
		acc += w
		if r <= acc {
			chosen = st.Outcomes[i]
			break
		}
	}

	if chosen.Tone != "" {
		ctx.Tags["tone"] = chosen.Tone
	}

	// Render prose through the PhraseBank (expands #symbols# and {vars}).
	tpl := chosen.Text[m.Rand.Intn(len(chosen.Text))]
	msg := b.Phrases.ExpandText(tpl, ctx.Vars, ctx.Tags, m.Rand)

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
		return b.Phrases.ExpandText(s, ctx.Vars, ctx.Tags, m.Rand)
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
	case "add_epithet":
		if p := resolvePerson("who"); p != nil && !p.Dead() {
			ep := expandStr("epithet")
			if ep != "" && p.NickName == "" {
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
			m.killPerson(p, cause)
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
		m.Storylets.Scheduled = append(m.Storylets.Scheduled, &ScheduledStorylet{
			StoryletID:     targetEvent,
			FireYear:       m.Geo.Calendar.GetYear() + int64(delay),
			BoundPeopleIDs: boundPeople,
			BoundCityID:    cityID,
			RegionID:       ctx.RegionID,
			CauseEventID:   eventID,
		})
	}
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
