package civ2

import (
	"github.com/Flokey82/genbiome"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func (m *Civ) tickCultures(nDays int) {
	// Clean up the cultures.
	m.Cultures.Clean()

	// Re-expand culture territories and refresh 1M-region stats when culture count changes
	// or every 10 years (avoids 1M-region scans & Dijkstra every single year!).
	curYear := m.Geo.Calendar.GetYear()
	needsRefresh := m.lastCultCount != len(m.Cultures.Objects) ||
		curYear-m.lastCultExpYr >= 10 ||
		m.lastCultExpYr == 0 ||
		m.cachedCultStats == nil
	if needsRefresh {
		m.Cultures.ResetRegions()
		seeds := make([]int, 0, len(m.Cultures.Objects))
		for _, c := range m.Cultures.Objects {
			seeds = append(seeds, c.ID)
		}
		m.expandCultures(seeds)
		m.lastCultExpYr = curYear
		m.lastCultCount = len(m.Cultures.Objects)
		m.refreshAllCultureMaterials()

		// Aggregate region stats and a bounded representative region sample per culture once!
		m.cachedCultStats = m.getAllCultureRegionStats()
		sample := make(map[int][]int, len(m.Cultures.Objects))
		const maxSamplePerCult = 128
		for r, cid := range m.Cultures.Regions {
			if cid >= 0 && len(sample[cid]) < maxSamplePerCult {
				sample[cid] = append(sample[cid], r)
			}
		}
		m.cachedCultSample = sample
	}

	allStats := m.cachedCultStats
	regByCult := m.cachedCultSample
	for _, c := range m.Cultures.Objects {
		stats := allStats[c.GetID()]
		if stats == nil {
			stats = &regionStats{numResourceType: make(map[geo.ResourceType]int)}
		}
		m.developSkills(c, stats, nDays)
		m.evolveCultureIdentity(c, stats, regByCult[c.GetID()])
		if c.Architecture != nil {
			c.Architecture.UpgradeEraForSkills(c)
		}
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
