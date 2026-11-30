package civ2

import (
	"math"
)

func (m *Civ) tickSettlements(nDays int) {
	var toPromote []*Settlement
	for _, s := range m.Settlements.Objects {
		if s.Population == 0 {
			m.Cultures.SetIDAt(s.ID, -1)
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
			t := s.ToTribe(s.Population)
			m.Tribes.PlaceObjectAt(t, t.RegionID)
			t.AddRegion(t.RegionID)
			s.Name += " (abandoned)"
			s.RemoveRegion(s.ID)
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
		Founded: m.Geo.Calendar.GetYear(),
	}
	if c.GoverningPeople == nil {
		c.GoverningPeople = newGoverningPeople()
	}
	if c.Leadership == nil {
		c.Leadership = m.genLeadership(c)
	}
	m.Cities.PlaceObjectAt(c, c.ID)
	c.AddRegion(c.ID)

	// Remove the settlement.
	m.Settlements.RemoveObject(s)
	s.RemoveRegion(s.ID)
}
