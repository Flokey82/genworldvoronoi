package geo

import (
	"math"

	"github.com/Flokey82/genbiome"
	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/go_gens/gameconstants"
)

// GetTempFalloffFromAltitude returns the temperature falloff at a given altitude in meters
// above sea level. (approx. 9.8 °C per 1000 m)
// NOTE: This is definitely not correct :)
// Source: https://www.quora.com/At-what-rate-does-temperature-drop-with-altitude
func GetTempFalloffFromAltitude(height float64) float64 {
	if height < 0 {
		return 0.0
	}
	return gameconstants.EarthElevationTemperatureFalloff * height
}

const (
	MinTemp          = genbiome.MinTemperatureC
	MaxTemp          = genbiome.MaxTemperatureC
	RangeTemp        = MaxTemp - MinTemp
	MaxPrecipitation = genbiome.MaxPrecipitationDM // 450cm
)

// GetMeanAnnualTemp returns the mean annual sea-level temperature (°C) at a given
// latitude using an Earth-calibrated cos^1.45(lat) energy-balance profile:
//   - Equator (0°):  ~+29.5°C
//   - 30°:           ~+21.0°C
//   - 45°:           ~+11.7°C (temperate forests & grasslands)
//   - 60°:           ~+0.9°C  (boreal taiga)
//   - 70°:           ~-6.1°C  (arctic tundra)
//   - Poles (90°):   ~-15.5°C (polar ice cap)
func GetMeanAnnualTemp(lat float64) float64 {
	cosLat := math.Cos(various.DegToRad(math.Abs(lat)))
	if cosLat < 0 {
		cosLat = 0
	}
	return math.Pow(cosLat, 1.45)*RangeTemp + MinTemp - 0.5
}

const MaxAltitudeFactor = gameconstants.EarthMaxElevation // How tall is the tallest mountain with an elevation of 1.0?

// GetRegTemperature returns the average yearly temperature (°C) of the given region
// at the surface, incorporating ocean-current / maritime temperature anomalies and
// altitude lapse cooling.
func (m *Geo) GetRegTemperature(r int) float64 {
	var anom float64
	if r >= 0 && r < len(m.TempAnomaly) {
		anom = m.TempAnomaly[r]
	}
	maxElev := m.Elevation.Max
	if maxElev <= 0 {
		maxElev = 1
	}
	return GetMeanAnnualTemp(m.LatLon[r][0]) + anom - GetTempFalloffFromAltitude(MaxAltitudeFactor*m.Elevation.Values[r]/maxElev)
}

// GetTriTemperature returns the average yearly temperature of the given triangle at the surface.
func (m *Geo) GetTriTemperature(t int, maxElev float64) float64 {
	// TODO: Fix maxElev caching!!!
	return GetMeanAnnualTemp(m.TriLatLon[t][0]) - GetTempFalloffFromAltitude(MaxAltitudeFactor*m.TriElevation[t]/maxElev)
}

func (m *Geo) initRegionAirTemperature() {
	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		m.AirTemperature[r] = m.GetRegTemperature(r)
	}
}

func (m *Geo) assignRegionAirTemperature() {
	m.AirTemperature = m.transportTemperatureField(m.AirTemperature, m.RegionToWindVecLocal, false)
}

func (m *Geo) initRegionWaterTemperature() {
	elevs := m.Elevation.GetValues()
	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		if elevs[r] <= 0 {
			m.OceanTemperature[r] = m.GetRegTemperature(r)
		}
	}
}

func (m *Geo) transportRegionWaterTemperature() {
	m.OceanTemperature = m.transportTemperatureField(m.OceanTemperature, m.RegionToOceanVec, true)
}

// transportTemperatureField diffuses and advects a temperature field along the
// given per-region vector field. If oceanOnly is true, only ocean regions
// (elevation <= 0) participate in diffusion and advection.
func (m *Geo) transportTemperatureField(src []float64, vecs [][2]float64, oceanOnly bool) []float64 {
	numRegions := m.SphereMesh.NumRegions
	elevs := m.Elevation.GetValues()
	cur := make([]float64, numRegions)

	// 1. Parallel spatial diffusion reading strictly from src (avoiding uninitialized reads).
	various.KickOffChunkWorkers(numRegions, func(start, end int) {
		outregs := make([]int, 0, 8)
		for r := start; r < end; r++ {
			if oceanOnly && elevs[r] > 0 {
				cur[r] = 0.5
				continue
			}
			baseTemp := src[r]
			neighborSum := baseTemp
			neighborCount := 1
			for _, nr := range m.SphereMesh.R_circulate_r(outregs, r) {
				if oceanOnly && elevs[nr] > 0 {
					continue
				}
				neighborSum += src[nr]
				neighborCount++
			}
			cur[r] = 0.75*baseTemp + 0.25*(neighborSum/float64(neighborCount))
		}
	})

	// 2. Precompute upwind (prevReg) and downwind (nextReg) neighbors once in parallel.
	prevReg := make([]int, numRegions)
	nextReg := make([]int, numRegions)
	various.KickOffChunkWorkers(numRegions, func(start, end int) {
		outregs := make([]int, 0, 8)
		for r := start; r < end; r++ {
			if oceanOnly && elevs[r] > 0 {
				prevReg[r] = r
				nextReg[r] = r
				continue
			}
			prevReg[r] = m.getPreviousNeighbor(outregs, r, vecs[r])
			nextReg[r] = m.GetClosestNeighbor(outregs, r, vecs[r])
		}
	})

	const (
		transferIn  = 0.001
		transferOut = 1.0 - transferIn
		numSteps    = 5
	)

	movedTemp := make([]float64, numRegions)
	movedCount := make([]int, numRegions)
	next := make([]float64, numRegions)

	for step := 0; step < numSteps; step++ {
		for r, nt := range cur {
			movedTemp[r] += nt
			movedCount[r]++

			pr := prevReg[r]
			if !oceanOnly || elevs[pr] <= 0 {
				movedTemp[r] += cur[pr]
				movedCount[r]++
			}

			nr := nextReg[r]
			if nr == r || (oceanOnly && elevs[nr] > 0) {
				continue
			}
			movedTemp[nr] += transferOut*cur[r] + transferIn*nt
			movedCount[nr]++
		}

		for r, mc := range movedCount {
			if mc > 0 {
				next[r] = movedTemp[r] / float64(mc)
				movedTemp[r] = 0
				movedCount[r] = 0
			} else {
				next[r] = cur[r]
			}
		}
		cur, next = next, cur
	}
	return cur
}
