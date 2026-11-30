package civ2

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"github.com/Flokey82/genetics/geneticshuman"
	"github.com/Flokey82/go_gens/gameconstants"
	"github.com/Flokey82/go_gens/genlanguage"
)

const maxTrackedLivingPeople = 650

func (m *Civ) tickPeople(nDays int) {
	// Snapshot slice length so newborns appended during tickPerson aren't double-ticked.
	initialCount := len(m.People)
	for i := 0; i < initialCount; i++ {
		m.tickPerson(m.People[i], nDays)
	}
	// Prune deceased people to prevent unbounded O(P^2) growth.
	alive := m.People[:0]
	for _, p := range m.People {
		if p != nil && !p.Dead() {
			alive = append(alive, p)
		}
	}
	m.People = alive
}

func (m *Civ) tickPerson(p *Person, nDays int) *Person {
	if !m.doesPersonExist(p) {
		return nil
	}
	// Calculate age.
	m.tickPersonAge(p, nDays)

	// Advance pregnancy.
	var child *Person
	if p.Prengancy != nil {
		child = m.tickPersonPregnancy(p, nDays)
	}

	// Check if person dies of natural causes.
	m.tickPersonDeath(p, nDays)

	// If the person is dead, we don't need to do anything else.
	if p.Dead() {
		return nil
	}

	// Formative childhood upbringing, parenting (mirror vs. rejection) & tutoring (ages 4-18).
	if p.Age >= 4 && p.Age <= ageOfAdulthood {
		m.tickUpbringing(p)
	}

	// Organic marriage & childbirth for notable lineages (bounded to maxTrackedLivingPeople).
	if len(m.People) < maxTrackedLivingPeople {
		m.tickPersonFamily(p)
	}

	// Periodically log notable nemesis rivalries without spamming History every tick.
	if m.Rand.Intn(50) == 0 {
		if nemesis := p.Opinions.GetNemesis(); nemesis != nil {
			m.AddEvent("Nemesis", fmt.Sprintf("%s has a nemesis: %s (%.2f)", p.String(), nemesis.String(), p.Opinions.GetOpinion(nemesis)), p.Ref())
		}
	}

	// Pick an action for this tick.
	m.tickAction(p, nDays)

	return child
}

// tickPersonFamily pairs eligible single notables into marriages and triggers
// Mendelian genetic pregnancies so dynasties and family trees grow organically.
func (m *Civ) tickPersonFamily(p *Person) {
	// 1. Marriage between compatible, unrelated notables in the same region or culture.
	if p.isEligibleSingle() && p.Age <= 48 && m.Rand.Float64() < 0.10 {
		for _, other := range m.People {
			if other == p || other.Dead() || !other.isEligibleSingle() || other.Age > 48 {
				continue
			}
			if other.Gender() == p.Gender() || isRelated(p, other) {
				continue
			}
			sameRegion := other.Region == p.Region
			sameCulture := p.Culture != nil && other.Culture != nil && p.Culture.ID == other.Culture.ID
			if !sameRegion && !sameCulture {
				continue
			}
			p.Spouse = other
			other.Spouse = p
			m.Archive.RecordPerson(p)
			m.Archive.RecordPerson(other)
			break
		}
	}

	// 2. Pregnancy for married women of childbearing age (capped at 3 children per mother).
	if p.canBePregnant() && p.isOfChildbearingAge() && len(p.Children) < 3 && m.Rand.Float64() < 0.16 {
		p.newPersonPregnancy(m.getNextPersonID(), p.Spouse)
	}
}

func (m *Civ) tickPersonAge(p *Person, nDays int) {
	// Calculate current age.
	if m.History.GetDayOfYear() < p.Birth.Day {
		p.Age = int(m.History.GetYear()) - p.Birth.Year - 1
	} else {
		p.Age = int(m.History.GetYear()) - p.Birth.Year
	}
}

func (m *Civ) tickPersonDeath(p *Person, nDays int) {
	// Check if person dies of natural causes.
	if !gameconstants.DiesAtAgeWithinNDays(p.Age, nDays) || p.Dead() {
		return
	}
	options := []string{
		"illness", "an accident", "a mysterious cause", "a heart attack",
		"a stroke", "a fall", "a lightning strike", "a snake bite",
		"a wild animal attack", "a drowning", "a fire", "a poisoning",
	}

	if p.Age > 14 {
		options = append(options, "old age")
		if p.Traits.HasTrait(geneticshuman.TraitAggressive) {
			options = append(options, "a duel", "a fight", "challenging a wild animal")
		}
		if p.Traits.HasTrait(geneticshuman.TraitCareless) {
			options = append(options, "an accident", "eating spoiled food", "a fall")
		}
		if p.Traits.HasTrait(geneticshuman.TraitTrusting) {
			options = append(options, "being deceived", "being robbed", "being poisoned")
		}
	}
	m.killPerson(p, options[rand.Intn(len(options))])
}

func (m *Civ) killPerson(p *Person, reason string) *Event {
	return m.killPersonWithKiller(p, reason, nil)
}

func (m *Civ) killPersonWithKiller(p *Person, reason string, killer *Person) *Event {
	p.Death.Day = int(m.History.GetDayOfYear())
	p.Death.Year = int(m.History.GetYear())
	p.Death.Region = p.Region

	if p.Spouse != nil {
		p.Spouse.Spouse = nil
	}

	if p.Prengancy != nil {
		m.killPerson(p.Prengancy, fmt.Sprintf("mother %s dying due to %s", p.Name(), reason))
	}

	// handleInheritance
	m.handleInheritance(p)

	var deathStr string
	name := p.Name()
	if name == "" {
		if p.Gender() == GenderFemale {
			name = "unborn girl"
		} else {
			name = "unborn boy"
		}
	}
	if reason == "" {
		deathStr = fmt.Sprintf("%s died at age %d", name, p.Age)
	} else {
		deathStr = fmt.Sprintf("%s died at age %d due to %s", name, p.Age, reason)
	}
	ev := m.AddEvent("Death", deathStr, p.Ref())
	m.Archive.RecordDeath(p, reason)
	// Notify any colliding active GOAP schemes that depended on or targeted p!
	m.onPersonIncapacitated(p, "killed", reason, killer, ev.EventID)
	return ev
}

func (m *Civ) handleInheritance(p *Person) {
	relatives := pickRelatives(p)
	sort.Slice(relatives, func(i, j int) bool {
		return p.Opinions.GetOpinion(relatives[i].p) > p.Opinions.GetOpinion(relatives[j].p)
	})

	// Transfer artifacts and gold to the most loved people.
	if len(relatives) == 0 {
		return
	}

	// Transfer artifacts until we run out of artifacts.
	// We make a copy of the slice because p.transferArtifact modifies p.Artifacts.
	remainingArtifacts := make([]*Artifact, len(p.Artifacts))
	copy(remainingArtifacts, p.Artifacts)

	for len(remainingArtifacts) > 0 {
		for _, r := range relatives {
			if len(remainingArtifacts) == 0 {
				break
			}
			// Transfer artifacts.
			p.transferArtifact(m, remainingArtifacts[0], r.p)
			remainingArtifacts = remainingArtifacts[1:]
		}
	}

	// Distribute gold.
	for p.Gold > CurrencyCopper {
		for _, r := range relatives {
			if p.Gold <= CurrencyCopper {
				break
			}
			// Transfer gold, make sure we round down to the nearest copper.
			amount := p.Gold * rand.Float64()
			amount = math.Floor(amount/CurrencyCopper)*CurrencyCopper + CurrencyCopper
			if amount > p.Gold {
				amount = p.Gold
			}
			p.Gold -= amount
			r.p.Gold += amount
		}
	}
}

func (m *Civ) tickPersonPregnancy(p *Person, nDays int) *Person {
	if p.Prengancy == nil {
		return nil
	}

	p.PregnancyCounter -= nDays
	if p.PregnancyCounter > 0 {
		return nil
	}

	wasBornNDaysAgo := -p.PregnancyCounter
	child := p.Prengancy

	p.Prengancy = nil
	p.PregnancyCounter = 0

	var lang *genlanguage.Language
	if p.Spouse != nil && rand.Intn(100) < 50 {
		lang = p.Spouse.Culture.Language
	} else {
		lang = p.Culture.Language
	}

	var firstName string
	if poolSize := lang.GetFirstNamePoolSize(); poolSize > 100 && rand.Intn(poolSize) > 10 {
		firstName = lang.GetFirstName()
	}
	if firstName == "" {
		firstName = lang.MakeFirstName()
	}
	child.FirstName = firstName
	p.Children = append(p.Children, child)

	if p.Spouse != nil {
		p.Spouse.Children = append(p.Spouse.Children, child)
	} else if p.Father != nil {
		p.Father.Children = append(p.Father.Children, child)
	}

	child.LastName = p.LastName
	child.Birth.Region = p.Region
	child.Birth.Year = int(m.History.GetYear())
	child.Birth.Day = m.History.GetDayOfYear() - wasBornNDaysAgo
	if child.Birth.Day < 0 {
		child.Birth.Year--
		child.Birth.Day += 365
		m.tickPerson(child, wasBornNDaysAgo)
	}

	child.City = p.City
	child.Culture = p.Culture
	child.Region = p.Region
	if child.City != nil {
		child.City.People = append(child.City.People, child)
	}
	m.awakenPersonArcaneTalent(child)

	m.People = append(m.People, child)
	m.Archive.RecordPerson(child)
	m.Archive.RecordPerson(p)
	if p.Spouse != nil {
		m.Archive.RecordPerson(p.Spouse)
	}
	return child
}

func (m *Civ) doesPersonExist(p *Person) bool {
	return !p.Dead() && p.Birth.IsSet() && p.Birth.Year <= int(m.History.GetYear())
}
