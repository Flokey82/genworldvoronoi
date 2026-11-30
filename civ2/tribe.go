package civ2

import (
	"fmt"
	"sync/atomic"

	"github.com/Flokey82/genbiome"
)

var tribeID atomic.Int64

func nextTribeID() int {
	return int(tribeID.Add(1))
}

// Tribe represents a tribe in the simulation.
type Tribe struct {
	BaseEntity
	ClanName   string
	RegionID   int
	Aggressive bool
	Path       *Path
	Settling   bool
	Origin     *City // TODO: Improve this.
}

// GetRegionID returns the current map region occupied by the tribe.
func (t *Tribe) GetRegionID() int {
	return t.RegionID
}

func (t *Tribe) Name() string {
	if t.ClanName != "" {
		return t.ClanName
	}
	if t.Origin != nil {
		return fmt.Sprintf("Exiles of %s", t.Origin.Name)
	}
	if t.BaseEntity.Name != "" {
		return t.BaseEntity.Name
	}
	return fmt.Sprintf("Clan %d", t.ID)
}

// ToSettlement converts the tribe to a settlement.
func (t *Tribe) ToSettlement(n int) *Settlement {
	n = min(n, t.Population)
	// Update culture based on region.
	s := &Settlement{
		BaseEntity: BaseEntity{
			ID:              t.RegionID,
			Name:            t.Culture.Language.MakeCityName(),
			Population:      n,
			Culture:         t.Culture, // TODO: Switch to sedentary culture?
			Type:            ObjectTypeSettlement,
			Storage:         t.Storage,
			GoverningPeople: newGoverningPeople(),
			Infrastructure:    t.Infrastructure,
			ConstructionQueue: t.ConstructionQueue,
			Military:          t.Military,
		},
	}
	// TODO: Add the settlement to the region.

	// Abandon the tribe.
	t.Population = max(0, t.Population-n)

	return s
}

// Grow the population.
func (t *Tribe) Grow(nDays int) {
	const growthRate = 0.001 // 0.1% growth per year.
	t.BaseEntity.Grow(nDays, growthRate)
}

// Split the tribe into two tribes.
func (t *Tribe) Split(m *Civ, pop int) *Tribe {
	pop = min(pop, t.Population)
	t.Population -= pop

	c := t.Culture
	if m.Rand.Float64() < 0.5 {
		if nc := m.GetCulture(t.RegionID); nc != nil {
			c = nc
		}
	}

	t2 := m.NewTribeWithCulture(t.RegionID, pop, c)
	t2.Aggressive = t.Aggressive
	return t2
}

func (t *Tribe) SetPath(path *Path) {
	t.Path = path
	if path != nil && t.Path.Peek() == t.RegionID {
		t.Path.Next() // Skip the current region.
	}
}

func (m *Civ) navigateOneStep(t *Tribe, region int, navCache *NavCache) bool {
	// Plan the path to the neighbor region.
	newPath := &Path{
		From:  t.RegionID,
		To:    region,
		Steps: []int{region, t.RegionID},
		Idx:   0,
	}
	t.SetPath(newPath)
	return true
}

func (m *Civ) navigateMultiStep(t *Tribe, region int, navCache *NavCache) bool {
	// Plan the path to the neighbor region.
	newPath, found := PlanPath(navCache.GetTile(t.RegionID), navCache.GetTile(region))
	if found {
		t.SetPath(newPath)
	}
	return found
}

// pickNCradlesOfCivilization returns the n most suitable regions
// for the cradle of civilization (of the given biome).
func (m *Civ) pickNCradlesOfCivilization(n int, useBiome bool) []int {
	// Get elevation values.
	elevs := m.Elevation.GetValues()

	// This function will return true if the region is valid for the current cradle.
	var validRegion func(r, n int) bool
	if useBiome {
		bf := m.GetRegWhittakerModBiomeFunc()
		validRegion = func(r, n int) bool {
			return bf(r) == genbiome.WhittakerModBiomeTemperateGrassland
		}
	} else {
		validRegion = func(r, n int) bool {
			return m.cultureFunc(r) == CultureType(max(n%int(CultureTypeCount), 1))
		}
	}

	// The distance seed point function, returning seed points/regions that we
	// want to be far away from.
	// For now we just maximize the distance to the other cradles of civilization.
	bestRegions := make([]int, 0, n)

	// Get the stop regions, i.e. regions that we don't want to place cradles in.
	stopRegions := make(map[int]bool)

	// Place n cradles of the given type.
	regDistanceC := m.AssignDistanceField(bestRegions, stopRegions)
	for i := 0; i < n; i++ {
		scores := m.CalcCityScoreWithDistanceField(func(r int) float64 {
			if elevs[r] > 0 && validRegion(r, i) {
				return float64(m.calcMaxPopPerRegion(r))
			}
			return 0.0
		}, regDistanceC)

		// Find the region with the highest fitness score.
		bestScore := 0.0
		bestRegion := -1
		for r, s := range scores {
			if s > bestScore {
				bestScore = s
				bestRegion = r
			}
		}
		if bestRegion == -1 {
			// Fallback to any habitable land region instead of panicking on small or unusual worlds.
			fallbackScores := m.CalcCityScoreWithDistanceField(func(r int) float64 {
				if elevs[r] > 0 {
					return float64(m.calcMaxPopPerRegion(r))
				}
				return 0.0
			}, regDistanceC)
			for r, s := range fallbackScores {
				if s > bestScore {
					bestScore = s
					bestRegion = r
				}
			}
			if bestRegion == -1 {
				break
			}
		}
		// Place a cradle at the region with the highest fitness score.
		bestRegions = append(bestRegions, bestRegion)

		// Update the distance field.
		regDistanceC = m.UpdateDistanceField(regDistanceC, bestRegions, stopRegions)
	}
	return bestRegions
}
