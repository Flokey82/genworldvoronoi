package civ2

import (
)

type Settlement struct {
	BaseEntity
	Founded       int64  // Year the settlement was originally founded
	AbandonedYear int64  // Year abandoned (0 if never abandoned or currently active)
	AbandonCause  string // Contextual reason for abandonment (drought, soil exhaustion, migration, etc.)
}

// Grow the population.
func (s *Settlement) Grow(nDays int) {
	const growthRate = 0.005 // 0.5% growth per year.
	s.BaseEntity.Grow(nDays, growthRate)
}

// ToTribe causes the settlement to be (partially) abandoned and a new tribe to be created.
func (s *Settlement) ToTribe(n int) *Tribe {
	n = min(n, s.Population)
	clanName := "Wanderers of " + s.Name
	t := &Tribe{
		BaseEntity: BaseEntity{
			ID:                nextTribeID(),
			Name:              clanName,
			Population:        n,
			Culture:           s.Culture, // Switch to nomadic?
			Type:              ObjectTypeTribe,
			Storage:           s.Storage, // TODO: We can't take everything with us.
			GoverningPeople:   s.GoverningPeople,
			Infrastructure:    NewInfrastructure(),
			ConstructionQueue: NewConstructionQueue(),
			Military:          s.Military,
		},
		ClanName: clanName,
		RegionID: s.ID,
	}

	// Abandon the settlement.
	s.Storage = NewStorage()
	s.Population = max(0, s.Population-n)

	return t
}

// getSettlementsWithin returns all settlements within a certain distance of the given region.
func (m *Civ) getSettlementsWithin(regionID int, distance float64) []*Settlement {
	distanceUnitsphere := distance / unitDistToKm

	settlements := make([]*Settlement, 0, 8)
	for _, s := range m.Settlements.Objects {
		if m.GetDistance(regionID, s.ID) <= distanceUnitsphere {
			settlements = append(settlements, s)
		}
	}
	return settlements
}

