package civ2

import (
	"fmt"
	"math"
	"strings"

	"github.com/Flokey82/genetics/geneticshuman"
)

// Secret represents a hidden deed known only to participants until discovered or exposed.
type Secret struct {
	ID           int    `json:"id"`
	Kind         string `json:"kind"` // "Poisoning", "ForbiddenLove", "GateBetrayal", "ShadowPact", "Conspiracy", "Embezzlement"
	SubjectID    int    `json:"subject_id"`
	SubjectName  string `json:"subject_name"`
	Summary      string `json:"summary"`
	RegionID     int    `json:"region_id"`
	Year         int64  `json:"year"`
	KnownBy      []int  `json:"known_by"`
	Exposed      bool   `json:"exposed"`
	ExposedYear  int64  `json:"exposed_year,omitempty"`
	CauseEventID int    `json:"cause_event_id,omitempty"`
}

// Hook represents blackmail leverage held by one person over another based on a Secret.
type Hook struct {
	ID         int    `json:"id"`
	HolderID   int    `json:"holder_id"`
	HolderName string `json:"holder_name"`
	TargetID   int    `json:"target_id"`
	TargetName string `json:"target_name"`
	SecretID   int    `json:"secret_id"`
	Year       int64  `json:"year"`
	Used       bool   `json:"used"`
	Outcome    string `json:"outcome,omitempty"`
}

// Rumor represents a whisper (true leak or fabricated slander) spreading along trade routes.
type Rumor struct {
	ID             int    `json:"id"`
	Text           string `json:"text"`
	TargetID       int    `json:"target_id"`
	TargetName     string `json:"target_name"`
	PlanterID      int    `json:"planter_id,omitempty"`
	PlanterName    string `json:"planter_name,omitempty"`
	OriginCityID   int    `json:"origin_city_id"`
	ReachedCityIDs []int  `json:"reached_city_ids"`
	IsTrue         bool   `json:"is_true"`
	SecretID       int    `json:"secret_id,omitempty"`
	Year           int64  `json:"year"`
	Resolved       bool   `json:"resolved"`
	Outcome        string `json:"outcome,omitempty"`
	CauseEventID   int    `json:"cause_event_id,omitempty"`
}

// SchemeKind classifies a multi-year conspiracy.
type SchemeKind string

const (
	SchemeAssassinate   SchemeKind = "Assassinate"
	SchemeCoup          SchemeKind = "Palace Coup"
	SchemeStealHeirloom SchemeKind = "Heirloom Heist"
	SchemeSlander       SchemeKind = "Slander Campaign"
)

// Scheme models a multi-year conspiracy with recruited co-conspirators, secrecy,
// and counter-intrigue by loyal Spymasters.
type Scheme struct {
	ID             int        `json:"id"`
	Kind           SchemeKind `json:"kind"`
	LeaderID       int        `json:"leader_id"`
	LeaderName     string     `json:"leader_name"`
	TargetID       int        `json:"target_id"`
	TargetName     string     `json:"target_name"`
	Motive         string     `json:"motive"`
	CoConspirators []int      `json:"co_conspirators,omitempty"`
	CoNames        []string   `json:"co_names,omitempty"`
	RegionID       int        `json:"region_id"`
	Progress       float64    `json:"progress"` // 0..100
	Secrecy        float64    `json:"secrecy"`  // 0..100
	StartYear      int64      `json:"start_year"`
	EndYear        int64      `json:"end_year,omitempty"`
	CauseEventID   int        `json:"cause_event_id,omitempty"`
	Status         string     `json:"status"` // "Active", "Succeeded", "Foiled", "Abandoned"
	Outcome        string     `json:"outcome,omitempty"`
}

// addStress adjusts a person's Stress [0..100] and triggers a trait-driven Mental Break at >=100.
func (m *Civ) addStress(p *Person, delta float64, reason string) {
	if p == nil || p.Dead() {
		return
	}
	// Calm or Content traits dampen stress; Paranoid or Neuroticism amplify it.
	if delta > 0 {
		if p.Traits.HasTrait(geneticshuman.TraitCalm) || p.Traits.HasTrait(geneticshuman.TraitContent) {
			delta *= 0.72
		}
		if p.Traits.HasTrait(geneticshuman.TraitParanoid) || p.Personality.Neuroticism > 65 {
			delta *= 1.30
		}
	}
	p.Stress = math.Max(0, math.Min(100, p.Stress+delta))
	if p.Stress >= 100 {
		m.triggerMentalBreak(p, reason)
	}
}

func (m *Civ) triggerMentalBreak(p *Person, trigger string) {
	if p == nil || p.Dead() {
		return
	}
	p.Stress = 35.0 // Exhaustion resets peak stress after breaking.
	if trigger == "" {
		trigger = "mounting pressure"
	}

	switch {
	case p.Traits.HasTrait(geneticshuman.TraitAggressive) || p.Traits.HasTrait(geneticshuman.TraitCruel):
		// FIT OF RAGE!
		nem := p.Opinions.GetNemesis()
		p.Karma.Add(-0.18)
		if p.NickName == "" {
			p.NickName = "the Wrathful"
		}
		if nem != nil && !nem.Dead() {
			ev := m.History.AddCausalEvent("mental_break",
				fmt.Sprintf("Pushed past endurance by %s, %s erupted in a blinding Fit of Rage and publicly struck %s, swearing eternal enmity!",
					trigger, p.Name(), nem.Name()),
				p.Ref(), EventMeta{
					Participants: []ObjectReference{p.Ref(), nem.Ref()},
					RegionID:     p.Region,
					Tags:         []string{"mental_break", "rage", "tragic", "conflict"},
					DramaWeight:  7.8,
				})
			p.Opinions.AddOpinion(nem, -0.8, ev)
			nem.Opinions.AddOpinion(p, -0.8, ev)
			// If both lead cities, this rage can spark an immediate war!
			if p.City != nil && nem.City != nil && p.City.ID != nem.City.ID && entityLeader(p.City) == p {
				m.startNamedWar(p.City, nem.City, CasusOathBroken, ev.EventID)
			}
		} else {
			m.History.AddCausalEvent("mental_break",
				fmt.Sprintf("Overwhelmed by %s, %s flew into a terrifying Fit of Rage that sent their household fleeing in fear.",
					trigger, p.Name()),
				p.Ref(), EventMeta{
					Participants: []ObjectReference{p.Ref()},
					RegionID:     p.Region,
					Tags:         []string{"mental_break", "rage", "tragic"},
					DramaWeight:  6.5,
				})
		}

	case p.Traits.HasTrait(geneticshuman.TraitParanoid):
		// PARANOID PURGE of an advisor!
		var scapegoat *Person
		if p.City != nil && p.City.GoverningPeople != nil && p.City.GoverningPeople.Court != nil {
			for _, cm := range p.City.GoverningPeople.Court.Members {
				if cm.Person != nil && !cm.Person.Dead() {
					scapegoat = cm.Person
					cm.Person.CourtRole = RoleNone
					cm.Person.CourtEntity = ""
					break
				}
			}
		}
		p.Karma.Add(-0.15)
		p.Popularity.Add(-0.20)
		if p.NickName == "" {
			p.NickName = "the Suspicious"
		}
		if scapegoat != nil {
			ev := m.History.AddCausalEvent("mental_break",
				fmt.Sprintf("Consumed by paranoid dread after %s, %s purged their own loyal councilor %s from court on baseless charges of treason!",
					trigger, p.Name(), scapegoat.Name()),
				p.Ref(), EventMeta{
					Participants: []ObjectReference{p.Ref(), scapegoat.Ref()},
					RegionID:     p.Region,
					Tags:         []string{"mental_break", "paranoid_purge", "betrayal", "tragic"},
					DramaWeight:  8.0,
				})
			scapegoat.Opinions.AddOpinion(p, -0.9, ev)
		}

	case p.Personality.Openness >= 62:
		// OBSESSIVE FEY MOOD!
		p.Stress = 20.0
		m.History.AddCausalEvent("mental_break",
			fmt.Sprintf("Driven to the brink by %s, %s locked themselves in a candlelit workshop in an obsessive creative frenzy.",
				trigger, p.Name()),
			p.Ref(), EventMeta{
				Participants: []ObjectReference{p.Ref()},
				RegionID:     p.Region,
				Tags:         []string{"mental_break", "masterwork"},
				DramaWeight:  6.0,
			})
		m.triggerFeyMoodMasterwork()

	default:
		// MELANCHOLIC WITHDRAWAL
		p.Popularity.Add(-0.12)
		m.History.AddCausalEvent("mental_break",
			fmt.Sprintf("Broken in spirit by %s, %s withdrew from public life into brooding solitude, leaving advisors to govern in their stead.",
				trigger, p.Name()),
			p.Ref(), EventMeta{
				Participants: []ObjectReference{p.Ref()},
				RegionID:     p.Region,
				Tags:         []string{"mental_break", "tragic"},
				DramaWeight:  5.8,
			})
	}
	m.Archive.RecordPerson(p)
}

func (m *Civ) recordSecret(kind string, subject *Person, summary string, knownBy []int, causeEventID int) *Secret {
	if subject == nil {
		return nil
	}
	seen := map[int]bool{subject.ID: true}
	kn := []int{subject.ID}
	for _, id := range knownBy {
		if id > 0 && !seen[id] {
			seen[id] = true
			kn = append(kn, id)
		}
	}
	sec := &Secret{
		ID:           len(m.Secrets) + 1,
		Kind:         kind,
		SubjectID:    subject.ID,
		SubjectName:  subject.Name(),
		Summary:      summary,
		RegionID:     subject.Region,
		Year:         m.Geo.Calendar.GetYear(),
		KnownBy:      kn,
		CauseEventID: causeEventID,
	}
	m.Secrets = append(m.Secrets, sec)
	return sec
}

func (s *Secret) isKnownBy(personID int) bool {
	for _, id := range s.KnownBy {
		if id == personID {
			return true
		}
	}
	return false
}

// tickIntrigue runs the yearly Crusader Kings–style psychology & intrigue loop:
// 1. Trait-driven stress drift & envy grudges
// 2. Spy discovery of Secrets -> Blackmail Hooks (extortion or public exposure)
// 3. Rumors & fabricated slanders propagating along trade routes (and reactions!)
// 4. Multi-year Conspiracies (Schemes) recruiting insiders & resolving vs. Spymasters
func (m *Civ) tickIntrigue() {
	if len(m.People) < 4 {
		return
	}

	// 1. Natural Stress drift (trait conflicts & healing) + Envy Grudges.
	m.tickStressAndEnvy()

	// 2. Spies uncover Secrets & act on Blackmail Hooks.
	m.tickSecretsAndHooks()

	// 3. Rumors & Slanders spread along trade routes and trigger reactions.
	m.tickRumors()

	// 4. Launch & advance Multi-Year Schemes (Conspiracies).
	m.tickSchemes()
}

func (m *Civ) tickStressAndEnvy() {
	for _, p := range m.People {
		if p.Dead() || p.Age < ageOfAdulthood {
			continue
		}
		// Gentle natural recovery each year.
		if p.Stress > 0 {
			p.Stress = math.Max(0, p.Stress-6.0)
		}
		// Kind or Content rulers suffer stress during active wars!
		if p.City != nil && entityLeader(p.City) == p {
			for _, w := range m.Wars {
				if w.Active && (w.AttackerRef == p.City.Ref() || w.DefenderRef == p.City.Ref()) {
					if p.Traits.HasTrait(geneticshuman.TraitKind) || p.Traits.HasTrait(geneticshuman.TraitContent) {
						m.addStress(p, 16.0, "the bloodshed of war")
					}
					break
				}
			}
		}
		// Paranoid notables accumulate quiet baseline stress.
		if p.Traits.HasTrait(geneticshuman.TraitParanoid) && m.Rand.Float64() < 0.25 {
			m.addStress(p, 12.0, "relentless suspicion of unseen enemies")
		}
	}

	// Envy Grudges: Ambitious/Cruel notables grow envious of peers with higher renown, wealth, or heirlooms!
	if m.Rand.Float64() < 0.14 {
		for tries := 0; tries < 12; tries++ {
			envious := m.People[m.Rand.Intn(len(m.People))]
			if envious.Dead() || envious.Age < ageOfAdulthood {
				continue
			}
			if !envious.Traits.HasTrait(geneticshuman.TraitAmbitious) && !envious.Traits.HasTrait(geneticshuman.TraitCruel) {
				continue
			}
			// Find a wealthier/more renowned peer in the same region or culture.
			var rival *Person
			for _, other := range m.People {
				if other == envious || other.Dead() || other.Age < ageOfAdulthood {
					continue
				}
				sameArea := other.Region == envious.Region || (envious.Culture != nil && other.Culture != nil && envious.Culture.ID == other.Culture.ID)
				if !sameArea {
					continue
				}
				if float64(other.Popularity) > float64(envious.Popularity)+0.15 || len(other.Artifacts) > len(envious.Artifacts) || other.Gold > envious.Gold+80 {
					rival = other
					break
				}
			}
			if rival == nil {
				continue
			}
			reason := "renown and standing"
			if len(rival.Artifacts) > len(envious.Artifacts) {
				reason = fmt.Sprintf("possession of %s", rival.Artifacts[0].Name)
			} else if rival.Gold > envious.Gold+80 {
				reason = "vast merchant wealth"
			}
			ev := m.History.AddCausalEvent("envy",
				fmt.Sprintf("Consumed by bitter envy over %s's %s, %s nursed a quiet grudge in the shadows.",
					rival.Name(), reason, envious.Name()),
				envious.Ref(), EventMeta{
					Participants: []ObjectReference{envious.Ref(), rival.Ref()},
					RegionID:     envious.Region,
					Tags:         []string{"envy", "grudge", "intrigue"},
					DramaWeight:  5.0,
				})
			envious.Opinions.AddOpinion(rival, -0.65, ev)
			m.addStress(envious, 15.0, "gnawing envy of "+rival.Name())
			break
		}
	}
}

func (m *Civ) tickSecretsAndHooks() {
	// Occasionally seed a quiet Embezzlement or ShadowPact secret among Corrupting/Deceptive notables.
	if len(m.Secrets) < 30 && m.Rand.Float64() < 0.08 {
		for tries := 0; tries < 10; tries++ {
			p := m.People[m.Rand.Intn(len(m.People))]
			if p.Dead() || p.Age < ageOfAdulthood {
				continue
			}
			if p.Traits.HasTrait(geneticshuman.TraitDeceptive) || p.CourtRole == RoleAdvisor {
				kind := "Embezzlement"
				summary := fmt.Sprintf("%s secretly siphoned treasury silver into hidden coffers", p.Name())
				if p.ArcaneTalent >= 0.4 && m.MagicLevel != MagicNone && float64(p.Karma) < 0.45 {
					kind = "ShadowPact"
					summary = fmt.Sprintf("%s performed forbidden Shadow rituals beneath the city vaults", p.Name())
				}
				m.recordSecret(kind, p, summary, nil, 0)
				break
			}
		}
	}

	// Spymasters & Deceptive rivals hunt for unexposed Secrets -> Blackmail Hooks!
	if m.Rand.Float64() < 0.16 && len(m.Secrets) > 0 {
		hookCountForSecret := func(secretID int) int {
			c := 0
			for _, h := range m.Hooks {
				if h.SecretID == secretID {
					c++
				}
			}
			return c
		}
		for _, sec := range m.Secrets {
			if sec.Exposed || hookCountForSecret(sec.ID) >= 2 {
				continue
			}
			subj := m.findPersonByID(sec.SubjectID)
			if subj == nil || subj.Dead() {
				continue
			}
			// Find a Spymaster or Deceptive rival who doesn't yet know this secret.
			var spy *Person
			for _, p := range m.People {
				if p.Dead() || p.ID == subj.ID || sec.isKnownBy(p.ID) {
					continue
				}
				if p.CourtRole == RoleSpymaster || p.Traits.HasTrait(geneticshuman.TraitDeceptive) {
					spy = p
					break
				}
			}
			if spy == nil {
				continue
			}
			sec.KnownBy = append(sec.KnownBy, spy.ID)
			hook := &Hook{
				ID:         len(m.Hooks) + 1,
				HolderID:   spy.ID,
				HolderName: spy.Name(),
				TargetID:   subj.ID,
				TargetName: subj.Name(),
				SecretID:   sec.ID,
				Year:       m.Geo.Calendar.GetYear(),
			}
			m.Hooks = append(m.Hooks, hook)
			m.addStress(subj, 18.0, "being blackmailed by "+spy.Name())

			// Decide whether spy extorts quietly or exposes publicly!
			if spy.Opinions != nil && spy.Opinions.GetOpinion(subj) < -0.25 || m.Rand.Float64() < 0.48 {
				// EXPOSE THE SCANDAL PUBLICLY!
				sec.Exposed = true
				sec.ExposedYear = m.Geo.Calendar.GetYear()
				hook.Used = true
				hook.Outcome = "Exposed publicly"
				subj.Popularity.Add(-0.32)
				subj.Karma.Add(-0.15)
				ev := m.History.AddCausalEvent("scandal",
					fmt.Sprintf("Scandal rocked the realm! %s exposed a dark secret: %s — shattering %s's reputation.",
						spy.Name(), sec.Summary, subj.Name()),
					subj.Ref(), EventMeta{
						Participants: []ObjectReference{spy.Ref(), subj.Ref()},
						RegionID:     subj.Region,
						CauseEventID: sec.CauseEventID,
						Tags:         []string{"scandal", "secret", "intrigue", "tragic"},
						DramaWeight:  8.2,
					})
				subj.Opinions.AddOpinion(spy, -0.85, ev)
				// Spawn a true rumor carrying the scandal across trade lanes!
				m.plantRumor(subj, spy, sec.Summary, true, sec.ID, ev.EventID)
			} else {
				// BLACKMAIL EXTORTION!
				hook.Used = true
				extorted := math.Max(20, subj.Gold*0.35)
				subj.Gold = math.Max(0, subj.Gold-extorted)
				spy.Gold += extorted
				hook.Outcome = fmt.Sprintf("Extorted %.0f gold", extorted)
				m.History.AddCausalEvent("blackmail",
					fmt.Sprintf("Holding a dark secret over %s, %s quietly extorted %.0f gold under threat of public ruin.",
						subj.Name(), spy.Name(), extorted),
					spy.Ref(), EventMeta{
						Participants: []ObjectReference{spy.Ref(), subj.Ref()},
						RegionID:     subj.Region,
						CauseEventID: sec.CauseEventID,
						Tags:         []string{"blackmail", "secret", "intrigue"},
						DramaWeight:  6.4,
					})
			}
			break
		}
	}
}

func (m *Civ) plantRumor(target, planter *Person, text string, isTrue bool, secretID, causeEventID int) *Rumor {
	if target == nil {
		return nil
	}
	originCity := target.Region
	if target.City != nil {
		originCity = target.City.ID
	}
	r := &Rumor{
		ID:             len(m.Rumors) + 1,
		Text:           text,
		TargetID:       target.ID,
		TargetName:     target.Name(),
		OriginCityID:   originCity,
		ReachedCityIDs: []int{originCity},
		IsTrue:         isTrue,
		SecretID:       secretID,
		Year:           m.Geo.Calendar.GetYear(),
		CauseEventID:   causeEventID,
	}
	if planter != nil {
		r.PlanterID = planter.ID
		r.PlanterName = planter.Name()
	}
	m.Rumors = append(m.Rumors, r)
	return r
}

func (m *Civ) tickRumors() {
	// 1. Deceptive rivals occasionally plant a FABRICATED SLANDER rumor!
	if len(m.Rumors) < 25 && m.Rand.Float64() < 0.09 {
		for tries := 0; tries < 10; tries++ {
			slanderer := m.People[m.Rand.Intn(len(m.People))]
			if slanderer.Dead() || !slanderer.Traits.HasTrait(geneticshuman.TraitDeceptive) {
				continue
			}
			target := slanderer.Opinions.GetNemesis()
			if target == nil || target.Dead() {
				// Pick a prominent ruler from another city.
				for _, c := range m.Cities.Objects {
					if l := entityLeader(c); l != nil && l.ID != slanderer.ID {
						target = l
						break
					}
				}
			}
			if target == nil {
				continue
			}
			lies := []string{
				fmt.Sprintf("whispered that %s secretly poisoned the grain stores during the last drought", target.Name()),
				fmt.Sprintf("claimed %s struck a blood pact with Shadow sorcerers to betray their allies", target.Name()),
				fmt.Sprintf("spread tales that %s hired assassins against neighboring envoys", target.Name()),
			}
			text := lies[m.Rand.Intn(len(lies))]
			ev := m.History.AddCausalEvent("rumor",
				fmt.Sprintf("In a calculated slander, %s %s — letting merchants carry the lie from tavern to tavern.",
					slanderer.Name(), text),
				slanderer.Ref(), EventMeta{
					Participants: []ObjectReference{slanderer.Ref(), target.Ref()},
					RegionID:     slanderer.Region,
					Tags:         []string{"rumor", "slander", "intrigue"},
					DramaWeight:  6.2,
				})
			m.plantRumor(target, slanderer, text, false, 0, ev.EventID)
			break
		}
	}

	// 2. Propagate active rumors along TradeRoutes & resolve listener reactions!
	for _, rum := range m.Rumors {
		if rum.Resolved {
			continue
		}
		// Spread one hop along active trade routes.
		reached := make(map[int]bool, len(rum.ReachedCityIDs))
		for _, cid := range rum.ReachedCityIDs {
			reached[cid] = true
		}
		for _, tr := range m.TradeRoutes {
			if !tr.Active {
				continue
			}
			sID, dID := tr.Source.GetRegionID(), tr.Destination.GetRegionID()
			if reached[sID] && !reached[dID] {
				rum.ReachedCityIDs = append(rum.ReachedCityIDs, dID)
				reached[dID] = true
			} else if reached[dID] && !reached[sID] {
				rum.ReachedCityIDs = append(rum.ReachedCityIDs, sID)
				reached[sID] = true
			}
		}

		if m.Geo.Calendar.GetYear()-rum.Year < 2 {
			continue
		}
		rum.Resolved = true
		target := m.findPersonByID(rum.TargetID)
		planter := m.findPersonByID(rum.PlanterID)
		if target == nil || target.Dead() {
			rum.Outcome = "Faded after the subject's passing"
			continue
		}

		// Find a neighboring city ruler who heard the rumor.
		var listener *Person
		var listenerCity *City
		for _, cid := range rum.ReachedCityIDs {
			if c := m.Cities.Get(cid); c != nil {
				if l := entityLeader(c); l != nil && l.ID != target.ID && (planter == nil || l.ID != planter.ID) {
					listener = l
					listenerCity = c
					break
				}
			}
		}
		if listener == nil {
			rum.Outcome = "Died down as idle tavern gossip"
			continue
		}

		if !rum.IsTrue && (listener.Traits.HasTrait(geneticshuman.TraitParanoid) || listener.Traits.HasTrait(geneticshuman.TraitAggressive) || listener.Traits.HasTrait(geneticshuman.TraitTrusting)) && m.Rand.Float64() < 0.45 {
			// TRAGIC WAR OR RUPTURE OVER A FABRICATED LIE!
			listener.Opinions.AddOpinion(target, -0.85, nil)
			target.Popularity.Add(-0.18)
			m.addStress(target, 22.0, "false slander believed by "+listener.Name())
			rum.Outcome = fmt.Sprintf("Believed by %s — sparking open conflict over a lie!", listener.Name())
			ev := m.History.AddCausalEvent("rumor",
				fmt.Sprintf("Deceived by %s's fabricated slander, %s believed the lie against %s and broke all ties in fury!",
					rum.PlanterName, listener.Name(), target.Name()),
				listener.Ref(), EventMeta{
					Participants: []ObjectReference{listener.Ref(), target.Ref()},
					RegionID:     listener.Region,
					CauseEventID: rum.CauseEventID,
					Tags:         []string{"rumor", "slander", "tragic", "betrayal"},
					DramaWeight:  8.4,
				})
			if listenerCity != nil && target.City != nil && listenerCity.ID != target.City.ID {
				m.startNamedWar(listenerCity, target.City, CasusSlander, ev.EventID)
			}
		} else if !rum.IsTrue && planter != nil {
			// EXONERATION: Careful/Honest ruler or Spymaster uncovers the slanderer!
			planter.Popularity.Add(-0.25)
			planter.Karma.Add(-0.15)
			rum.Outcome = fmt.Sprintf("Exposed as a lie planted by %s", planter.Name())
			m.History.AddCausalEvent("rumor",
				fmt.Sprintf("%s investigated the whispers against %s and unmasked %s as the schemer behind the fabricated slander!",
					listener.Name(), target.Name(), planter.Name()),
				listener.Ref(), EventMeta{
					Participants: []ObjectReference{listener.Ref(), target.Ref(), planter.Ref()},
					RegionID:     listener.Region,
					CauseEventID: rum.CauseEventID,
					Tags:         []string{"rumor", "exoneration", "triumphant", "intrigue"},
					DramaWeight:  7.2,
				})
		} else {
			rum.Outcome = "Confirmed across distant bazaars"
			target.Popularity.Add(-0.10)
		}
	}
}

func (m *Civ) tickSchemes() {
	activeCount := 0
	for _, sc := range m.Schemes {
		if sc.Status == "Active" {
			activeCount++
		}
	}

	// 1. Launch a new motive-driven Scheme (capped at 4 concurrent active conspiracies).
	if activeCount < 4 && len(m.Schemes) < 35 && m.Rand.Float64() < 0.14 {
		m.tryStartScheme()
	}

	// 2. Advance active Schemes!
	for _, sc := range m.Schemes {
		if sc.Status != "Active" {
			continue
		}
		leader := m.findPersonByID(sc.LeaderID)
		target := m.findPersonByID(sc.TargetID)
		if leader == nil || leader.Dead() || target == nil || target.Dead() {
			sc.Status = "Abandoned"
			sc.EndYear = m.Geo.Calendar.GetYear()
			sc.Outcome = "Dissolved after key figures passed away"
			continue
		}

		// Recruit a co-conspirator who dislikes the target (e.g., disgruntled advisor or rival!).
		if len(sc.CoConspirators) < 3 {
			for _, p := range m.People {
				if p.Dead() || p.ID == leader.ID || p.ID == target.ID || p.Age < ageOfAdulthood {
					continue
				}
				alreadyIn := false
				for _, cid := range sc.CoConspirators {
					if cid == p.ID {
						alreadyIn = true
						break
					}
				}
				if alreadyIn {
					continue
				}
				if (p.Opinions != nil && p.Opinions.GetOpinion(target) < -0.25) || (p.CourtEntity != "" && p.CourtEntity == target.CourtEntity && p.Traits.HasTrait(geneticshuman.TraitDeceptive)) {
					sc.CoConspirators = append(sc.CoConspirators, p.ID)
					sc.CoNames = append(sc.CoNames, p.Name())
					sc.Progress += 18.0
					break
				}
			}
		}

		// Advance progress & check Spymaster counter-intrigue!
		step := 28.0 + float64(len(sc.CoConspirators))*12.0 + m.Rand.Float64()*18.0
		if leader.Education == "Intrigue" || leader.Traits.HasTrait(geneticshuman.TraitDeceptive) {
			step += 10.0
		}
		sc.Progress += step

		// Target's Spymaster or Paranoid vigilance can detect and foil the plot!
		detectChance := 0.16
		var savior *Person
		if target.Traits.HasTrait(geneticshuman.TraitParanoid) || target.Traits.HasTrait(geneticshuman.TraitCareful) {
			detectChance += 0.14
		}
		if target.City != nil && target.City.GoverningPeople != nil && target.City.GoverningPeople.Court != nil {
			if spy := target.City.GoverningPeople.Court.GetMember(RoleSpymaster); spy != nil && spy.Person != nil && spy.Agenda != "Conspiring" {
				detectChance += 0.22
				savior = spy.Person
			}
		}

		if m.Rand.Float64() < detectChance {
			// PLOT FOILED!
			sc.Status = "Foiled"
			sc.EndYear = m.Geo.Calendar.GetYear()
			saviorName := target.Name()
			parts := []ObjectReference{target.Ref(), leader.Ref()}
			if savior != nil {
				saviorName = fmt.Sprintf("Spymaster %s", savior.Name())
				savior.Popularity.Add(0.22)
				target.Opinions.AddOpinion(savior, 0.75, nil)
				parts = append(parts, savior.Ref())
			}
			sc.Outcome = fmt.Sprintf("Foiled by %s before it could strike", saviorName)
			leader.Popularity.Add(-0.28)
			leader.Karma.Add(-0.18)
			m.addStress(leader, 25.0, "exposure of a failed conspiracy")
			ev := m.History.AddCausalEvent("conspiracy",
				fmt.Sprintf("At the eleventh hour, %s uncovered and foiled %s's %s conspiracy against %s (%s)!",
					saviorName, leader.Name(), strings.ToLower(string(sc.Kind)), target.Name(), sc.Motive),
				target.Ref(), EventMeta{
					Participants: parts,
					RegionID:     sc.RegionID,
					CauseEventID: sc.CauseEventID,
					Tags:         []string{"conspiracy", "intrigue", "foiled", "triumphant"},
					DramaWeight:  8.5,
				})
			target.Opinions.AddOpinion(leader, -0.95, ev)
			continue
		}

		if sc.Progress >= 100.0 {
			m.executeSchemeSuccess(sc, leader, target)
		}
	}
}

func (m *Civ) tryStartScheme() {
	for tries := 0; tries < 14; tries++ {
		plotter := m.People[m.Rand.Intn(len(m.People))]
		if plotter.Dead() || plotter.Age < ageOfAdulthood {
			continue
		}
		// Must have a real psychological motive: nemesis, vengeance vow, or scheming ambition!
		var target *Person
		var motive string
		var kind SchemeKind
		var causeID int

		if nem := plotter.Opinions.GetNemesis(); nem != nil && !nem.Dead() {
			target = nem
			motive = "bitter rivalry and hatred"
			kind = SchemeAssassinate
			if len(nem.Artifacts) > 0 && m.Rand.Float64() < 0.40 {
				kind = SchemeStealHeirloom
				motive = fmt.Sprintf("envy of the heirloom %s", nem.Artifacts[0].Name)
			}
		} else if plotter.Traits.HasTrait(geneticshuman.TraitAmbitious) && plotter.Traits.HasTrait(geneticshuman.TraitDeceptive) {
			if plotter.City != nil {
				if ruler := entityLeader(plotter.City); ruler != nil && ruler.ID != plotter.ID {
					target = ruler
					motive = "burning ambition to seize power"
					kind = SchemeCoup
				}
			}
		}
		if target == nil {
			continue
		}
		// Avoid duplicate active scheme on same target.
		dup := false
		for _, ex := range m.Schemes {
			if ex.Status == "Active" && ex.TargetID == target.ID {
				dup = true
				break
			}
		}
		if dup {
			continue
		}

		sc := &Scheme{
			ID:           len(m.Schemes) + 1,
			Kind:         kind,
			LeaderID:     plotter.ID,
			LeaderName:   plotter.Name(),
			TargetID:     target.ID,
			TargetName:   target.Name(),
			Motive:       motive,
			RegionID:     target.Region,
			Progress:     20.0,
			Secrecy:      75.0,
			StartYear:    m.Geo.Calendar.GetYear(),
			CauseEventID: causeID,
			Status:       "Active",
		}
		m.Schemes = append(m.Schemes, sc)
		return
	}
}

func (m *Civ) executeSchemeSuccess(sc *Scheme, leader, target *Person) {
	year := m.Geo.Calendar.GetYear()
	sc.Status = "Succeeded"
	sc.EndYear = year

	parts := []ObjectReference{leader.Ref(), target.Ref()}
	for _, cid := range sc.CoConspirators {
		parts = append(parts, ObjectReference{ID: cid, Type: ObjectTypePerson})
	}

	switch sc.Kind {
	case SchemeAssassinate:
		method := "a hired dagger in the dark"
		if target.Culture != nil && target.Culture.Cuisine != nil && len(target.Culture.Cuisine.KnownPoisons) > 0 {
			method = fmt.Sprintf("a fatal drop of %s", target.Culture.Cuisine.KnownPoisons[0])
		}
		target.Death = LifeEvent{Year: int(year), Day: m.Geo.Calendar.GetDayOfYear(), Region: target.Region}
		m.Archive.RecordDeath(target, fmt.Sprintf("assassinated via %s in a plot led by %s", method, leader.Name()))
		leader.Karma.Add(-0.32)
		if leader.NickName == "" {
			leader.NickName = "the Schemer"
		}
		sc.Outcome = fmt.Sprintf("Assassinated %s with %s", target.Name(), method)
		coNote := ""
		if len(sc.CoNames) > 0 {
			coNote = fmt.Sprintf(" aided by %s,", strings.Join(sc.CoNames, " & "))
		}
		ev := m.History.AddCausalEvent("conspiracy",
			fmt.Sprintf("A shadow conspiracy struck home: driven by %s,%s %s assassinated %s with %s!",
				sc.Motive, coNote, leader.Name(), target.Name(), method),
			leader.Ref(), EventMeta{
				Participants: parts,
				RegionID:     sc.RegionID,
				CauseEventID: sc.CauseEventID,
				Tags:         []string{"conspiracy", "assassination", "betrayal", "tragic", "death"},
				DramaWeight:  9.3,
			})
		m.recordSecret("Conspiracy", leader, fmt.Sprintf("%s orchestrated the assassination of %s", leader.Name(), target.Name()), sc.CoConspirators, ev.EventID)
		m.triggerBereavementVows(target, leader.Ref(), leader.Name(), ev.EventID)

	case SchemeStealHeirloom:
		if len(target.Artifacts) > 0 {
			art := target.Artifacts[0]
			m.transferArtifact(art, target, leader, "stolen", fmt.Sprintf("Stolen in a conspiracy led by %s in Year %d", leader.Name(), year))
			sc.Outcome = fmt.Sprintf("Stole the heirloom %s", art.Name)
			ev := m.History.AddCausalEvent("conspiracy",
				fmt.Sprintf("Under cover of night, %s's conspirators broke into %s's vaults and stole the heirloom %s!",
					leader.Name(), target.Name(), art.Name),
				leader.Ref(), EventMeta{
					Participants: append(parts, art.Ref()),
					RegionID:     sc.RegionID,
					CauseEventID: sc.CauseEventID,
					Tags:         []string{"conspiracy", "heirloom", "theft", "intrigue", "tragic"},
					DramaWeight:  8.0,
				})
			m.recordSecret("Conspiracy", leader, fmt.Sprintf("%s masterminded the theft of %s from %s", leader.Name(), art.Name, target.Name()), sc.CoConspirators, ev.EventID)
			m.triggerHeirloomReclaimVow(target, leader, art, ev.EventID)
		} else {
			sc.Outcome = "Vault was empty"
		}

	case SchemeCoup:
		// Palace coup! Displaces target and installs plotter as leader if in a city!
		if target.City != nil && target.City.GoverningPeople != nil && target.City.GoverningPeople.Leadership != nil {
			target.City.GoverningPeople.Leadership.Leader = leader
			leader.Title = target.Title
			target.Title = ""
			leader.Archetype = "Tyrant"
			leader.Karma.Add(-0.22)
			m.addStress(target, 35.0, "being overthrown in a palace coup by "+leader.Name())
			sc.Outcome = fmt.Sprintf("Seized power in %s from %s", target.City.Name, target.Name())
			ev := m.History.AddCausalEvent("conspiracy",
				fmt.Sprintf("Palace coup in %s! Backed by court conspirators, %s overthrew %s and seized the seat of power.",
					target.City.Name, leader.Name(), target.Name()),
				leader.Ref(), EventMeta{
					Participants: append(parts, target.City.Ref()),
					RegionID:     target.City.ID,
					CauseEventID: sc.CauseEventID,
					Tags:         []string{"conspiracy", "coup", "betrayal", "intrigue", "tragic"},
					DramaWeight:  9.0,
				})
			target.Opinions.AddOpinion(leader, -1.0, ev)
		} else {
			sc.Outcome = "Gained leverage over rival court"
		}
	}
	m.Archive.RecordPerson(leader)
	m.Archive.RecordPerson(target)
}
