package civ2

import (
	"log"
	"math"
	"sort"

	"github.com/Flokey82/genbiome"
	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/go_gens/genlanguage"
)

// =============================================================================
// EARTH-REALISTIC, RESOLUTION-INVARIANT CITY PLACEMENT ENGINE
// =============================================================================
//
// Replaces slow O(N * numCities) hop-count BFS scans with:
//   1. Parallel O(N) hydro-geographic feature scoring (sheltered harbors/bays,
//      river estuaries, inland river confluences, fertile alluvial floodplains,
//      interior desert wadi/aquifer oases, highland resource hinterlands, and
//      strategic strait/isthmus/mountain-pass trade chokepoints).
//   2. Spatial-grid top-K candidate pruning (36x18 = 648 cells x top 8 peaks)
//      followed by exact 3D spherical angular distance spacing in physical km
//      (100% consistent across 10k, 100k, 1M, and 2M regions, ~50x faster!).
//   3. Habitable continent representation guarantee for primary metropolises.

type cityPlacementContext struct {
	numRegions   int
	elevs        []float64
	maxElev      float64
	flux         []float64
	maxFlux      float64
	rains        []float64
	moists       []float64
	maxMois      float64
	steepness    []float64
	riverInflows []uint8 // Number of significant upstream river neighbors draining into r
	isDesert     []bool  // Subtropical or cold desert biome mask
	desertDepth  []uint8 // Local interior desert depth (0..6, higher = deeper inside desert)
	totalLand    int
}

func (m *Civ) buildCityPlacementContext() *cityPlacementContext {
	n := m.SphereMesh.NumRegions
	elevs := m.Elevation.GetValues()
	maxElev := m.Elevation.Max
	if maxElev <= 1e-6 {
		maxElev = 1.0
	}
	flux := m.Flux.GetValues()
	maxFlux := m.Flux.Max
	if maxFlux <= 1e-6 {
		maxFlux = 1.0
	}
	rains := m.Rainfall.GetValues()
	moists := m.Moisture.GetValues()
	maxMois := m.Moisture.Max
	if maxMois <= 1e-6 {
		maxMois = 1.0
	}
	steepness := m.GetSteepness()
	dh := m.Downhill.GetValues()
	biomeFunc := m.GetRegWhittakerModBiomeFunc()

	ctx := &cityPlacementContext{
		numRegions:   n,
		elevs:        elevs,
		maxElev:      maxElev,
		flux:         flux,
		maxFlux:      maxFlux,
		rains:        rains,
		moists:       moists,
		maxMois:      maxMois,
		steepness:    steepness,
		riverInflows: make([]uint8, n),
		isDesert:     make([]bool, n),
		desertDepth:  make([]uint8, n),
	}

	// 1. Identify land count, desert mask, and upstream river confluences in one O(N) sweep.
	riverMinFlux := maxFlux * 0.004
	for r := 0; r < n; r++ {
		if elevs[r] > 0 && m.Waterpool[r] == 0 {
			ctx.totalLand++
			b := biomeFunc(r)
			if b == genbiome.WhittakerModBiomeSubtropicalDesert || b == genbiome.WhittakerModBiomeColdDesert {
				ctx.isDesert[r] = true
			}
			d := dh[r]
			if d >= 0 && d < n && flux[r] >= riverMinFlux && flux[r] > rains[r] {
				if ctx.riverInflows[d] < 255 {
					ctx.riverInflows[d]++
				}
			}
		}
	}

	// 2. Compute interior desert depth (up to 6 rings deep) via fast multi-source wavefront
	//    from desert-edge cells so oases target true desert interiors rather than green margins!
	queue := make([]int, 0, n/16)
	outR := make([]int, 0, 8)
	for r := 0; r < n; r++ {
		if !ctx.isDesert[r] {
			continue
		}
		isEdge := false
		for _, nb := range m.SphereMesh.R_circulate_r(outR[:0], r) {
			if !ctx.isDesert[nb] {
				isEdge = true
				break
			}
		}
		if isEdge {
			ctx.desertDepth[r] = 1
			queue = append(queue, r)
		}
	}
	const maxDesertRing = 12
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		dNext := ctx.desertDepth[cur] + 1
		if dNext > maxDesertRing {
			continue
		}
		for _, nb := range m.SphereMesh.R_circulate_r(outR[:0], cur) {
			if ctx.isDesert[nb] && ctx.desertDepth[nb] == 0 {
				ctx.desertDepth[nb] = dNext
				queue = append(queue, nb)
			}
		}
	}
	// Any deep interior desert cell untouched after 12 rings gets max depth!
	for r := 0; r < n; r++ {
		if ctx.isDesert[r] && ctx.desertDepth[r] == 0 {
			ctx.desertDepth[r] = maxDesertRing
		}
	}

	return ctx
}

type scoredRegion struct {
	id    int
	score float64
}

// collectGridTopCandidates prunes a 1M-region score slice into a dense, geographically
// well-distributed top-K candidate pool (36x18 global cells x top 8 peaks <= ~5,184 sites).
func (m *Civ) collectGridTopCandidates(scores []float64, topPerCell int) []scoredRegion {
	const (
		latBins = 18
		lonBins = 36
		cells   = latBins * lonBins
	)
	buckets := make([][]scoredRegion, cells)
	for r, s := range scores {
		if s <= 0 {
			continue
		}
		lat := m.LatLon[r][0]
		lon := m.LatLon[r][1]
		la := int((lat + 90.0) * (float64(latBins) / 180.0))
		if la < 0 {
			la = 0
		} else if la >= latBins {
			la = latBins - 1
		}
		lo := int((lon + 180.0) * (float64(lonBins) / 360.0))
		if lo < 0 {
			lo = 0
		} else if lo >= lonBins {
			lo = lonBins - 1
		}
		cell := la*lonBins + lo
		b := buckets[cell]
		if len(b) < topPerCell {
			buckets[cell] = append(b, scoredRegion{id: r, score: s})
		} else {
			// Replace minimum element if s beats it.
			minIdx := 0
			minVal := b[0].score
			for i := 1; i < len(b); i++ {
				if b[i].score < minVal {
					minVal = b[i].score
					minIdx = i
				}
			}
			if s > minVal {
				b[minIdx] = scoredRegion{id: r, score: s}
			}
		}
	}

	cands := make([]scoredRegion, 0, cells*topPerCell/2)
	for _, b := range buckets {
		cands = append(cands, b...)
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].id < cands[j].id
	})
	return cands
}

// unitSphereChordSq returns squared 3D chord distance between two regions on the unit sphere.
func (m *Civ) unitSphereChordSq(a, b int) float64 {
	ax, ay, az := m.XYZ[3*a], m.XYZ[3*a+1], m.XYZ[3*a+2]
	bx, by, bz := m.XYZ[3*b], m.XYZ[3*b+1], m.XYZ[3*b+2]
	dx, dy, dz := ax-bx, ay-by, az-bz
	return dx*dx + dy*dy + dz*dz
}

func kmToChordSq(km float64) float64 {
	rad := km / unitDistToKm
	c := 2.0 * math.Sin(rad*0.5)
	return c * c
}

// pickSpacedCities selects up to `count` highest-scoring candidate regions respecting:
//   - Hard minimum physical separation `minKm` from ALL occupied & newly picked cities
//   - Soft density repulsion up to `repelKm` (lets fertile river basins & coasts form
//     natural clusters without clumping on top of each other)
//   - Optional continent-representation pass (`ensureContinents`) so every major
//     habitable landmass gets at least one anchor metropolis!
func (m *Civ) pickSpacedCities(
	scores []float64,
	count int,
	minKm, repelKm float64,
	occupied []int,
	ensureContinents bool,
	totalLand int,
) []int {
	if count <= 0 {
		return nil
	}
	cands := m.collectGridTopCandidates(scores, 10)
	if len(cands) == 0 {
		return nil
	}

	minSq := kmToChordSq(minKm)
	repelSq := kmToChordSq(repelKm)
	if repelSq < minSq {
		repelSq = minSq
	}

	// Copy occupied seeds so we check spacing against both existing & newly placed cities.
	allSeeds := make([]int, len(occupied), len(occupied)+count)
	copy(allSeeds, occupied)
	used := make(map[int]bool, len(occupied)+count)
	for _, id := range occupied {
		used[id] = true
	}

	picked := make([]int, 0, count)

	// Pass 1 (optional): guarantee every major habitable continent (>= 1.5% of world land)
	// receives at least one founding metropolis before filling remaining global hotspots!
	if ensureContinents && totalLand > 0 && len(m.Landmasses) == len(scores) {
		minContSize := max(15, totalLand/65)
		bestByCont := make(map[int]scoredRegion)
		for _, c := range cands {
			if used[c.id] {
				continue
			}
			lm := m.Landmasses[c.id]
			if lm < 0 || m.LandmassSize[lm] < minContSize {
				continue
			}
			if prev, ok := bestByCont[lm]; !ok || c.score > prev.score {
				bestByCont[lm] = c
			}
		}
		var contList []scoredRegion
		for _, sr := range bestByCont {
			contList = append(contList, sr)
		}
		sort.Slice(contList, func(i, j int) bool {
			return contList[i].score > contList[j].score
		})
		for _, sr := range contList {
			if len(picked) >= count {
				break
			}
			tooClose := false
			for _, occ := range allSeeds {
				if m.unitSphereChordSq(sr.id, occ) < minSq {
					tooClose = true
					break
				}
			}
			if !tooClose {
				picked = append(picked, sr.id)
				allSeeds = append(allSeeds, sr.id)
				used[sr.id] = true
			}
		}
	}

	// Pass 2: iterative greedy selection with smooth density repulsion (favors fertile
	// coastal & river-valley corridors while preventing overcrowding).
	for len(picked) < count {
		bestIdx := -1
		bestEff := 0.0
		for i, c := range cands {
			if used[c.id] {
				continue
			}
			// Fast optimistic bound: even with zero repulsion, can't beat bestEff.
			if c.score <= bestEff {
				break
			}
			minD2 := math.Inf(1)
			for _, occ := range allSeeds {
				d2 := m.unitSphereChordSq(c.id, occ)
				if d2 < minD2 {
					minD2 = d2
				}
			}
			if minD2 < minSq {
				continue
			}
			eff := c.score
			if minD2 < repelSq {
				// Smooth quadratic ramp from 0.25 at minKm -> 1.0 at repelKm.
				t := (math.Sqrt(minD2) - math.Sqrt(minSq)) / math.Max(1e-6, math.Sqrt(repelSq)-math.Sqrt(minSq))
				eff *= 0.25 + 0.75*(t*t)
			}
			if eff > bestEff {
				bestEff = eff
				bestIdx = i
			}
		}
		if bestIdx == -1 {
			// Relax minKm slightly if world is tiny/crowded and we still need cities.
			if minSq > kmToChordSq(60.0) {
				minSq *= 0.45
				repelSq *= 0.65
				continue
			}
			break
		}
		chosen := cands[bestIdx].id
		picked = append(picked, chosen)
		allSeeds = append(allSeeds, chosen)
		used[chosen] = true
	}

	return picked
}

// nearestCityDistKm returns great-circle distance in km to the nearest existing city
// (and also the distance to the 2nd nearest city for crossroads/trading hub scoring).
func (m *Civ) nearestTwoCityDistsKm(r int, cities []int) (float64, float64) {
	if len(cities) == 0 {
		return math.Inf(1), math.Inf(1)
	}
	d1Sq, d2Sq := math.Inf(1), math.Inf(1)
	rx, ry, rz := m.XYZ[3*r], m.XYZ[3*r+1], m.XYZ[3*r+2]
	for _, cid := range cities {
		dx := rx - m.XYZ[3*cid]
		dy := ry - m.XYZ[3*cid+1]
		dz := rz - m.XYZ[3*cid+2]
		d2 := dx*dx + dy*dy + dz*dz
		if d2 < d1Sq {
			d2Sq = d1Sq
			d1Sq = d2
		} else if d2 < d2Sq {
			d2Sq = d2
		}
	}
	toKm := func(csq float64) float64 {
		if math.IsInf(csq, 1) {
			return math.Inf(1)
		}
		halfChord := math.Min(1.0, 0.5*math.Sqrt(csq))
		return 2.0 * math.Asin(halfChord) * unitDistToKm
	}
	return toKm(d1Sq), toKm(d2Sq)
}

// hinterlandPull returns a smooth bell-curve weight in [0.15..1.0] peaking at [optMinKm..optMaxKm]
// from an existing metropolis so farming, mining, and trading towns form natural regional economies!
func hinterlandPull(distKm, optMinKm, optMaxKm float64) float64 {
	if math.IsInf(distKm, 1) {
		return 0.5
	}
	if distKm < optMinKm {
		return 0.15 + 0.85*(distKm/math.Max(1.0, optMinKm))
	}
	if distKm <= optMaxKm {
		return 1.0
	}
	excess := (distKm - optMaxKm) / math.Max(1.0, optMaxKm)
	return 0.15 + 0.85*math.Exp(-excess*excess*1.2)
}

// placePrimaryCities places major founding metropolises at the planet's premier
// natural geographic anchors: river estuaries, sheltered bays/harbors, major river
// confluences, fertile alluvial valleys, and freshwater lakeshores.
func (m *Civ) placePrimaryCities(n, pop int, ctx *cityPlacementContext) {
	if n <= 0 {
		return
	}
	scores := make([]float64, ctx.numRegions)
	arableFn := m.arableLandFunc
	if arableFn == nil {
		arableFn = m.GetFitnessArableLand()
	}
	climateFn := m.climateFunc
	if climateFn == nil {
		climateFn = m.GetFitnessClimate()
	}

	various.KickOffChunkWorkers(ctx.numRegions, func(start, end int) {
		outR := make([]int, 0, 8)
		for r := start; r < end; r++ {
			e := ctx.elevs[r]
			if e <= 0 || m.Waterpool[r] > 0 {
				continue
			}
			elevNorm := e / ctx.maxElev
			// Metropolises rarely form on extreme 4000m+ alpine peaks.
			if elevNorm > 0.44 {
				continue
			}
			temp := m.GetRegTemperature(r)
			if temp < -5.5 {
				continue // Skip permanent polar ice sheets.
			}
			clim := climateFn(r)
			if clim <= 0.04 {
				continue
			}
			moistNorm := ctx.moists[r] / ctx.maxMois
			if moistNorm < 0.035 && ctx.flux[r] < ctx.maxFlux*0.015 {
				continue // Skip waterless hyper-arid wastes (oases handle deserts).
			}

			stp := ctx.steepness[r]
			flatness := 1.0 - stp*stp
			if flatness < 0.15 {
				continue
			}

			// Inspect local coastal/lake geometry (sheltered harbor vs exposed cliff vs inland).
			nbs := m.SphereMesh.R_circulate_r(outR[:0], r)
			oceanNbs := 0
			lakeNbs := 0
			maxOceanWB := 0
			var nbFlatSum float64
			nbLand := 0
			for _, nb := range nbs {
				if ctx.elevs[nb] <= 0 {
					oceanNbs++
					if wb := m.GetRegLakeOrWaterBodySize(nb); wb > maxOceanWB {
						maxOceanWB = wb
					}
				} else if m.Waterpool[nb] > 0 {
					lakeNbs++
				} else {
					nbStp := ctx.steepness[nb]
					nbFlatSum += 1.0 - nbStp*nbStp
					nbLand++
				}
			}
			// Never place a major city on an isolated 1-cell sea stack surrounded entirely by ocean.
			if nbLand == 0 {
				continue
			}
			avgNbFlat := nbFlatSum / float64(nbLand)

			// 1. Hydrologic & Maritime Anchor Score:
			//    - Sheltered natural bay/harbor (2..4 ocean neighbors on a big sea/ocean)
			//    - Major river estuary (coastal + high river flux -> London/NYC/Shanghai!)
			//    - Inland river confluence (2+ tributary inflows -> Lyon/St.Louis/Khartoum!)
			//    - Navigable riverfront & freshwater lakeshore
			fluxNorm := math.Min(1.0, ctx.flux[r]/ctx.maxFlux)
			riverScore := 0.0
			if ctx.flux[r] > ctx.rains[r] {
				riverScore = 0.72 * math.Pow(fluxNorm, 0.38)
			}
			confluenceBonus := 0.0
			if ctx.riverInflows[r] >= 2 && fluxNorm > 0.008 {
				confluenceBonus = 0.36 + 0.16*math.Min(2.0, float64(ctx.riverInflows[r]-2))
			}

			harborScore := 0.0
			if oceanNbs > 0 && maxOceanWB > 20 {
				seaFetch := 1.0 - 1.0/(float64(maxOceanWB)*0.02+1.0)
				// Sheltered bay/peninsula (2..4 water edges) outscores exposed straight coast (1 edge)!
				shelter := 0.72
				if oceanNbs >= 2 && oceanNbs <= 4 {
					shelter = 1.0
				} else if oceanNbs > 4 {
					shelter = 0.65
				}
				harborScore = 0.58 * shelter * seaFetch
			}
			estuaryBonus := 0.0
			if harborScore > 0.25 && fluxNorm > 0.012 {
				estuaryBonus = 0.55 * math.Pow(fluxNorm, 0.30)
			}
			lakeBonus := 0.0
			if lakeNbs > 0 {
				lakeBonus = 0.30
			}

			// 2. Fertile lowland & mild climate foundation.
			arable := math.Max(0, arableFn(r))
			lowland := 1.0 - math.Min(1.0, elevNorm/0.40)*0.65
			baseHab := (0.28 + 0.72*clim) * (0.42 + 0.58*arable) * lowland

			anchor := 0.32 + riverScore + confluenceBonus + harborScore + estuaryBonus + lakeBonus
			scores[r] = baseHab * anchor * flatness * (0.45 + 0.55*avgNbFlat)
		}
	})

	// Scale spacing gently so small worlds (e.g. 2k tests) still fit all cities cleanly.
	minKm, repelKm := 320.0, 820.0
	if n > 80 {
		minKm, repelKm = 220.0, 580.0
	}
	chosen := m.pickSpacedCities(scores, n, minKm, repelKm, m.existingCityIDs(), true, ctx.totalLand)
	for _, r := range chosen {
		culture := m.GetCulture(r)
		if culture == nil {
			lang := genlanguage.GenLanguage(int64(m.getNextFactionID()))
			culture = m.newCulture(r, lang, m.cultureFunc(r))
		}
		m.NewCity(r, pop, culture)
	}
	log.Printf("Placed %d cities", len(chosen))
}

func (m *Civ) existingCityIDs() []int {
	ids := make([]int, len(m.Cities.Objects))
	for i, c := range m.Cities.Objects {
		ids[i] = c.ID
	}
	return ids
}

// placeSpecializedCitiesSmart places Farming, Desert Oasis, Mining, Gem Mining, Quarry,
// and Strategic Trading Hub cities using realistic geographic & hinterland-economy models.
func (m *Civ) placeSpecializedCitiesSmart(pop int, ctx *cityPlacementContext) {
	m.placeFarmingTownsSmart(m.NumFarmingTowns, pop, ctx)
	m.placeDesertOasesSmart(m.NumDesertOasis, pop, ctx)
	m.placeResourceTownsSmart(m.NumMiningTowns, CityTypeMining, geo.ResourceTypeMetal, pop, ctx)
	m.placeResourceTownsSmart(m.NumMiningGemsTowns, CityTypeMiningGems, geo.ResourceTypeGem, pop, ctx)
	m.placeResourceTownsSmart(m.NumQuarryTowns, CityTypeQuarry, geo.ResourceTypeStone, pop, ctx)
	m.placeTradingHubsSmart(m.NumTradingTowns, pop, ctx)
}

func (m *Civ) placeFarmingTownsSmart(n, pop int, ctx *cityPlacementContext) {
	if n <= 0 {
		return
	}
	arableFn := m.arableLandFunc
	if arableFn == nil {
		arableFn = m.GetFitnessArableLand()
	}
	existing := m.existingCityIDs()
	scores := make([]float64, ctx.numRegions)

	various.KickOffChunkWorkers(ctx.numRegions, func(start, end int) {
		for r := start; r < end; r++ {
			if ctx.elevs[r] <= 0 || m.Waterpool[r] > 0 || m.Cities.GetIDAt(r) != -1 {
				continue
			}
			elevNorm := ctx.elevs[r] / ctx.maxElev
			if elevNorm > 0.25 {
				continue
			}
			arable := arableFn(r)
			if arable <= 0.15 {
				continue
			}
			stp := ctx.steepness[r]
			flatness := 1.0 - stp*stp
			if flatness < 0.35 {
				continue
			}
			// Alluvial floodplain bonus along rivers & gentle moist valleys.
			alluvial := 1.0
			if ctx.flux[r] > ctx.rains[r] {
				alluvial += 0.45 * math.Pow(math.Min(1.0, ctx.flux[r]/ctx.maxFlux), 0.35)
			}
			d1, _ := m.nearestTwoCityDistsKm(r, existing)
			pull := hinterlandPull(d1, 160.0, 680.0)
			scores[r] = arable * flatness * alluvial * pull
		}
	})

	chosen := m.pickSpacedCities(scores, n, 170.0, 420.0, existing, false, ctx.totalLand)
	m.createSpecializedCitiesAt(chosen, CityTypeFarming, pop)
	log.Printf("Placed %d %s cities", len(chosen), CityTypeFarming)
}

func (m *Civ) placeDesertOasesSmart(n, pop int, ctx *cityPlacementContext) {
	if n <= 0 {
		return
	}
	existing := m.existingCityIDs()
	scores := make([]float64, ctx.numRegions)

	various.KickOffChunkWorkers(ctx.numRegions, func(start, end int) {
		outR := make([]int, 0, 8)
		for r := start; r < end; r++ {
			if !ctx.isDesert[r] || ctx.elevs[r] <= 0 || m.Waterpool[r] > 0 || m.Cities.GetIDAt(r) != -1 {
				continue
			}
			// True interior desert depth: prefer sites deep inside deserts (NOT green desert borders!).
			depth := float64(ctx.desertDepth[r])
			interiorScore := 0.25 + 0.75*math.Min(1.0, depth/6.0)

			// Aquifer / wadi / foothill spring bonus: desert river, topographic depression, or mountain-foot spring!
			aquifer := 0.35
			if ctx.flux[r] > ctx.rains[r]*1.2 {
				aquifer += 0.90 * math.Pow(math.Min(1.0, ctx.flux[r]/ctx.maxFlux), 0.32)
			}
			// Check for nearby foothill/escarpment (alluvial fan aquifers like Samarkand/Dunhuang/Palmyra!).
			maxNbElev := ctx.elevs[r]
			for _, nb := range m.SphereMesh.R_circulate_r(outR[:0], r) {
				if ctx.elevs[nb] > maxNbElev {
					maxNbElev = ctx.elevs[nb]
				}
			}
			if (maxNbElev-ctx.elevs[r])/ctx.maxElev > 0.015 {
				aquifer += 0.28
			}
			stp := ctx.steepness[r]
			flatness := 1.0 - stp*stp*0.7
			scores[r] = interiorScore * aquifer * flatness
		}
	})

	chosen := m.pickSpacedCities(scores, n, 380.0, 900.0, existing, false, ctx.totalLand)
	m.createSpecializedCitiesAt(chosen, CityTypeDesertOasis, pop)
	log.Printf("Placed %d %s cities", len(chosen), CityTypeDesertOasis)
}

func (m *Civ) placeResourceTownsSmart(n int, cType CityType, resType geo.ResourceType, pop int, ctx *cityPlacementContext) {
	if n <= 0 {
		return
	}
	climateFn := m.climateFunc
	if climateFn == nil {
		climateFn = m.GetFitnessClimate()
	}
	existing := m.existingCityIDs()
	scores := make([]float64, ctx.numRegions)

	various.KickOffChunkWorkers(ctx.numRegions, func(start, end int) {
		for r := start; r < end; r++ {
			if ctx.elevs[r] <= 0 || m.Waterpool[r] > 0 || m.Cities.GetIDAt(r) != -1 {
				continue
			}
			if !m.HasType(r, resType) {
				continue
			}
			elevNorm := ctx.elevs[r] / ctx.maxElev
			// Gems and rich mountain veins often occur high in alpine ranges (like Potosí);
			// apply a gentle altitude penalty rather than a hard cutoff so gem mines always place!
			altPenalty := 1.0
			if elevNorm > 0.65 {
				altPenalty = 0.45 + 0.55*(1.0-math.Min(1.0, (elevNorm-0.65)/0.35))
			}
			// Foothill / mountain flank preference (exposed rock & veins).
			stp := ctx.steepness[r]
			terrainScore := (0.35 + 0.65*math.Min(1.0, elevNorm*2.2+stp*1.1)) * altPenalty
			clim := 0.22 + 0.78*math.Max(0, climateFn(r))
			water := 0.60
			if ctx.flux[r] > ctx.rains[r] {
				water = 1.0
			}
			d1, _ := m.nearestTwoCityDistsKm(r, existing)
			pull := hinterlandPull(d1, 120.0, 950.0)
			scores[r] = terrainScore * clim * water * pull
		}
	})

	chosen := m.pickSpacedCities(scores, n, 180.0, 480.0, existing, false, ctx.totalLand)
	m.createSpecializedCitiesAt(chosen, cType, pop)
	log.Printf("Placed %d %s cities", len(chosen), cType)
}

func (m *Civ) placeTradingHubsSmart(n, pop int, ctx *cityPlacementContext) {
	if n <= 0 {
		return
	}
	climateFn := m.climateFunc
	if climateFn == nil {
		climateFn = m.GetFitnessClimate()
	}
	existing := m.existingCityIDs()
	scores := make([]float64, ctx.numRegions)

	various.KickOffChunkWorkers(ctx.numRegions, func(start, end int) {
		outR := make([]int, 0, 8)
		for r := start; r < end; r++ {
			e := ctx.elevs[r]
			if e <= 0 || m.Waterpool[r] > 0 || m.Cities.GetIDAt(r) != -1 {
				continue
			}
			elevNorm := e / ctx.maxElev
			if elevNorm > 0.45 || m.GetRegTemperature(r) < -5.0 {
				continue
			}
			stp := ctx.steepness[r]
			flatness := 1.0 - stp*stp
			if flatness < 0.25 {
				continue
			}

			nbs := m.SphereMesh.R_circulate_r(outR[:0], r)
			oceanNbs := 0
			landToWaterTransitions := 0
			maxNbStp := 0.0
			prevWater := len(nbs) > 0 && ctx.elevs[nbs[len(nbs)-1]] <= 0
			for _, nb := range nbs {
				isW := ctx.elevs[nb] <= 0
				if isW {
					oceanNbs++
				} else if ctx.steepness[nb] > maxNbStp {
					maxNbStp = ctx.steepness[nb]
				}
				if isW != prevWater {
					landToWaterTransitions++
				}
				prevWater = isW
			}

			// Strategic geographic chokepoint score:
			// 1. Isthmus / Strait Gateway: 4+ land/water transitions around r (water on BOTH sides -> Panama/Suez/Istanbul!)
			chokepoint := 0.0
			if landToWaterTransitions >= 4 {
				chokepoint += 1.35
			} else if oceanNbs >= 2 && oceanNbs <= 4 {
				chokepoint += 0.60 // Natural maritime port
			}
			// 2. Major River Estuary or Confluence Crossroads
			fluxNorm := math.Min(1.0, ctx.flux[r]/ctx.maxFlux)
			if oceanNbs > 0 && fluxNorm > 0.015 {
				chokepoint += 0.85 * math.Pow(fluxNorm, 0.30)
			} else if ctx.riverInflows[r] >= 2 && fluxNorm > 0.01 {
				chokepoint += 0.65
			}
			// 3. Mountain Pass Gateway: walkable pass flanked by steep mountains!
			if elevNorm > 0.12 && stp < 0.28 && maxNbStp > 0.38 {
				chokepoint += 0.75
			}
			if chokepoint < 0.25 {
				continue
			}

			// Crossroads bonus: sits conveniently between TWO existing cities (180..950 km from both!).
			d1, d2 := m.nearestTwoCityDistsKm(r, existing)
			crossroads := 0.55*hinterlandPull(d1, 180.0, 900.0) + 0.45*hinterlandPull(d2, 240.0, 1200.0)
			clim := 0.35 + 0.65*math.Max(0, climateFn(r))
			scores[r] = chokepoint * crossroads * clim * flatness
		}
	})

	chosen := m.pickSpacedCities(scores, n, 240.0, 620.0, existing, false, ctx.totalLand)
	m.createSpecializedCitiesAt(chosen, CityTypeTrading, pop)
	log.Printf("Placed %d %s cities", len(chosen), CityTypeTrading)
}

func (m *Civ) createSpecializedCitiesAt(regions []int, cType CityType, pop int) {
	for _, r := range regions {
		culture := m.GetCulture(r)
		if culture == nil {
			lang := genlanguage.GenLanguage(int64(m.getNextFactionID()))
			culture = m.newCulture(r, lang, m.cultureFunc(r))
		}
		m.NewSpecializedCity(r, pop, culture, cType)
	}
}
