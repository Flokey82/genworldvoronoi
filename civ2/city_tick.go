package civ2

import (
	"math"
)

func (m *Civ) tickCities(nDays int) {
	rNbs := make([]int, 0, 8)
	yearFrac := float64(nDays) / 365.0
	for _, c := range m.Cities.Objects {
		if c.Population == 0 {
			m.Cultures.SetIDAt(c.ID, -1)
			arch := ""
			if c.Culture != nil && c.Culture.Architecture != nil {
				arch = c.Culture.Architecture.StyleName
			}
			m.recordFallenCityRuin(c.Name, c.ID, "abandoned to the wilds", arch)
			continue
		}
		if c.Culture != nil {
			m.Cultures.SetIDAt(c.ID, c.Culture.ID)
		}

		// Grow the population.
		if m.EnableCityAging {
			c.Grow(nDays)
		}

		// Centralized economic tick.
		m.tickEconomyBase(c, nDays)

		// Handle trade discovery periodically (pick a random partner).
		if len(m.Cities.Objects) > 1 && m.Rand.Intn(100) < 10 {
			oc := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
			if oc.ID != c.ID {
				m.EstablishTradeRoute(c, oc)
			}
		}

		// Tick diplomatic relations.
		m.tickDiplomacyBase(c, nDays)

		// Tick leadership.
		m.tickLeadership(c, nDays)

		// If population reaches carrying capacity, trigger overpopulation migration.
		maxPop := c.GetMaxPopulation()
		if maxPop > 0 && c.Population >= int(float64(maxPop)*0.95) {
			excessPopulation := max(0, c.Population-int(float64(maxPop)*0.90))
			migratePop := int(math.Max(
				float64(excessPopulation)*m.MigrationOverpopulationExcessPopulationFactor,
				float64(c.Population)*m.MigrationOverpopulationMinPopulationFactor,
			))
			migratePop = min(migratePop, c.Population/2)

			if migratePop > 0 {
				t := cityToTribe(c, migratePop)
				m.Tribes.PlaceObjectAt(t, t.RegionID)
			}
		} else if c.Population > 50 && m.Rand.Float64() < 0.0025*yearFrac {
			t := cityToTribe(c, c.Population/10)
			m.Tribes.PlaceObjectAt(t, t.RegionID)
		}

		// Found a city state when population exceeds threshold.
		const threshold = 10000
		if m.CityStates.GetAt(c.ID) == nil && c.Population > threshold {
			m.foundCityState(c, rNbs)
		}

		// Attempt to establish a colony outpost nearby.
		if c.Population > 1000 && m.Rand.Float64() < 0.05*yearFrac {
			m.findColonyRegion(c, m.navCache)
		}
	}
}

func (m *Civ) findColonyRegion(c *City, navCache *NavCache) bool {
	maxRadius := m.Rand.Float64() * 200.0 / unitDistToKm

	bestRegion, ok := m.findSettleRegionFor(c.ID, c.Population/10, maxRadius)
	if !ok {
		return false
	}

	// Verify a valid path exists BEFORE deducting population from the city.
	probe := &Tribe{
		BaseEntity: BaseEntity{
			Culture:    c.Culture,
			Population: c.Population / 10,
		},
		RegionID: c.ID,
	}
	if !m.navigateMultiStep(probe, bestRegion, navCache) {
		return false
	}

	t := cityToTribe(c, c.Population/10)
	t.Path = probe.Path
	t.Settling = true
	t.Origin = c
	m.Tribes.PlaceObjectAt(t, c.ID)
	return true
}
