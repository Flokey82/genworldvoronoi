package civ2

import (
	"fmt"
	"strings"

	"github.com/Flokey82/genetics/geneticshuman"
)

// CourtRole identifies a position in a royal court, civic household, or tribal council.
type CourtRole string

const (
	RoleNone      CourtRole = ""
	RoleAdvisor   CourtRole = "Advisor"   // Tribal Elder / Chancellor / Grand Vizier
	RoleSpymaster CourtRole = "Spymaster" // Scout-Whisperer / Master of Whispers
	RoleMarshal   CourtRole = "Marshal"   // War-Chief / Captain of the Guard / High Marshal
	RolePhysician CourtRole = "Physician" // Tribal Shaman / Court Herbalist / Royal Physician
	RoleTutor     CourtRole = "Tutor"     // Lore-Keeper / Royal Tutor
	RoleCourtMage CourtRole = "CourtMage" // Arcane Advisor (when MagicLevel > MagicNone)
)

// CourtMember represents an active advisor, officer, or household specialist serving a ruler.
type CourtMember struct {
	Role          CourtRole `json:"role"`
	Title         string    `json:"title"`
	Person        *Person   `json:"-"`
	PersonID      int       `json:"person_id"`
	PersonName    string    `json:"person_name"`
	AppointedYear int64     `json:"appointed_year"`
	Loyalty       float64   `json:"loyalty"` // [-1, 1]
	Agenda        string    `json:"agenda"`  // "Benevolent", "Loyal", "Self-Serving", "Corrupting", "Conspiring"
}

// Court holds the councilors and household staff of a Tribe, Settlement, City, CityState, or Empire.
type Court struct {
	EntityName string         `json:"entity_name"`
	EntityType byte           `json:"entity_type"`
	RegionID   int            `json:"region_id"`
	RulerID    int            `json:"ruler_id,omitempty"`
	RulerName  string         `json:"ruler_name,omitempty"`
	Members    []*CourtMember `json:"members"`
}

// CourtSummary is a JSON snapshot of a court for the /api/intrigue endpoint.
type CourtSummary struct {
	EntityName string         `json:"entity_name"`
	Kind       string         `json:"kind"`
	RegionID   int            `json:"region_id"`
	Lat        float64        `json:"lat"`
	Lon        float64        `json:"lon"`
	RulerName  string         `json:"ruler_name"`
	Members    []*CourtMember `json:"members"`
}

// GetMember returns the living councilor holding role, or nil if vacant.
func (c *Court) GetMember(role CourtRole) *CourtMember {
	if c == nil {
		return nil
	}
	for _, m := range c.Members {
		if m.Role == role && m.Person != nil && !m.Person.Dead() {
			return m
		}
	}
	return nil
}

func roleTitleForEntity(role CourtRole, entityType byte) string {
	switch entityType {
	case ObjectTypeTribe:
		switch role {
		case RoleAdvisor:
			return "Tribal Elder"
		case RolePhysician:
			return "Shaman"
		case RoleMarshal:
			return "War-Chief"
		case RoleTutor:
			return "Lore-Keeper"
		default:
			return string(role)
		}
	case ObjectTypeEmpire:
		switch role {
		case RoleAdvisor:
			return "Grand Vizier"
		case RoleSpymaster:
			return "Master of Whispers"
		case RoleMarshal:
			return "High Marshal"
		case RolePhysician:
			return "Royal Physician"
		case RoleTutor:
			return "Royal Tutor"
		case RoleCourtMage:
			return "Court Archmage"
		}
	case ObjectTypeCityState:
		switch role {
		case RoleAdvisor:
			return "First Chancellor"
		case RoleSpymaster:
			return "Spymaster"
		case RoleMarshal:
			return "Marshal"
		case RolePhysician:
			return "Court Herbalist"
		case RoleTutor:
			return "Court Tutor"
		case RoleCourtMage:
			return "Arcane Counselor"
		}
	default: // City or Settlement
		switch role {
		case RoleAdvisor:
			return "Steward"
		case RoleSpymaster:
			return "Whisper-Master"
		case RoleMarshal:
			return "Captain of the Guard"
		case RolePhysician:
			return "Town Herbalist"
		case RoleTutor:
			return "House Tutor"
		case RoleCourtMage:
			return "Ley-Keeper"
		}
	}
	return string(role)
}

func desiredCourtRoles(e peopleThing, magicLevel MagicLevel) []CourtRole {
	switch e.GetType() {
	case ObjectTypeTribe:
		return []CourtRole{RoleAdvisor, RolePhysician, RoleMarshal}
	case ObjectTypeSettlement:
		return []CourtRole{RoleAdvisor, RolePhysician}
	case ObjectTypeEmpire, ObjectTypeCityState:
		roles := []CourtRole{RoleAdvisor, RoleSpymaster, RoleMarshal, RolePhysician, RoleTutor}
		if magicLevel != MagicNone {
			roles = append(roles, RoleCourtMage)
		}
		return roles
	default: // City
		return []CourtRole{RoleAdvisor, RoleSpymaster, RolePhysician, RoleTutor}
	}
}

func computeAdvisorAgenda(adv, ruler *Person) (string, float64) {
	if adv == nil {
		return "Loyal", 0.5
	}
	op := 0.1
	if ruler != nil && adv.Opinions != nil {
		op = adv.Opinions.GetOpinion(ruler)
		// Personality compatibility gently nudges baseline loyalty.
		op = 0.65*op + 0.35*adv.compare(ruler)
	}
	switch {
	case (adv.Traits.HasTrait(geneticshuman.TraitDeceptive) || adv.Traits.HasTrait(geneticshuman.TraitAmbitious)) && op < -0.15:
		return "Conspiring", op
	case (adv.Traits.HasTrait(geneticshuman.TraitCruel) || adv.Traits.HasTrait(geneticshuman.TraitDeceptive)) && float64(adv.Karma) < 0.42:
		return "Corrupting", op
	case (adv.Traits.HasTrait(geneticshuman.TraitKind) || adv.Traits.HasTrait(geneticshuman.TraitHonest)) && op >= -0.05:
		return "Benevolent", op
	case adv.Traits.HasTrait(geneticshuman.TraitAmbitious) && op < 0.25:
		return "Self-Serving", op
	default:
		return "Loyal", op
	}
}

// ensureCourt staffs and maintains a lean household/council for any ruling entity.
func (m *Civ) ensureCourt(e peopleThing) *Court {
	if e == nil || e.GetPopulation() <= 0 {
		return nil
	}
	gp := e.GetGoverningPeople()
	if gp == nil {
		return nil
	}
	ruler := entityLeader(e)
	if gp.Court == nil {
		gp.Court = &Court{
			EntityName: entityCleanName(e),
			EntityType: e.GetType(),
			RegionID:   e.GetRegionID(),
		}
	}
	court := gp.Court
	court.EntityName = entityCleanName(e)
	court.RegionID = e.GetRegionID()
	if ruler != nil {
		court.RulerID = ruler.ID
		court.RulerName = ruler.Name()
	}

	// Prune deceased councilors & refresh agendas.
	alive := court.Members[:0]
	occupied := make(map[CourtRole]bool)
	usedPeople := make(map[int]bool)
	if ruler != nil {
		usedPeople[ruler.ID] = true
	}
	for _, cm := range court.Members {
		if cm.Person == nil || cm.Person.Dead() || (ruler != nil && cm.Person.ID == ruler.ID) {
			continue
		}
		cm.PersonName = cm.Person.Name()
		cm.Agenda, cm.Loyalty = computeAdvisorAgenda(cm.Person, ruler)
		cm.Person.CourtRole = cm.Role
		cm.Person.CourtEntity = court.EntityName
		occupied[cm.Role] = true
		usedPeople[cm.Person.ID] = true
		alive = append(alive, cm)
	}
	court.Members = alive

	// Fill vacant seats by reusing local notables first (keeping tracked people lean!).
	roles := desiredCourtRoles(e, m.MagicLevel)
	for _, role := range roles {
		if occupied[role] {
			continue
		}
		cand := m.pickCourtCandidate(e, role, usedPeople)
		if cand == nil && len(m.People) < maxTrackedLivingPeople && e.GetCulture() != nil {
			cand = m.newRandomPersonAt(e.GetRegionID(), e.GetCulture(), randGender(), nil)
			if city, ok := e.(*City); ok {
				cand.City = city
				city.People = append(city.People, cand)
			}
			if role == RoleCourtMage && m.MagicLevel != MagicNone {
				cand.ArcaneTalent = 0.55 + m.Rand.Float64()*0.35
				if e.GetCulture().ArcaneSchool != "" {
					cand.ArcaneSchool = e.GetCulture().ArcaneSchool
				} else {
					cand.ArcaneSchool = ArcaneVitalism
				}
			}
		}
		if cand == nil {
			continue
		}
		agenda, loyalty := computeAdvisorAgenda(cand, ruler)
		title := roleTitleForEntity(role, e.GetType())
		cand.CourtRole = role
		cand.CourtEntity = court.EntityName
		if cand.Title == "" {
			cand.Title = title
		}
		cm := &CourtMember{
			Role:          role,
			Title:         title,
			Person:        cand,
			PersonID:      cand.ID,
			PersonName:    cand.Name(),
			AppointedYear: m.Geo.Calendar.GetYear(),
			Loyalty:       loyalty,
			Agenda:        agenda,
		}
		court.Members = append(court.Members, cm)
		occupied[role] = true
		usedPeople[cand.ID] = true
		m.Archive.RecordPerson(cand)
	}

	// Assign ruler's children (ages 6-17) to the Court Tutor or Advisor!
	if ruler != nil {
		tutorMember := court.GetMember(RoleTutor)
		if tutorMember == nil {
			tutorMember = court.GetMember(RoleAdvisor)
		}
		if tutorMember != nil && tutorMember.Person != nil {
			for _, ch := range ruler.Children {
				if ch != nil && !ch.Dead() && ch.Age >= 6 && ch.Age < ageOfAdulthood && ch.TutorID == 0 {
					ch.TutorID = tutorMember.Person.ID
					ch.TutorName = tutorMember.Person.Name()
					m.Archive.RecordPerson(ch)
				}
			}
		}
	}

	return court
}

func (m *Civ) pickCourtCandidate(e peopleThing, role CourtRole, used map[int]bool) *Person {
	var best *Person
	bestScore := -999.0
	regID := e.GetRegionID()
	cult := e.GetCulture()

	for _, p := range m.People {
		if p.Dead() || p.Age < ageOfAdulthood || used[p.ID] || p.CourtRole != RoleNone {
			continue
		}
		// Must be local (same region or same culture).
		if p.Region != regID && (cult == nil || p.Culture == nil || p.Culture.ID != cult.ID) {
			continue
		}
		score := float64(p.Popularity)*0.4 + m.Rand.Float64()*0.3
		if p.Region == regID {
			score += 1.2
		}
		switch role {
		case RoleSpymaster:
			if p.Traits.HasTrait(geneticshuman.TraitDeceptive) || p.Traits.HasTrait(geneticshuman.TraitCareful) {
				score += 1.0
			}
		case RoleMarshal:
			if p.Traits.HasTrait(geneticshuman.TraitBrave) || p.Traits.HasTrait(geneticshuman.TraitAggressive) {
				score += 1.0
			}
		case RolePhysician, RoleTutor:
			if p.Traits.HasTrait(geneticshuman.TraitKind) || p.Traits.HasTrait(geneticshuman.TraitCalm) || p.Traits.HasTrait(geneticshuman.TraitHonest) {
				score += 0.8
			}
		case RoleCourtMage:
			if p.ArcaneTalent < 0.3 {
				continue
			}
			score += p.ArcaneTalent * 2.5
		}
		if score > bestScore {
			bestScore = score
			best = p
		}
	}
	return best
}

// tickCourts maintains all royal/civic/tribal courts and runs active advisor
// dynamics (benevolent steering, whispered corruption, herbal healing).
func (m *Civ) tickCourts() {
	entities := make([]peopleThing, 0, len(m.Empires.Objects)+len(m.CityStates.Objects)+len(m.Cities.Objects)+len(m.Tribes.Objects))
	for _, e := range m.Empires.Objects {
		entities = append(entities, e)
	}
	for _, cs := range m.CityStates.Objects {
		entities = append(entities, cs)
	}
	for _, c := range m.Cities.Objects {
		entities = append(entities, c)
	}
	for _, t := range m.Tribes.Objects {
		entities = append(entities, t)
	}

	for _, e := range entities {
		court := m.ensureCourt(e)
		if court == nil {
			continue
		}
		ruler := entityLeader(e)
		if ruler == nil || ruler.Dead() {
			continue
		}

		// Each year, one advisor may actively steer, heal, or corrupt the ruler.
		for _, cm := range court.Members {
			adv := cm.Person
			if adv == nil || adv.Dead() || m.Rand.Float64() > 0.045 {
				continue
			}
			switch cm.Agenda {
			case "Benevolent":
				// Steer ruler away from stress, cruelty, or rashness!
				if ruler.Stress > 25 {
					ruler.Stress = max(0.0, ruler.Stress-18.0)
				}
				if ruler.Traits.HasTrait(geneticshuman.TraitCruel) && m.Rand.Float64() < 0.25 {
					ruler.Traits &^= geneticshuman.TraitCruel
					ruler.Traits |= geneticshuman.TraitCalm
					ruler.Karma.Add(0.15)
					m.History.AddCausalEvent("court",
						fmt.Sprintf("%s %s gently counseled %s of %s toward mercy, softening the ruler's harsh temper.",
							cm.Title, adv.Name(), ruler.Name(), court.EntityName),
						ruler.Ref(), EventMeta{
							Participants: []ObjectReference{ruler.Ref(), adv.Ref(), e.Ref()},
							RegionID:     court.RegionID,
							Tags:         []string{"court", "counsel", "triumphant"},
							DramaWeight:  5.5,
						})
				} else if cm.Role == RolePhysician && ruler.Age > 45 && m.Rand.Float64() < 0.30 {
					herb := "wild forest herbs"
					if cult := e.GetCulture(); cult != nil && cult.Cuisine != nil && len(cult.Cuisine.KnownMedicinals) > 0 {
						herb = strings.ToLower(cult.Cuisine.KnownMedicinals[0])
					}
					ruler.Stress = max(0.0, ruler.Stress-15.0)
					ruler.Opinions.AddOpinion(adv, 0.55, nil)
					m.History.AddCausalEvent("court",
						fmt.Sprintf("%s %s brewed a restorative poultice of %s, nursing %s of %s back to health.",
							cm.Title, adv.Name(), herb, ruler.Name(), court.EntityName),
						ruler.Ref(), EventMeta{
							Participants: []ObjectReference{ruler.Ref(), adv.Ref(), e.Ref()},
							RegionID:     court.RegionID,
							Tags:         []string{"court", "healing", "triumphant"},
							DramaWeight:  4.5,
						})
				}
				if gp := e.GetGoverningPeople(); gp != nil {
					gp.Satisfaction.Add(0.02)
				}

			case "Corrupting":
				// Whisper suspicion, greed, or cruelty into the ruler's ear!
				m.addStress(ruler, 10.0, fmt.Sprintf("dark whispers from %s %s", cm.Title, adv.Name()))
				if !ruler.Traits.HasTrait(geneticshuman.TraitParanoid) && m.Rand.Float64() < 0.22 {
					ruler.Traits |= geneticshuman.TraitParanoid
					ruler.Traits &^= geneticshuman.TraitTrusting
					ruler.Karma.Add(-0.12)
					m.History.AddCausalEvent("court",
						fmt.Sprintf("%s %s poisoned %s's ear with dark suspicions in %s, sowing paranoia throughout the court.",
							cm.Title, adv.Name(), ruler.Name(), court.EntityName),
						ruler.Ref(), EventMeta{
							Participants: []ObjectReference{ruler.Ref(), adv.Ref(), e.Ref()},
							RegionID:     court.RegionID,
							Tags:         []string{"court", "corruption", "intrigue", "tragic"},
							DramaWeight:  6.2,
						})
				}
			}
			break // At most one court scene per entity per year.
		}
	}
}

// GetCourtSummaries returns JSON snapshots of active royal/civic/tribal courts.
func (m *Civ) GetCourtSummaries(limit int) []CourtSummary {
	if limit <= 0 {
		limit = 20
	}
	var out []CourtSummary
	collect := func(e peopleThing, kind string) {
		if len(out) >= limit {
			return
		}
		gp := e.GetGoverningPeople()
		if gp == nil || gp.Court == nil || len(gp.Court.Members) == 0 {
			return
		}
		lat, lon := m.regionLatLon(gp.Court.RegionID)
		out = append(out, CourtSummary{
			EntityName: gp.Court.EntityName,
			Kind:       kind,
			RegionID:   gp.Court.RegionID,
			Lat:        lat,
			Lon:        lon,
			RulerName:  gp.Court.RulerName,
			Members:    gp.Court.Members,
		})
	}
	for _, e := range m.Empires.Objects {
		collect(e, "Empire")
	}
	for _, cs := range m.CityStates.Objects {
		collect(cs, "City-State")
	}
	for _, c := range m.Cities.Objects {
		collect(c, "City")
	}
	for _, t := range m.Tribes.Objects {
		collect(t, "Tribe")
	}
	return out
}
