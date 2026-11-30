package civ2

import (
	"github.com/Flokey82/genbiome"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func (m *Civ) tickCultures(nDays int) {
	// Clean up the cultures.
	m.Cultures.Clean()

	// Clear the culture locations.
	m.Cultures.ResetRegions()

	// Gather seeds (where population centers are).
	seeds := make([]int, 0, len(m.Cultures.Objects))
	for _, c := range m.Cultures.Objects {
		seeds = append(seeds, c.ID)
	}

	// Expand cultures.
	m.expandCultures(seeds)

	// Aggregate region stats for all cultures in a single O(NumRegions) pass.
	allStats := m.getAllCultureRegionStats()
	for _, c := range m.Cultures.Objects {
		stats := allStats[c.GetID()]
		if stats == nil {
			stats = &regionStats{numResourceType: make(map[geo.ResourceType]int)}
		}
		m.developSkills(c, stats, nDays)
	}
}

func (m *Civ) expandCultures(seeds []int) {
	// 1. Map culture origin ID to culture object.
	idToCulture := make(map[int]*Culture)
	for _, c := range m.Cultures.Objects {
		idToCulture[c.ID] = c
	}

	// 2. Performance weights.
	rCellType := m.GetRegCellTypes()
	elevs := m.Elevation.GetValues()
	maxElev := m.Elevation.Max

	territoryWeightFunc := m.getTerritoryWeightFunc()
	biomeWeight := m.getTerritoryBiomeWeightFunc()

	// 3. Expand territories.
	m.Cultures.Regions = m.regPlaceNTerritoriesCustom(m.Cultures.Regions, seeds, func(o, u, v int) float64 {
		c := idToCulture[o]
		if c == nil {
			return -1
		}

		// Get the cost to expand to this biome.
		gotBiome := m.GetAzgaarRegionBiome(v, elevs[v]/maxElev)
		biomePenalty := biomeWeight(o, u, v) * float64(genbiome.AzgaarBiomeMovementCost[gotBiome]) / 100

		// Check if we have a non-native biome, if so we apply an additional penalty.
		biomePenalty *= c.Type.BiomeCost(gotBiome)

		cellTypePenalty := c.Type.CellTypeCost(rCellType[v])
		return biomePenalty + cellTypePenalty*territoryWeightFunc(o, u, v)/c.Type.Expansionism()
	})
}

type regionStats struct {
	numRegions      int                      // total number of regions
	numRiver        int                      // number of regions with rivers
	numLake         int                      // number of regions with lakes
	numCoastal      int                      // number of regions with coast
	numResourceType map[geo.ResourceType]int // number of regions with specific resource types
}

func (m *Civ) getAllCultureRegionStats() map[int]*regionStats {
	result := make(map[int]*regionStats, len(m.Cultures.Objects))
	rNbs := make([]int, 0, 8)
	for r, rcID := range m.Cultures.Regions {
		if rcID < 0 {
			continue
		}
		stats := result[rcID]
		if stats == nil {
			stats = &regionStats{
				numResourceType: make(map[geo.ResourceType]int),
			}
			result[rcID] = stats
		}
		stats.numRegions++
		if m.IsRegRiver(r) {
			stats.numRiver++
		}
		for _, nb := range m.R_circulate_r(rNbs, r) {
			if m.IsRegLake(nb) {
				stats.numLake++
				break
			}
		}
		if m.RegCellTypes.Values[r] == geo.CellTypeCoastalLand {
			stats.numCoastal++
		}
		for rt := geo.ResourceType(0); rt < geo.ResourceTypeMax; rt++ {
			if m.ResourceLocations.HasType(r, rt) {
				stats.numResourceType[rt]++
			}
		}
	}
	return result
}
