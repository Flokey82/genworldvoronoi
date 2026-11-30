package bio

import (
	"container/heap"
	"fmt"
	"math"
	"sync/atomic"

	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/genworldvoronoi/various"
)

func (b *Bio) genNRandomSpecies(n int) {
	// TODO: Expand species from their origin until they encounter a competing
	// species or they can't exist in the climate/environment.

	// TODO: Ensure that we favor subtypes that are found in a particular biome.
	// Like trees in forests, or grass in grasslands.

	// TODO: Select prey and predators and add species if species are missing
	// that are needed for the food chain / balance the ecosystem.

	// TODO: Proper fitness function per species or per ecosphere.
	sf := func(r int) float64 {
		return 1.0
	}

	// TODO: Use directly competing species as seeds to maximize
	// distance between species that compete for the same resources.
	distSeedFunc := func() []int {
		var res []int
		for _, s := range b.Species.Objects {
			res = append(res, s.Origin)
		}
		return res
	}

	// Place n species on the map.
	for i := 0; i < n; i++ {
		b.PlaceSpecies(sf, distSeedFunc)
	}
}

// PlaceSpecies places another species on the map at the region with the highest fitness score.
func (b *Bio) PlaceSpecies(sf func(int) float64, distSeedFunc func() []int) *Species {
	// Score all regions, pick highest score.
	var newspecies int
	lastMax := math.Inf(-1)
	for i, val := range b.CalcFitnessScore(sf, distSeedFunc) {
		if val > lastMax {
			newspecies = i
			lastMax = val
		}
	}
	tf := b.getTolerancesForRegionFunc()
	return b.placeSpeciesAt(newspecies, tf)
}

// PlaceSpeciesAt places a species at the given region.
// TODO: Allow specifying the species type/subtype?
func (b *Bio) PlaceSpeciesAt(r int) *Species {
	tf := b.getTolerancesForRegionFunc()
	return b.placeSpeciesAt(r, tf)
}

func (b *Bio) placeSpeciesAt(r int, tf func(int) SpeciesTolerances) *Species {
	// TODO: Pick species type based on biome through a weighted random array.
	b.rand.Seed(b.Seed + int64(r))
	s := b.newSpecies(r, SpeciesKingdoms[b.rand.Intn(len(SpeciesKingdoms))], tf)
	b.Species.PlaceObjectAt(s, r)
	return s
}

func (b *Bio) expandSpecificSpecies(ss []*Species) []int {
	// For now, let's just do this the dumb way.
	// TODO: Species with different competition hashes should be able to coexist in
	// the same region?
	// We might need to create a full index of all regions for each unique
	// competition hash.... or, which is more wasteful, per species.
	idToSpecFit := make(map[int]func(int) float64)
	for _, s := range ss {
		idToSpecFit[s.GetID()] = b.getToleranceScoreFunc(s.SpeciesTolerances)
	}
	var queue geo.AscPriorityQueue
	heap.Init(&queue)
	outReg := make([]int, 0, 8)

	// Get maxFlux and maxElev for normalizing.
	flux := b.Flux.GetValues()
	maxFlux := b.Flux.Max

	elevs := b.Elevation.GetValues()
	maxElev := b.Elevation.Max

	// TODO: Move this to a generic function.
	terrainWeight := func(o, u, v int) float64 {
		// Don't cross from water to land and vice versa.
		if (elevs[u] > 0) != (elevs[v] > 0) {
			return -1
		}

		// Calculate horizontal distance.
		ulat := b.LatLon[u][0]
		ulon := b.LatLon[u][1]
		vlat := b.LatLon[v][0]
		vlon := b.LatLon[v][1]
		horiz := various.Haversine(ulat, ulon, vlat, vlon) / (2 * math.Pi)

		// Calculate vertical distance.
		vert := (elevs[v] - elevs[u]) / maxElev
		if vert > 0 {
			vert /= 10
		}
		diff := 1 + 0.25*math.Pow(vert/horiz, 2)

		// NOTE: Flux should only apply to animals since plants and fungi
		// don't need to worry about drowning.
		diff += 100 * math.Sqrt(flux[u]/maxFlux)
		if elevs[u] <= 0 {
			diff = 100
		}
		return horiz * diff
	}

	weight := func(o, u, v, id int) float64 {
		// Call species specific fitness function.
		sFit := idToSpecFit[id](v)
		if sFit < 0 {
			return -1
		}
		// Call terrain specific fitness function.
		tFit := terrainWeight(o, u, v)
		if tFit < 0 {
			return -1
		}
		return tFit * sFit
	}

	// 'terr' will hold a mapping of region to species.
	// The territory ID is the region number of the species origin.
	terr := initRegionSlice(b.SphereMesh.NumRegions)
	for _, s := range ss {
		terr[s.Origin] = s.ID
		for _, v := range b.SphereMesh.R_circulate_r(outReg, s.Origin) {
			newdist := weight(s.Origin, s.Origin, v, s.ID)
			if newdist < 0 {
				continue
			}
			heap.Push(&queue, &geo.QueueEntry{
				Score:       newdist,
				Origin:      s.Origin,
				Destination: v,
				ID:          s.ID,
			})
		}
	}

	// Extend territories until the queue is empty.
	for queue.Len() > 0 {
		u := heap.Pop(&queue).(*geo.QueueEntry)
		if terr[u.Destination] >= 0 {
			continue
		}
		terr[u.Destination] = u.ID
		for _, v := range b.SphereMesh.R_circulate_r(outReg, u.Destination) {
			if terr[v] >= 0 {
				continue
			}
			newdist := weight(u.Origin, u.Destination, v, u.ID)
			if newdist < 0 {
				continue
			}
			heap.Push(&queue, &geo.QueueEntry{
				Score:       u.Score + newdist,
				Origin:      u.Origin,
				Destination: v,
				ID:          u.ID,
			})
		}
	}
	return terr
}

func (b *Bio) expandSpecies() {
	// We group the species by the competition hash.
	// We then expand the species from the origin until we encounter a competing species.

	groupToSpecies := make(map[SpeciesGroup][]*Species)
	var groups []SpeciesGroup

	// Group species by competition hash and familiy.
	for _, s := range b.Species.Objects {
		group := s.Group()
		if _, ok := groupToSpecies[group]; !ok {
			groups = append(groups, group)
		}
		groupToSpecies[group] = append(groupToSpecies[group], s)
	}

	// Now we iterate over the groups and expand the species for each group.
	b.Species.ResetRegions()
	for _, group := range groups {
		// Map id to object.
		objByID := make(map[int]*Species)
		for _, s := range groupToSpecies[group] {
			objByID[s.ID] = s
		}
		terr := b.expandSpecificSpecies(groupToSpecies[group])

		// Add the territories to the species.
		for r, id := range terr {
			if id >= 0 {
				b.Species.PlaceObjectAt(objByID[id], r)
			}
		}
	}
}

func (b *Bio) newSpecies(r int, t SpeciesKingdom, tf func(int) SpeciesTolerances) *Species {
	// TODO: Get culture and language from the region and use it to generate the name.
	s := &Species{
		ID:     getNextSpeciesID(),
		Origin: r,
		SpeciesProperties: SpeciesProperties{
			Kingdom: t,
			Size:    SpeciesSizes[b.rand.Intn(len(SpeciesSizes))],
		},
		SpeciesTolerances: tf(r),
	}

	// Pick subtype and mode of locomotion.
	if s.Ecosphere.IsWater() {
		subTypes := speciesKingdomToFamiliesWater[s.Kingdom]
		s.Family = subTypes[b.rand.Intn(len(subTypes))]
		s.Locomotion = s.Family.Locomotion()
		// There is further a remote chance that we have another way of locomotion.
		if b.rand.Float64() < 0.01 {
			s.Locomotion |= LocomotionTypesWater[b.rand.Intn(len(LocomotionTypesWater))]
		}
	} else {
		subTypes := speciesKingdomToFamiliesLand[s.Kingdom]
		s.Family = subTypes[b.rand.Intn(len(subTypes))]
		s.Locomotion = s.Family.Locomotion()
		// There is further a remote chance that we have another way of locomotion.
		if b.rand.Float64() < 0.02 {
			s.Locomotion |= LocomotionTypesLand[b.rand.Intn(len(LocomotionTypesLand))]
		}
	}

	// Pick a name.
	s.Name = b.genSpeciesNameByFamily(s.Family)

	// Pick a random type of prey.
	digestiveSystems := s.Kingdom.DigestiveSystems()
	s.Digestion = digestiveSystems[b.rand.Intn(len(digestiveSystems))]

	return s
}

func (b *Bio) getSpeciesScores(s *Species) []float64 {
	scores := make([]float64, b.SphereMesh.NumRegions)
	tsf := b.getToleranceScoreFunc(s.SpeciesTolerances)
	chunkProcessor := func(start, end int) {
		for i := start; i < end; i++ {
			scores[i] = tsf(i)
		}
	}

	useGoRoutines := true
	if useGoRoutines {
		// Use goroutines to process the chunks.
		various.KickOffChunkWorkers(b.SphereMesh.NumRegions, chunkProcessor)
	} else {
		// Use the main thread to process the chunks.
		chunkProcessor(0, b.SphereMesh.NumRegions)
	}
	return scores
}

var speciesID atomic.Int64

func getNextSpeciesID() int {
	return int(speciesID.Add(1))
}

type Species struct {
	ID     int
	Name   string
	Origin int // The region where the species originated, acts as a seed.
	SpeciesProperties
	SpeciesTolerances
	SpeciesUseProfile
}

// GetID returns the species ID.
func (s Species) GetID() int {
	return s.ID
}

func (s *Species) String() string {
	return fmt.Sprintf("%s (%s) %s\n", s.Name, s.SpeciesProperties.String(), s.SpeciesTolerances.String())
}
