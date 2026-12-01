package geo

import (
	"log"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/go_gens/vectors"
	"github.com/Flokey82/spheremesh"
)

type Geo struct {
	*GeoConfig // Geo configuration
	*Calendar
	*BaseObject
	//*Resources                          // Natural resources.
	*ResourceLocations                  // Resource locations.
	HourOfDay            float64        // Hour of the day (0.0 - 24.0), used for various visualizations (remove?)
	PlateToVector        []vectors.Vec3 // Plate tectonics / movement vectors
	PlateIsOcean         map[int]bool   // Plate was chosen to be an ocean plate
	PlateRegs            []int          // Plate seed points / regions
	RegionToWindVec      [][2]float64   // Point / region wind vector
	RegionToWindVecLocal [][2]float64   // Point / region wind vector (local)
	RegionToOceanVec     [][2]float64   // Point / region ocean current vector
	RegionToPlate        []int          // Point / region to plate mapping
	Ocean_r              []int                // Ocean regions
	Mountain_r           []int                // Mountain regions
	Coastline_r          []int                // Coastline regions
	AvgInsolation        []float64            // Average daily insolation values
	RockHardness         []float64            // Per-region lithology hardness [0.25..1.0] (hard cratons/granite vs soft sedimentary basins)
	GlacialIceThickness  []float64            // Peak Pleistocene Ice Age ice-sheet thickness (for diagnostics & geomorphology)
	plateField           *sphericalPlateField // Analytical warped Voronoi plate field for resolution-invariant normals
	regPropOnce          sync.Once
	regPropFunc          func(int) RegProperty
}

func NewGeo(seed int64, cfg *GeoConfig) (*Geo, error) {
	if cfg == nil {
		cfg = NewGeoConfig()
	}
	result, err := spheremesh.MakeSphere(seed, cfg.NumPoints, cfg.Jitter)
	if err != nil {
		return nil, err
	}
	return &Geo{
		GeoConfig:            cfg,
		Calendar:             NewCalendar(),
		HourOfDay:            12.0,
		PlateIsOcean:         make(map[int]bool),
		BaseObject:           newBaseObject(seed, result),
		ResourceLocations:    NewResourceLocations(result.NumRegions),
		RegionToWindVec:      make([][2]float64, result.NumRegions),
		RegionToWindVecLocal: make([][2]float64, result.NumRegions),
		RegionToOceanVec:     make([][2]float64, result.NumRegions),
	}, nil
}

func (m *Geo) GenerateGeology() {
	if m.EarthTopoPath != "" {
		start := time.Now()
		demElevs, err := LoadEarthHeightmapImages(m.LatLon, m.EarthTopoPath, m.EarthBathyPath)
		if err != nil {
			log.Printf("WARNING: failed to load Earth DEM (%v), falling back to analytical Earth", err)
			demElevs = BuildEarthElevation(m.LatLon)
		} else {
			log.Println("Done Earth DEM elevation in ", time.Since(start).String())
		}
		m.GenerateFromElevation(demElevs)
		return
	}
	if m.UseEarth {
		start := time.Now()
		earthElevs := BuildEarthElevation(m.LatLon)
		log.Println("Done Earth elevation in ", time.Since(start).String())
		m.GenerateFromElevation(earthElevs)
		return
	}

	// Generate tectonic plates.
	start := time.Now()
	m.generatePlates()
	m.assignOceanPlates()
	log.Println("Done plates in ", time.Since(start).String())

	// Calculate elevation.
	start = time.Now()
	m.assignRegionElevation()
	log.Println("Done elevation in ", time.Since(start).String())

	m.generatePostElevation()
}

// GenerateFromElevation overrides the tectonic elevation field with a caller-provided
// per-region elevation slice and runs the full climate, hydrology, biome, ocean-current,
// and temperature pipeline. This is useful for validating climate physics on real
// planetary topographies (such as Earth) or importing custom heightmaps.
func (m *Geo) GenerateFromElevation(elevs []float64) {
	m.Elevation.SetValues(elevs)
	m.generatePostElevation()
}

func (m *Geo) generatePostElevation() {
	// Identify ocean and inland lake waterbodies before climate so lake/sea
	// evaporation scales accurately with waterbody fetch rather than treating
	// tiny inland basins as open oceans.
	start := time.Now()
	m.assignWaterbodies()
	log.Println("Done waterbodies in ", time.Since(start).String())

	// Calculate wind vectors.
	start = time.Now()
	m.assignWindVectors()
	log.Println("Done wind vectors in ", time.Since(start).String())

	// Solve wind-driven Stommel ocean currents, Sea Surface Temperatures (SST),
	// and inland marine temperature anomalies BEFORE rainfall, biomes, and cyclones
	// so warm/cold currents directly drive evaporation, coastal temperatures, and storms.
	start = time.Now()
	m.assignOceanCurrents3()
	log.Println("Done ocean currents & temperatures in ", time.Since(start).String())

	// Assign rainfall, moisture.
	start = time.Now()
	m.assignRainfallBasic()
	// m.assignRainfall(1, moistTransferIndirect, moistOrderWind)
	// m.assignFlux()
	log.Println("Done rainfall in ", time.Since(start).String())

	// Hydrology (based on regions)
	start = time.Now()
	m.assignHydrology()
	log.Println("Done hydrology in ", time.Since(start).String())

	// Note waterfalls.
	start = time.Now()
	m.assignWaterfalls()
	log.Println("Done waterfalls in ", time.Since(start).String())

	// Place resources
	start = time.Now()
	m.placeResources()
	log.Println("Done placing resources in ", time.Since(start).String())

	// Hydrology (based on triangles)
	start = time.Now()
	m.assignTriValues()
	log.Println("Done triangles in ", time.Since(start).String())

	// Identify continents / landmasses.
	start = time.Now()
	m.assignLandmasses()
	log.Println("Done identify landmasses in ", time.Since(start).String())

	// Update the biome regions.
	// This will be interesting to determine place names, impact on
	// pathfinding (navigating around difficult terrain), etc.
	start = time.Now()
	m.assignBiomeRegions()
	log.Println("Done biome regions in ", time.Since(start).String())

	// Average daily insolation. (currently with a set day of year)
	start = time.Now()
	m.AvgInsolation = m.GetAverageInsolation(90)
	log.Println("Done insolation in ", time.Since(start).String())

	// Compute climatological cloud cover, cloud-modulated sunlight, and initialize
	// the dynamic synoptic weather simulation (cyclones, storms, blizzards, droughts).
	start = time.Now()
	m.assignCloudCoverAndSunlight()
	m.initWeather()
	log.Println("Done weather in ", time.Since(start).String())

	// Compute resolution-invariant tectonic ley intensity field for optional fantasy/magic.
	start = time.Now()
	m.assignLeyLines()
	log.Println("Done ley lines in ", time.Since(start).String())
}

func (m *Geo) Tick() {
	// Advance the calendar and synoptic weather by one day.
	m.Calendar.Tick()
	if m.Weather != nil {
		m.Weather.DayOfYear = m.Calendar.GetDayOfYear()
		m.TickWeather(1)
	}
}

// GetCustomContour returns a countour by tracing the region borders determined
// by the function. The result is a list of sequential triangle center points.
// Each sequence represents a continous border around regions of the same type.
//
// The function returns true if the region borders should be traced / if
// the regions do not belong to the same group of regions.
func (m *Geo) GetCustomContour(f func(idxA, idxB int) bool) [][]int {
	var edges [][2]int
	seen := make(map[[2]int]bool)
	for i := 0; i < len(m.SphereMesh.Halfedges); i++ {
		idxA := m.SphereMesh.S_begin_r(i)
		idxB := m.SphereMesh.S_end_r(i)
		var vx [2]int
		if idxA > idxB {
			vx[0] = m.SphereMesh.S_outer_t(i)
			vx[1] = m.SphereMesh.S_inner_t(i)
		} else {
			vx[0] = m.SphereMesh.S_inner_t(i)
			vx[1] = m.SphereMesh.S_outer_t(i)
		}
		if seen[vx] {
			continue
		}
		seen[vx] = true
		if f(idxA, idxB) {
			edges = append(edges, vx)
		}
	}

	return various.MergeIndexSegments(edges)
}

// GetVectorSortOrder returns a list of regions sorted by their vector order.
// This allows us to sort regions "up wind" or "down wind", for example.
func (m *Geo) GetVectorSortOrder(vecs [][2]float64, reverse bool) ([]float64, []int) {
	orderedRegs := make([]int, m.SphereMesh.NumRegions) // sorted regions
	regSort := make([]float64, m.SphereMesh.NumRegions) // numeric sort order
	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		var lat, lon float64
		if math.Abs(vecs[r][1]) > 1e-12 {
			lat = m.LatLon[r][0] * vecs[r][1] / math.Abs(vecs[r][1])
		}
		if math.Abs(vecs[r][0]) > 1e-12 {
			lon = m.LatLon[r][1] * vecs[r][0] / math.Abs(vecs[r][0])
		}
		regSort[r] = lat + lon
		orderedRegs[r] = r
	}

	// Sort the indices in vector-order so we can ensure that we push the moisture
	// in their logical sequence across the globe.
	if reverse {
		sort.Slice(orderedRegs, func(a, b int) bool {
			return regSort[orderedRegs[a]] > regSort[orderedRegs[b]]
		})
	} else {
		sort.Slice(orderedRegs, func(a, b int) bool {
			return regSort[orderedRegs[a]] < regSort[orderedRegs[b]]
		})
	}
	return regSort, orderedRegs
}
