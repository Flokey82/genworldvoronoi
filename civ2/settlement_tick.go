package civ2

import (
	"fmt"
	"math"
	"strings"
)

func (m *Civ) inferAbandonmentCause(regionID int, origName string) string {
	if m.Geo.GetDroughtSeverity(regionID) >= 0.35 {
		return "parched by prolonged drought"
	}
	if regionID >= 0 && regionID < len(m.SoilExhaustion) && m.SoilExhaustion[regionID] >= 0.55 {
		return "exhausted farmland and failing harvests"
	}
	curYear := m.Geo.Calendar.GetYear()
	for i := len(m.RecentDisasters) - 1; i >= 0; i-- {
		d := m.RecentDisasters[i]
		if curYear-d.Year <= 5 && d.RegionID == regionID {
			return fmt.Sprintf("devastation from a %s", d.Kind)
		}
	}
	return fmt.Sprintf("outward migration as the Wanderers of %s", origName)
}

func (m *Civ) tickSettlements(nDays int) {
	var toPromote []*Settlement
	for _, s := range m.Settlements.Objects {
		if s.Population == 0 {
			m.Cultures.SetIDAt(s.ID, -1)
			if s.AbandonedYear == 0 {
				origName := strings.TrimSuffix(s.Name, " (abandoned)")
				cause := m.inferAbandonmentCause(s.ID, origName)
				s.AbandonedYear = m.Geo.Calendar.GetYear()
				s.AbandonCause = cause
				if !strings.HasSuffix(s.Name, " (abandoned)") {
					s.Name += " (abandoned)"
				}
				arch := ""
				if s.Culture != nil && s.Culture.Architecture != nil {
					arch = s.Culture.Architecture.StyleName
				}
				m.recordFallenCityRuin(origName, s.ID, cause, arch)
				m.History.AddCausalEvent(HistoryEventDisaster, fmt.Sprintf("The settlement of %s fell silent and was abandoned after %s.", origName, cause), s.Ref(), EventMeta{
					RegionID:     s.ID,
					Participants: []ObjectReference{s.Ref()},
					Tags:         []string{"tragic", "abandonment"},
					DramaWeight:  4.0,
				})
			}
			continue
		}
		if s.Culture != nil {
			m.Cultures.SetIDAt(s.ID, s.Culture.ID)
		}

		// Grow the population.
		s.Grow(nDays)

		// Centralized economic tick.
		m.tickEconomyBase(s, nDays)

		// Tick diplomatic relations.
		m.tickDiplomacyBase(s, nDays)

		// Tick leadership.
		m.tickLeadership(s, nDays)

		// Handle trade discovery periodically (pick a random partner, not always index 0).
		if len(m.Cities.Objects) > 0 && m.Rand.Intn(100) < 5 {
			oc := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
			if oc.ID != s.ID {
				m.EstablishTradeRoute(s, oc)
			}
		}

		// A 0.2% chance per year (at nDays=365) that the settlement is abandoned.
		if m.Rand.Float64() < (1.0 - math.Pow(1.0-0.002/365.0, float64(nDays))) {
			origName := strings.TrimSuffix(s.Name, " (abandoned)")
			popLeaving := s.Population
			cause := m.inferAbandonmentCause(s.ID, origName)
			t := s.ToTribe(s.Population)
			m.Tribes.PlaceObjectAt(t, t.RegionID)
			t.AddRegion(t.RegionID)
			s.AbandonedYear = m.Geo.Calendar.GetYear()
			s.AbandonCause = cause
			if !strings.HasSuffix(s.Name, " (abandoned)") {
				s.Name += " (abandoned)"
			}
			s.RemoveRegion(s.ID)
			arch := ""
			if s.Culture != nil && s.Culture.Architecture != nil {
				arch = s.Culture.Architecture.StyleName
			}
			m.recordFallenCityRuin(origName, s.ID, cause, arch)
			m.History.AddCausalEvent(HistoryEventDisaster, fmt.Sprintf("The settlement of %s was abandoned (%d souls departed due to %s).", origName, popLeaving, cause), s.Ref(), EventMeta{
				RegionID:     s.ID,
				Participants: []ObjectReference{s.Ref(), t.Ref()},
				Tags:         []string{"tragic", "abandonment"},
				DramaWeight:  4.2,
			})
			continue
		}

		// If large enough, schedule promotion to a city after iteration completes.
		if s.Population > 1000 {
			toPromote = append(toPromote, s)
		}
	}
	for _, s := range toPromote {
		m.foundCity(s)
	}
}

func (m *Civ) foundCity(s *Settlement) {
	foundedYr := s.Founded
	if foundedYr == 0 {
		foundedYr = m.Geo.Calendar.GetYear()
	}
	c := &City{
		BaseEntity: BaseEntity{
			ID:                s.ID,
			Name:              s.Name,
			Population:        s.Population,
			Culture:           s.Culture,
			Type:              ObjectTypeCity,
			Storage:           s.Storage,
			GoverningPeople:   s.GoverningPeople,
			Infrastructure:    s.Infrastructure,
			ConstructionQueue: s.ConstructionQueue,
			Military:          s.Military,
		},
		Founded: foundedYr,
	}
	if c.GoverningPeople == nil {
		c.GoverningPeople = newGoverningPeople()
	}
	if c.Leadership == nil {
		c.Leadership = m.genLeadership(c)
	}
	m.Cities.PlaceObjectAt(c, c.ID)
	c.AddRegion(c.ID)
	m.History.AddCausalEvent(HistoryEventFounding, fmt.Sprintf("The thriving settlement of %s was chartered as a city (%d souls).", c.Name, c.Population), c.Ref(), EventMeta{
		RegionID:     c.ID,
		Participants: []ObjectReference{c.Ref(), s.Ref()},
		Tags:         []string{"founding", "triumphant"},
		DramaWeight:  4.5,
	})

	// Remove the settlement.
	m.Settlements.RemoveObject(s)
	s.RemoveRegion(s.ID)
}
