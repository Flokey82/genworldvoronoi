package bio

import (
	"log"
	"math/rand"
	"time"

	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/genworldvoronoi/various"
)

// Bio handles the generation of life on the map (plants, animals, etc.).
type Bio struct {
	*BioConfig
	*geo.Geo
	Species                *geo.MultiReferences[Species] // All species on the map.
	SpeciesFamilyToRegions map[SpeciesFamily][]int       // Regions where each species family is found.
	GrowthDays             []int                         // Number of days within the growth period for each region.
	GrowthInsolation       []float64                     // Average insolation for each region during the growth period.
	AgricultureScore       []float64                     // Agricultural suitability score [0, 1] per region.
	HerbivoreScore         []float64                     // Herbivore habitat suitability score [0, 1] per region.
	CarnivoreScore         []float64                     // Carnivore habitat suitability score [0, 1] per region.
	rand                   *rand.Rand                    // Random number generator.
}

// NewBio initializes a Bio simulation layer on top of an existing Geo world.
func NewBio(g *geo.Geo, cfg *BioConfig) *Bio {
	if cfg == nil {
		cfg = NewBioConfig()
	}
	n := g.SphereMesh.NumRegions
	return &Bio{
		BioConfig:              cfg,
		Geo:                    g,
		GrowthDays:             make([]int, n),
		GrowthInsolation:       make([]float64, n),
		AgricultureScore:       make([]float64, n),
		HerbivoreScore:         make([]float64, n),
		CarnivoreScore:         make([]float64, n),
		Species:                geo.NewMultiReferences[Species](n),
		SpeciesFamilyToRegions: make(map[SpeciesFamily][]int),
		rand:                   rand.New(rand.NewSource(g.Seed)),
	}
}

// GenerateBiology computes growth periods, ecological suitability scores,
// places predefined and optional random species, and expands habitats.
func (b *Bio) GenerateBiology() {
	b.calcGrowthPeriod()
	b.calcSuitabilityScores()

	// Place predefined flora, fauna, and fungi species.
	b.placeAllSpecies(KingdomFlora)
	b.placeAllSpecies(KingdomFauna)
	b.placeAllSpecies(KingdomFungi)
	b.enrichPredefinedSpeciesTraits()

	if b.EnableRandomSpecies {
		b.GenerateProceduralEcology(b.NumSpecies)
	}
	b.expandSpecies()
	b.computeSpeciesHabitatCounts()
	b.indexSpeciesFamilies()
}

func (b *Bio) calcSuitabilityScores() {
	elevs := b.Elevation.GetValues()
	rains := b.Rainfall.GetValues()
	maxRain := b.Rainfall.Max
	if maxRain <= 0 {
		maxRain = 1
	}
	steeps := b.GetSteepness()

	various.KickOffChunkWorkers(b.SphereMesh.NumRegions, func(start, end int) {
		for r := start; r < end; r++ {
			if elevs[r] <= 0 {
				continue
			}
			growthFrac := float64(b.GrowthDays[r]) / 365.0
			rainFrac := rains[r] / maxRain
			if rainFrac > 1 {
				rainFrac = 1
			}
			flatness := 1.0 - steeps[r]
			if flatness < 0 {
				flatness = 0
			}
			sunFactor := 1.0
			if r < len(b.EffectiveSunlight) {
				sunFactor = 0.70 + 0.30*b.EffectiveSunlight[r]
			}
			ag := growthFrac * rainFrac * flatness * sunFactor
			b.AgricultureScore[r] = ag
			// Herbivores tolerate steeper terrain and shorter growing seasons than crops.
			herb := (0.6*growthFrac + 0.4*rainFrac) * (0.5 + 0.5*flatness)
			b.HerbivoreScore[r] = herb
			// Carnivores scale with herbivore density.
			b.CarnivoreScore[r] = herb * 0.75
		}
	})
}

func (b *Bio) indexSpeciesFamilies() {
	b.SpeciesFamilyToRegions = make(map[SpeciesFamily][]int)
	for r := 0; r < b.SphereMesh.NumRegions; r++ {
		seen := make(map[SpeciesFamily]bool)
		for _, sp := range b.Species.GetAt(r) {
			if sp.Family == "" || seen[sp.Family] {
				continue
			}
			seen[sp.Family] = true
			b.SpeciesFamilyToRegions[sp.Family] = append(b.SpeciesFamilyToRegions[sp.Family], r)
		}
	}
}

// calcGrowthPeriod calculates the duration of the potential growth
// period for each region (dormancy can be inferred), which will
// give us the potential for agricultural output (nr of harvests etc).
// Furthermore, it calculates the average insolation for each region
// during the growth period, which will influence the amount of
// agricultural output.
func (b *Bio) calcGrowthPeriod() {
	start := time.Now()
	useGoRoutines := true
	// Use go routines to process a chunk of regions at a time.
	if useGoRoutines {
		various.KickOffChunkWorkers(b.SphereMesh.NumRegions, b.calcGrowthPeriodChunk)
	} else {
		b.calcGrowthPeriodChunk(0, b.SphereMesh.NumRegions)
	}
	log.Println("calcGrowthPeriod took", time.Since(start))
}

func (b *Bio) calcGrowthPeriodChunk(start, end int) {
	rains := b.Rainfall.GetValues()
	// Calculate the duration of the potential growth period for each region.
	for r := start; r < end; r++ {
		var growthDays int
		var totalInsolation float64
		latDeg := b.LatLon[r][0]
		latRad := various.DegToRad(latDeg)
		for i := 0; i < 365; i++ {
			// Calculate daily average temperature.
			minT, maxT := b.GetMinMaxTemperatureOfDay(latDeg, i)
			avg := (minT + maxT) / 2

			// Count days where the average temperature supports plant growth and moisture is available.
			if avg > 5 && rains[r] > 0 {
				growthDays++
				totalInsolation += geo.CalcSolarRadiation(latRad, i)
			}
		}
		b.GrowthDays[r] = growthDays
		if growthDays > 0 {
			b.GrowthInsolation[r] = totalInsolation / float64(growthDays)
		} else {
			b.GrowthInsolation[r] = 0
		}
	}
}

func (b *Bio) Tick() {
	// TODO: Tick the species.
}
