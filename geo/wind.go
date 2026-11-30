package geo

import (
	"math"

	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/go_gens/vectors"
)

// getGlobalWindVector returns a smooth 3-cell planetary wind vector (u=east, v=north)
// for the given latitude (and longitude for gentle Rossby-wave undulation) modeled
// on Earth's Hadley (trade winds), Ferrel (westerlies), and Polar cells without
// sharp 180-degree discontinuities at +/-30° or +/-60°.
func getGlobalWindVector(lat float64) [2]float64 {
	return getGlobalWindVectorAt(lat, 0)
}

func getGlobalWindVectorAt(lat, lon float64) [2]float64 {
	// Gentle planetary Rossby-wave shift (+/-4.5°) breaks up ruler-straight
	// latitude bands across continents while staying continuous across +/-180°.
	lonRad := various.DegToRad(lon)
	latShift := 4.5 * math.Sin(3.0*lonRad) * math.Cos(various.DegToRad(lat))
	effLat := lat + latShift
	if effLat > 89.9 {
		effLat = 89.9
	} else if effLat < -89.9 {
		effLat = -89.9
	}

	absLat := math.Abs(effLat)
	// Zonal wind u (positive = eastward / westerlies, negative = westward / easterlies).
	var u float64
	switch {
	case absLat <= 30.0:
		// Trade winds (0°..30°): steady easterlies peaking in the tropics and tapering smoothly to 0 at 30°.
		u = -math.Cos((absLat / 30.0) * (math.Pi / 2.0))
	case absLat <= 60.0:
		// Prevailing westerlies (30°..60°): peak at 45°, smooth 0 at 30° and 60°.
		u = math.Sin(((absLat - 30.0) / 30.0) * math.Pi)
	default:
		// Polar easterlies (60°..90°): peak at 75°, smooth 0 at 60° and 90°.
		u = -0.75 * math.Sin(((absLat - 60.0) / 30.0) * math.Pi)
	}

	// Meridional wind v (positive = northward, negative = southward).
	// -sin(pi * lat / 30°) is equatorward in Hadley (0..30), poleward in Ferrel (30..60),
	// equatorward in Polar (60..90), and symmetric across hemispheres.
	v := -0.45 * math.Sin(math.Pi*effLat/30.0)

	// Keep a gentle cellular circulation component near +/-30° and +/-60° so wind
	// never collapses to an exact zero ring across the globe.
	if math.Abs(absLat-30.0) < 8.0 {
		t := 1.0 - math.Abs(absLat-30.0)/8.0
		// Subtropical gyre drift: weak westward/poleward curl varying with longitude.
		u += -0.18 * t * math.Cos(2.0*lonRad)
		v += 0.15 * t * math.Sin(2.0*lonRad)
	}

	return [2]float64{u, v}
}

const (
	localWindModeTemperature = iota
	localWindModeAltitude
	localWindModeMixed
)

// assignWindVectors constructs faux global wind cells reminiscent of a simplified earth model.
// NOTE: This function includes an experimental part that calculates local winds that are influenced
// by the topography / elevation changes. Please note that the code for local winds is incomplete.
func (m *Geo) assignWindVectors() {
	// Based on latitude of each region, we calculate the wind vector.
	regWindVec := make([][2]float64, m.NumRegions)
	chunkProcessorWind := func(start, end int) {
		for r := start; r < end; r++ {
			regWindVec[r] = getGlobalWindVectorAt(m.LatLon[r][0], m.LatLon[r][1])
		}
	}

	useGoRoutines := true
	if useGoRoutines {
		// Use goroutines to calculate wind vectors.
		various.KickOffChunkWorkers(m.NumRegions, chunkProcessorWind)
	} else {
		// Use single threaded calculation of wind vectors.
		chunkProcessorWind(0, m.NumRegions)
	}

	// Select the mode for calculating local wind vectors.
	calcMode := localWindModeMixed

	// Get the chunk processing function for the local wind vectors.
	var chunkProcessor func(start, end int)

	// Local wind vectors.
	regWindVecLocal := make([][2]float64, m.NumRegions)

	// NOTE: This is currently overridden by the altitude changes below.
	maxElev := m.Elevation.Max
	elevs := m.Elevation.GetValues()
	switch calcMode {
	case localWindModeTemperature:
		// Add local wind vectors based on local temperature gradients.
		//
		// NOTE: You won't be happy about the results of the temp gradient anyway
		// since everything becomes quite "patchy".
		//
		// In plain English: This is garbage code :(
		// I suspect that the wind is deflected too much by minimal temperature changes
		// and I am too lazy to really look into it.

		// Determine all sea regions.
		var seaRegs []int
		for r := 0; r < m.SphereMesh.NumRegions; r++ {
			if elevs[r] <= 0 {
				seaRegs = append(seaRegs, r)
			}
		}

		chunkProcessor = func(start, end int) {
			outRegs := make([]int, 0, 8)
			regDistanceSea := m.AssignDistanceField(seaRegs, make(map[int]bool))
			for r := start; r < end; r++ {
				regVec := regWindVec[r]
				lat := m.LatLon[r][0]
				lon := m.LatLon[r][1]
				tempReg := GetMeanAnnualTemp(lat) - GetTempFalloffFromAltitude(MaxAltitudeFactor*elevs[r]/maxElev)
				if elevs[r] < 0 {
					// TODO: Use actual distance from ocean to calculate temperature falloff.
					tempReg -= 1 / (regDistanceSea[r] + 1)
				}
				// Get temperature for r.
				v := vectors.Normalize(vectors.Vec2{
					X: regVec[0],
					Y: regVec[1],
				})
				for _, nb := range m.SphereMesh.R_circulate_r(outRegs, r) {
					nbLat := m.LatLon[nb][0]
					nbLon := m.LatLon[nb][1]
					tempNb := GetMeanAnnualTemp(nbLat) - GetTempFalloffFromAltitude(MaxAltitudeFactor*elevs[nb]/maxElev)
					if elevs[nb] < 0 {
						// TODO: Use actual distance from ocean to calculate temperature falloff.
						tempNb -= 1 / (regDistanceSea[nb] + 1)
					}
					ve := various.CalcVecFromLatLong(lat, lon, nbLat, nbLon)
					v = v.Add(vectors.Normalize(vectors.NewVec2(ve[0], ve[1])).Mul(tempNb - tempReg))
				}
				v = vectors.Normalize(v)
				regWindVecLocal[r] = [2]float64{v.X, v.Y}
			}
		}
	case localWindModeAltitude:
		// Add wind deflection based on altitude changes.
		chunkProcessor = func(start, end int) {
			outRegs := make([]int, 0, 8)
			for r := start; r < end; r++ {
				// Get the wind vector for r.
				regVec := regWindVec[r]
				// Get XYZ Position of r.
				regXYZ := various.ConvToVec3(m.XYZ[r*3 : r*3+3])
				// Get polar coordinates.
				regLat := m.LatLon[r][0]
				regLon := m.LatLon[r][1]
				h := elevs[r]
				if h < 0 {
					h = 0
				}
				// Add wind vector to neighbor lat/lon to get the "wind vector lat long" or something like that..
				// rLatWind := regLat + regWindVec[r][1]
				// rLonWind := regLon + regWindVec[r][0]
				// Not sure if this is correct... Adding a 2d vector to a lat/lon breaks my brain.
				// TODO: Fix this once and for all.
				rLatWind, rLonWind := various.AddVecToLatLong(regLat, regLon, regWindVec[r])
				rwXYZ := various.ConvToVec3(various.LatLonToCartesian(rLatWind, rLonWind)).Normalize()
				v := vectors.Normalize(vectors.Vec2{
					X: regVec[0],
					Y: regVec[1],
				}) // v.Mul(h / maxElev)
				vw := various.CalcVecFromLatLong(regLat, regLon, rLatWind, rLonWind)
				v0 := vectors.Normalize(vectors.Vec2{
					X: vw[0],
					Y: vw[1],
				})

				// Calculate Vector between r and wind_r.
				vb := vectors.Sub3(rwXYZ, regXYZ).Normalize()

				for _, nbReg := range m.SphereMesh.R_circulate_r(outRegs, r) {
					// if is_sea[neighbor_r] {
					//	continue
					// }
					// Calculate dot product of wind vector to vector r -> neighbor_r.
					// Get XYZ Position of r_neighbor.
					rnXYZ := various.ConvToVec3(m.XYZ[nbReg*3 : nbReg*3+3])

					// Calculate Vector between r and neighbor_r.
					va := vectors.Sub3(rnXYZ, regXYZ).Normalize()

					// Calculate dot product between va and vb.
					// This will give us how much the current region lies within the wind direction of the
					// current neighbor.
					// See: https://www.scratchapixel.com/lessons/3d-basic-rendering/introduction-to-shading/shading-normals
					dotV := vectors.Dot3(va, vb)
					hnb := elevs[nbReg]
					if hnb < 0 {
						hnb = 0
					}
					if dotV > 0 {
						nbLat := m.LatLon[nbReg][0]
						nbLon := m.LatLon[nbReg][1]
						ve := various.CalcVecFromLatLong(regLat, regLon, nbLat, nbLon)
						vx := vectors.Normalize(v0.Sub(vectors.Normalize(vectors.Vec2{
							X: ve[0],
							Y: ve[1],
						})))
						// The higher the dot product (the more direct the neighbor is in wind direction), the higher
						// the influence of an elevation change. So a steep mountain ahead will slow the wind down.
						// If a steep mountain is to the left, the wind vector will be pushed to the right.
						deltaElev := hnb - h // Positive if neighbor is higher.
						v = v.Add(vx.Mul(dotV * (deltaElev) / maxElev))
					}
				}
				v = vectors.Normalize(v)
				regWindVecLocal[r] = [2]float64{v.X, v.Y}
			}
		}
	case localWindModeMixed:
		// Adapted from:
		// https://github.com/FreezeDriedMangos/realistic-planet-generation-and-simulation/blob/main/src/Generate_Weather.js
		WATER_LEVEL := 0.0
		TEMPERATURE_INFLUENCE_FACTOR := 0.12
		ELEVATION_CHANGE_FACTOR := 0.6
		isInit := false

		chunkProcessor = func(start, end int) {
			outRegs := make([]int, 0, 8)
			for r := start; r < end; r++ {
				windDir := regWindVec[r]
				// slowdown/speedup according to elevation change
				blowsPastReg := m.GetClosestNeighbor(outRegs, r, windDir)

				// Elevation change is negative if the current region is higher than the region the wind blows past.
				// This will result in wind slowing down if it blows towards a mountain and to speed up if it blows
				// towards a valley.
				elevationChange := math.Max(elevs[blowsPastReg], WATER_LEVEL) - math.Max(elevs[r], WATER_LEVEL)
				windSpeed := (1 - (2*elevationChange)*ELEVATION_CHANGE_FACTOR)
				windSpeed = math.Max(0.1, windSpeed)
				// map.r_wind[r] = 5*(1-(terrain.depthMap[i][j]-terrain.depthMap[k][l])/1000);
				// my windspeed: [0, 3]
				if isInit {
					regWindVecLocal[r] = various.SetMagnitude2(windDir, windSpeed)
					continue
				}

				var acc [2]float64
				rTemp := m.GetRegTemperature(r)
				for _, nr := range m.SphereMesh.R_circulate_r(outRegs, r) {
					// Gently deflect wind toward warmer neighbors (thermal lows / valleys),
					// scaled proportionally to actual temperature difference rather than
					// forcing a fixed magnitude over flat oceans.
					diff := m.GetRegTemperature(nr) - rTemp
					vec := various.Scale2(m.DirVecFromToRegs(r, nr), diff*0.03)
					acc = various.Add2(vec, acc)
				}
				if accLen := various.Len2(acc); accLen > TEMPERATURE_INFLUENCE_FACTOR {
					acc = various.SetMagnitude2(acc, TEMPERATURE_INFLUENCE_FACTOR)
				}
				windDir = various.Add2(windDir, acc)

				// Scale the wind vector to the wind speed.
				regWindVecLocal[r] = various.SetMagnitude2(windDir, windSpeed)
			}
		}
	}

	if useGoRoutines {
		// Split the work into chunks and process them in parallel.
		various.KickOffChunkWorkers(m.SphereMesh.NumRegions, chunkProcessor)
	} else {
		chunkProcessor(0, m.SphereMesh.NumRegions)
	}

	// Average wind vectors using neighbor vectors.
	interpolationSteps := 0
	m.RegionToWindVec = m.interpolateWindVecs(regWindVec, interpolationSteps)

	interpolationStepsLocal := 4
	m.RegionToWindVecLocal = m.interpolateWindVecs(regWindVecLocal, interpolationStepsLocal)
}

// interpolateWindVecs interpolates the given wind vectors at their respective regions by
// mixing them with the wind vectors of their neighbor regions.
func (m *Geo) interpolateWindVecs(in [][2]float64, steps int) [][2]float64 {
	// Average wind vectors using neighbor vectors.
	outRegs := make([]int, 0, 8)
	for i := 0; i < steps; i++ {
		regWindVecInterpolated := make([][2]float64, m.SphereMesh.NumRegions)
		for r := range regWindVecInterpolated {
			// Copy the original wind vector.
			resVec := in[r]

			// Add the wind vectors of the neighbor regions.
			var count int
			for _, nbReg := range m.SphereMesh.R_circulate_r(outRegs, r) {
				resVec[0] += in[nbReg][0]
				resVec[1] += in[nbReg][1]
				count++
			}
			resVec[0] /= float64(count + 1)
			resVec[1] /= float64(count + 1)
			regWindVecInterpolated[r] = resVec
		}
		in = regWindVecInterpolated
	}
	return in
}

func (m *Geo) GetWindSortOrder() ([]float64, []int) {
	// TODO: Add bool parameter to switch between local winds and global winds.
	return m.GetVectorSortOrder(m.RegionToWindVecLocal, false)
}
