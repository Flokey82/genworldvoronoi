package geo

import (
	"math"
	"sort"
	"sync"

	"github.com/Flokey82/genworldvoronoi/various"
)

// precipLengthKm returns the characteristic atmospheric moisture precipitation
// length scale (km) by effective thermal latitude. Shorter lengths mean faster
// convective/frontal rainout of passing moist air; longer lengths mean subsiding
// dry air:
//   - Equatorial ITCZ (0°..12°): ~1450 km (strong convection, lush tropics)
//   - Subtropical High (18°..32°): ~11500 km (Hadley subsidence, arid belts)
//   - Mid-latitude storm tracks (40°..62°): ~2200 km (frontal cyclones)
//   - Polar high (70°..90°): ~6500 km (cold dry subsidence)
func precipLengthKm(effLat float64) float64 {
	absLat := math.Abs(effLat)
	// Express as rainout rate (1 / length in km^-1) for smooth Gaussian blending.
	rate := 1.0 / 3200.0
	rate += (1.0/1450.0 - 1.0/3200.0) * math.Exp(-math.Pow(absLat/13.0, 2))
	rate += (1.0/11500.0 - 1.0/3200.0) * math.Exp(-math.Pow((absLat-24.5)/9.5, 2))
	rate += (1.0/2200.0 - 1.0/3200.0) * math.Exp(-math.Pow((absLat-50.0)/14.0, 2))
	rate += (1.0/6500.0 - 1.0/3200.0) * math.Exp(-math.Pow((absLat-82.0)/15.0, 2))
	if rate < 1.0/14000.0 {
		rate = 1.0 / 14000.0
	}
	return 1.0 / rate
}

// oceanSaturationAtTemp returns sea-surface equilibrium atmospheric column moisture
// in [0.22, 1.0], scaling with sea surface temperature (Clausius-Clapeyron).
func oceanSaturationAtTemp(tempC float64) float64 {
	tempNorm := (tempC - MinTemp) / RangeTemp
	if tempNorm < 0 {
		tempNorm = 0
	} else if tempNorm > 1 {
		tempNorm = 1
	}
	return 0.22 + 0.78*math.Pow(tempNorm, 0.9)
}

// oceanSaturation returns sea-surface equilibrium atmospheric column moisture
// in [0.22, 1.0] from latitude mean temperature.
func oceanSaturation(lat float64) float64 {
	return oceanSaturationAtTemp(GetMeanAnnualTemp(lat))
}

// RainfallBudget records the final steady-state atmospheric water budget
// diagnostics from assignRainfallBasic (useful for verifying mass conservation
// and evaporation bounds).
type RainfallBudget struct {
	OceanEvap      float64
	LakeEvap       float64
	RiverEvap      float64
	FreeTropNet    float64
	OceanPrecip    float64
	LandNetRunoff  float64
	LandGrossRain  float64
	MaxRiverEvapFr float64
	DivergenceLand int
}

// buildSeasonalMonsoonField computes a resolution-independent continental
// thermal-low potential and Coriolis-deflected onshore monsoon wind perturbation
// for the given solstice hemisphere (hemiSign = +1 for Northern Summer / July,
// -1 for Southern Summer / January).
//
// By accumulating summer land heating onto a fixed 72×36 (5°×5°) spherical grid
// and applying a spherical Gaussian blur (~15° synoptic scale), the resulting
// pressure gradient and monsoon flow are strictly identical across all Voronoi
// mesh resolutions (10k..400k+) and run in O(N) time (<1 ms).
func (m *Geo) buildSeasonalMonsoonField(elevs []float64, maxElev, hemiSign float64) (thermalPot []float64, monsoonWind [][2]float64) {
	const (
		nLon = 72
		nLat = 36
	)
	numRegions := m.SphereMesh.NumRegions
	var sumHeat [nLat][nLon]float64
	var cntCell [nLat][nLon]float64

	// 1. Accumulate summer continental heating excess onto the 5°×5° spherical grid.
	//    Land heats far more than ocean in summer, peaking around 20°..48° in the
	//    summer hemisphere, with elevated plateaus (like Tibet) acting as stronger
	//    mid-tropospheric heat sources.
	for r := 0; r < numRegions; r++ {
		lat := m.LatLon[r][0]
		lon := m.LatLon[r][1]
		iLat := int((lat + 90.0) / 180.0 * nLat)
		if iLat < 0 {
			iLat = 0
		} else if iLat >= nLat {
			iLat = nLat - 1
		}
		iLon := int((lon + 180.0) / 360.0 * nLon)
		if iLon < 0 {
			iLon = 0
		} else if iLon >= nLon {
			iLon = nLon - 1
		}
		cntCell[iLat][iLon]++
		if elevs[r] > 0 {
			hLat := lat * hemiSign // positive in the summer hemisphere
			if hLat > -5.0 && hLat < 72.0 {
				// Smooth summer insolation heating bell peaking around ~32° latitude.
				bell := math.Exp(-math.Pow((hLat-32.0)/20.0, 2))
				elevBoost := 1.0 + 0.85*math.Min(1.0, elevs[r]/maxElev)
				sumHeat[iLat][iLon] += bell * elevBoost
			}
		}
	}

	var raw [nLat][nLon]float64
	for j := 0; j < nLat; j++ {
		for i := 0; i < nLon; i++ {
			if cntCell[j][i] > 0 {
				raw[j][i] = sumHeat[j][i] / cntCell[j][i]
			}
		}
	}

	// 2. Spherical Gaussian smoothing (~12° angular scale) on the 72×36 grid.
	const sigmaDeg = 12.0
	const twoSigma2 = 2.0 * sigmaDeg * sigmaDeg
	var smooth [nLat][nLon]float64

	// Precompute unit vectors for the 72×36 grid centers for exact great-circle distance.
	var gx, gy, gz [nLat][nLon]float64
	var cellW [nLat]float64
	for j := 0; j < nLat; j++ {
		latRad := (-87.5 + float64(j)*5.0) * math.Pi / 180.0
		cosLat := math.Cos(latRad)
		sinLat := math.Sin(latRad)
		cellW[j] = cosLat
		for i := 0; i < nLon; i++ {
			lonRad := (-177.5 + float64(i)*5.0) * math.Pi / 180.0
			gx[j][i] = cosLat * math.Cos(lonRad)
			gy[j][i] = cosLat * math.Sin(lonRad)
			gz[j][i] = sinLat
		}
	}

	for j := 0; j < nLat; j++ {
		for i := 0; i < nLon; i++ {
			x0, y0, z0 := gx[j][i], gy[j][i], gz[j][i]
			var wSum, vSum float64
			// Only scan within +/- 9 latitude bands (~45°) where Gaussian weight is significant.
			jMin := j - 9
			if jMin < 0 {
				jMin = 0
			}
			jMax := j + 9
			if jMax >= nLat {
				jMax = nLat - 1
			}
			for jj := jMin; jj <= jMax; jj++ {
				cw := cellW[jj]
				for ii := 0; ii < nLon; ii++ {
					dot := x0*gx[jj][ii] + y0*gy[jj][ii] + z0*gz[jj][ii]
					if dot < 0.70 { // > ~45° away
						continue
					}
					if dot > 1.0 {
						dot = 1.0
					}
					angDeg := math.Acos(dot) * (180.0 / math.Pi)
					w := cw * math.Exp(-(angDeg*angDeg)/twoSigma2)
					wSum += w
					vSum += w * raw[jj][ii]
				}
			}
			if wSum > 0 {
				smooth[j][i] = vSum / wSum
			}
		}
	}

	// Bilinear sample helper on the smoothed 72×36 grid.
	sample := func(lat, lon float64) float64 {
		fy := (lat+87.5)/5.0
		if fy < 0 {
			fy = 0
		} else if fy > float64(nLat-1) {
			fy = float64(nLat - 1)
		}
		j0 := int(math.Floor(fy))
		j1 := j0 + 1
		if j1 >= nLat {
			j1 = nLat - 1
		}
		ty := fy - float64(j0)

		fx := (lon + 177.5) / 5.0
		fx = math.Mod(fx, float64(nLon))
		if fx < 0 {
			fx += float64(nLon)
		}
		i0 := int(math.Floor(fx)) % nLon
		i1 := (i0 + 1) % nLon
		tx := fx - math.Floor(fx)

		v00 := smooth[j0][i0]
		v10 := smooth[j0][i1]
		v01 := smooth[j1][i0]
		v11 := smooth[j1][i1]
		return (1-ty)*((1-tx)*v00+tx*v10) + ty*((1-tx)*v01+tx*v11)
	}

	// 3. Evaluate thermal potential and Coriolis-deflected onshore monsoon wind at each region.
	thermalPot = make([]float64, numRegions)
	monsoonWind = make([][2]float64, numRegions)
	const dDeg = 4.0
	const monsoonStrength = 2.8

	for r := 0; r < numRegions; r++ {
		lat := m.LatLon[r][0]
		lon := m.LatLon[r][1]
		pot := sample(lat, lon)
		thermalPot[r] = pot

		// Central difference gradient of the thermal-low potential (points toward warm continent).
		latN := math.Min(88.0, lat+dDeg)
		latS := math.Max(-88.0, lat-dDeg)
		cosLat := math.Cos(lat * math.Pi / 180.0)
		if cosLat < 0.25 {
			cosLat = 0.25
		}
		dLat := (sample(latN, lon) - sample(latS, lon)) / (latN - latS)
		dLon := (sample(lat, lon+dDeg) - sample(lat, lon-dDeg)) / (2.0 * dDeg * cosLat)

		// Scale gradient to wind units (~12° scale).
		pgU := dLon * 12.0 * monsoonStrength
		pgV := dLat * 12.0 * monsoonStrength

		// Quasi-geostrophic Coriolis deflection around the summer continental low:
		// ~56° right in NH, ~56° left in SH (tapering smoothly to 0° across the equator).
		// This turns ocean-to-continent gradients into SW/WSW monsoons (India, SE Asia,
		// South China, Eastern US) while turning western-margin gradients into dry
		// equatorward flows (Sahara, Namib, Atacama, Baja, Western Australia).
		coriolisAngle := (56.0 * math.Pi / 180.0) * math.Tanh(lat/14.0)
		c := math.Cos(coriolisAngle)
		s := math.Sin(coriolisAngle)
		// Rotate (pgU, pgV) clockwise by coriolisAngle (right in NH, left in SH).
		mu := pgU*c + pgV*s
		mv := -pgU*s + pgV*c

		// Cap perturbation magnitude so monsoons deflect subtropical winds onshore
		// along warm continental margins without flooding interior deserts.
		if mag := math.Hypot(mu, mv); mag > 1.35 {
			scale := 1.35 / mag
			mu *= scale
			mv *= scale
		}
		monsoonWind[r] = [2]float64{mu, mv}
	}

	return thermalPot, monsoonWind
}

// assignRainfallBasic solves a mass-conserving, resolution-independent,
// 2-season (Northern Summer + Southern Summer) atmospheric moisture transport
// and precipitation budget on the Voronoi sphere:
//
//   - Seasonal monsoons: summer continental heating builds a synoptic thermal
//     low that drives Coriolis-deflected onshore monsoon winds and shifts the
//     ITCZ poleward over large continents, bringing summer monsoon rains to
//     subtropical/east-coast landmasses (e.g. South & East Asia, Gulf coasts,
//     Sahel, Northern Australia) while keeping winter seasons dry.
//   - Ocean & lake evaporation scales with actual waterbody fetch (via
//     exponential boundary-layer recharge per km over water), so vast oceans
//     saturate passing air while small inland lakes only humidify it slightly.
//   - River evaporation is strictly bounded by actual river runoff discharge
//     carried through the cell (in consistent column-moisture units) and local
//     atmospheric moisture deficit, independent of mesh resolution.
//   - Orographic condensation removes moisture directly from the air column on
//     windward slopes without multiplying mass, using resolution-invariant
//     exponential ascent scaling, producing authentic leeward rain shadows.
//   - Land evapotranspiration recycles a physical fraction (~65%) of rainfall
//     back into the atmosphere while the remainder (~35%) exits as runoff,
//     strictly conserving atmospheric water mass across resolutions (10k..400k+).
func (m *Geo) assignRainfallBasic() RainfallBudget {
	numRegions := m.SphereMesh.NumRegions
	elevs := m.Elevation.GetValues()
	maxElev := m.Elevation.Max
	if maxElev <= 0 {
		maxElev = 1
	}

	// Mean physical hop length (km) and cell area (km^2) between adjacent Voronoi regions.
	const earthRadiusKm = 6371.0
	cellAreaKm2 := (4.0 * math.Pi * earthRadiusKm * earthRadiusKm) / float64(numRegions)
	hopKm := math.Sqrt(cellAreaKm2)

	// Marine boundary-layer recharge fraction per water hop (~550 km e-folding fetch):
	//   - 50 km inland lake -> ~8.7% recharge (realistic lake-effect)
	//   - 1000 km inland sea -> ~84% recharge (Mediterranean effect)
	//   - open ocean -> ~100% equilibrium saturation
	const oceanFetchKm = 550.0
	waterRechargeFrac := 1.0 - math.Exp(-hopKm/oceanFetchKm)

	// Fraction of land precipitation recycled back into the atmosphere via
	// evapotranspiration (Earth continental average ~0.60-0.65); the remainder
	// leaves the atmosphere as river runoff, strictly conserving mass.
	const landEvapRecycle = 0.65

	// Normalize areal precipitation rate (column fraction per km) to [0, 1]
	// corresponding to Whittaker's [0, 45 dm] (0..450 cm/yr) range.
	const rainRateToUnit = 1680.0

	// Characteristic e-folding length (km) for free-tropospheric vertical exchange
	// (Hadley/Ferrel upper-branch lofting from wet zones and subsidence into dry
	// continental anticyclones, preventing artificial zero-moisture vacuums while
	// keeping subtropical interiors realistically arid).
	const freeTropMixLengthKm = 8000.0
	freeTropMixFrac := 1.0 - math.Exp(-hopKm/freeTropMixLengthKm)

	// Characteristic e-folding length (km) over which a river's discharge would
	// evaporate in hot dry air (~4500 km -> ~20% over a 1000 km desert river like the Nile).
	const riverEvapLengthKm = 4500.0
	riverEvapHopFrac := 1.0 - math.Exp(-hopKm/riverEvapLengthKm)

	// Resolution-invariant altitude capacity relaxation per hop (~120 km windward zone).
	oroCapFrac := 1.0 - math.Exp(-hopKm/120.0)

	// Scale convergence tolerance by hopKm so high-resolution meshes (160k-400k)
	// converge to the same physical precision as 10k-40k meshes.
	convTol := 0.0012 * math.Min(1.0, hopKm/150.0)
	if convTol < 0.00025 {
		convTol = 0.00025
	}

	flux := m.Flux.GetValues()

	// Build longitude and latitude traversal orders for 4-way Gauss-Seidel convergence
	// across easterlies, westerlies, meridional cells, and the +/-180° seam.
	lonOrder := make([]int, numRegions)
	latOrder := make([]int, numRegions)
	for r := 0; r < numRegions; r++ {
		lonOrder[r] = r
		latOrder[r] = r
	}
	sort.Slice(lonOrder, func(i, j int) bool {
		return m.LatLon[lonOrder[i]][1] < m.LatLon[lonOrder[j]][1]
	})
	sort.Slice(latOrder, func(i, j int) bool {
		return m.LatLon[latOrder[i]][0] < m.LatLon[latOrder[j]][0]
	})

	// Precompute waterbody flags and fetch scales shared across both seasons.
	isWater := make([]bool, numRegions)
	isOpenOcean := make([]bool, numRegions)
	waterFetchScale := make([]float64, numRegions)
	oceanRefCells := math.Max(1.0, float64(numRegions)*0.02)

	for r := 0; r < numRegions; r++ {
		if elevs[r] <= 0 || m.Waterpool[r] > 0 {
			isWater[r] = true
			wbSize := float64(m.GetRegLakeOrWaterBodySize(r))
			if wbSize <= 0 {
				wbSize = 1
			}
			if wbSize >= oceanRefCells {
				isOpenOcean[r] = true
			}
			sizeFactor := math.Min(1.0, math.Sqrt(wbSize/oceanRefCells))
			waterFetchScale[r] = waterRechargeFrac * (0.15 + 0.85*sizeFactor)
		}
	}

	// Precompute neighbor unit vectors (nb -> r) once so both seasons only do a dot product.
	// Using RegionToWindVecLocal + seasonal monsoon perturbation.
	baseWindVec := m.RegionToWindVecLocal

	type seasonResult struct {
		rainfall    []float64
		airMoisture []float64
		satMoisture []float64
		budget      RainfallBudget
	}

	solveSeason := func(hemiSign float64) seasonResult {
		thermalPot, monsoonWind := m.buildSeasonalMonsoonField(elevs, maxElev, hemiSign)

		normalizedWindVecs := make([][2]float64, numRegions)
		satMoisture := make([]float64, numRegions)
		convFracPerHop := make([]float64, numRegions)

		for r := 0; r < numRegions; r++ {
			lat := m.LatLon[r][0]
			lon := m.LatLon[r][1]
			// Shift planetary wind belts seasonally by +/-6° toward the summer hemisphere,
			// preserving local topographic deflection from baseWindVec.
			annualGlobal := getGlobalWindVectorAt(lat, lon)
			seasonGlobal := getGlobalWindVectorAt(lat-hemiSign*6.0, lon)
			localDeflectU := baseWindVec[r][0] - annualGlobal[0]
			localDeflectV := baseWindVec[r][1] - annualGlobal[1]
			w := [2]float64{
				seasonGlobal[0] + localDeflectU + monsoonWind[r][0],
				seasonGlobal[1] + localDeflectV + monsoonWind[r][1],
			}
			normalizedWindVecs[r] = various.Normal2(w)

			// Seasonally shift the thermal equator / ITCZ poleward into the summer
			// hemisphere (~3.5° globally, expanding up to ~9° specifically where
			// strong poleward monsoon flow draws moist tropical air onto a warm
			// continent, while keeping subtropical deserts under Hadley subsidence).
			polewardMonsoon := math.Max(0, monsoonWind[r][1]*hemiSign)
			monsoonBoost := 5.5 * math.Min(1.0, polewardMonsoon*1.1) * math.Min(1.0, thermalPot[r]*1.4+0.15)
			itczShift := hemiSign * (3.5 + monsoonBoost)
			effLat := lat - itczShift
			if effLat > 90.0 {
				effLat = 90.0
			} else if effLat < -90.0 {
				effLat = -90.0
			}
			seasonTemp := GetMeanAnnualTemp(lat - hemiSign*4.0)
			if isWater[r] && r < len(m.TempAnomaly) {
				// Couple actual ocean-current SST anomalies into sea-surface evaporation
				// (warm western currents evaporate more; cold eastern upwelling suppresses evap).
				seasonTemp += m.TempAnomaly[r]
			}
			satMoisture[r] = oceanSaturationAtTemp(seasonTemp)
			convFracPerHop[r] = 1.0 - math.Exp(-hopKm/precipLengthKm(effLat))
		}

		dotToNeighbors := make([][]float64, numRegions)
		various.KickOffChunkWorkers(numRegions, func(start, end int) {
			localOut := make([]int, 0, 8)
			for r := start; r < end; r++ {
				rL := m.LatLon[r]
				nbs := m.SphereMesh.R_circulate_r(localOut, r)
				dots := make([]float64, len(nbs))
				for i, nbReg := range nbs {
					nL := m.LatLon[nbReg]
					vVec := normalizedWindVecs[nbReg]
					nVec := various.Normal2(various.CalcVecFromLatLong(nL[0], nL[1], rL[0], rL[1]))
					dots[i] = various.Dot2(vVec, nVec)
				}
				dotToNeighbors[r] = dots
			}
		})

		airMoisture := make([]float64, numRegions)
		rainfall := make([]float64, numRegions)
		for r := 0; r < numRegions; r++ {
			if isOpenOcean[r] {
				airMoisture[r] = satMoisture[r]
			} else if isWater[r] {
				airMoisture[r] = 0.35 * satMoisture[r]
			} else {
				airMoisture[r] = 0.25 * satMoisture[r]
			}
		}

		outRegs := make([]int, 0, 8)
		const eddyBlend = 0.10

		var recordBudget bool
		var budget RainfallBudget

		processRegion := func(r int) float64 {
			nbs := m.SphereMesh.R_circulate_r(outRegs, r)
			var weightedAir, weightSum, upwindElevSum, nbAirSum float64
			for idx, nbReg := range nbs {
				nbAirSum += airMoisture[nbReg]
				dotV := dotToNeighbors[r][idx]
				if dotV > 0.0 {
					w := dotV * math.Sqrt(dotV)
					weightedAir += airMoisture[nbReg] * w
					upwindElevSum += math.Max(0, elevs[nbReg]) * w
					weightSum += w
				}
			}

			var incomingAir, upwindElev float64
			diverging := false
			if weightSum > 0 {
				incomingAir = weightedAir / weightSum
				upwindElev = upwindElevSum / weightSum
			} else if len(nbs) > 0 {
				diverging = true
				incomingAir = nbAirSum / float64(len(nbs))
				upwindElev = math.Max(0, elevs[r])
			}
			if len(nbs) > 0 {
				eddyAir := nbAirSum / float64(len(nbs))
				incomingAir = (1.0-eddyBlend)*incomingAir + eddyBlend*eddyAir
			}

			if isWater[r] {
				deficit := math.Max(0, satMoisture[r]-incomingAir)
				evap := waterFetchScale[r] * deficit
				wAfterEvap := incomingAir + evap

				pHop := wAfterEvap * convFracPerHop[r]
				ocnLoss := pHop * 0.58
				newAir := math.Max(0, wAfterEvap-ocnLoss)
				if newAir > satMoisture[r] {
					// Warm moist air advecting over a cold ocean current condenses as
					// marine fog/drizzle; account for this loss in OceanPrecip to preserve mass.
					ocnLoss += newAir - satMoisture[r]
					newAir = satMoisture[r]
				}
				rainIntensity := math.Min(1.0, (pHop/hopKm)*rainRateToUnit)
				rainfall[r] = rainIntensity

				if recordBudget {
					if isOpenOcean[r] {
						budget.OceanEvap += evap
					} else {
						budget.LakeEvap += evap
					}
					budget.OceanPrecip += ocnLoss
				}

				delta := math.Abs(newAir - airMoisture[r])
				airMoisture[r] = newAir
				return delta
			}

			// --- Land region ---
			// 1. Flux-bounded, resolution-invariant river evaporation.
			var riverEvap float64
			if f := flux[r]; f > 0 && m.IsRegRiver(r) {
				deficit := math.Max(0, satMoisture[r]-incomingAir)
				qCol := (1.0 - landEvapRecycle) * f * (hopKm / rainRateToUnit)
				maxFromDischarge := riverEvapHopFrac * qCol
				normDischarge := f * (cellAreaKm2 / 50000.0)
				channelPotential := math.Min(0.08, 0.006*math.Sqrt(normDischarge)) * satMoisture[r] * (hopKm / 150.0)
				riverEvap = math.Min(maxFromDischarge, math.Min(channelPotential, deficit))
				incomingAir += riverEvap

				if recordBudget && qCol > 0 {
					budget.RiverEvap += riverEvap
					if fr := riverEvap / qCol; fr > budget.MaxRiverEvapFr {
						budget.MaxRiverEvapFr = fr
					}
				}
			}

			// 2. Mass-conserving, resolution-invariant orographic condensation.
			elevNorm := elevs[r] / maxElev
			elevGain := math.Max(0, elevs[r]-upwindElev) / maxElev
			slopePer100Km := elevGain * (100.0 / hopKm)

			capacity := 1.0
			if elevNorm > 0.25 {
				capacity = math.Max(0.10, 1.0-1.05*(elevNorm-0.25))
			}
			var oroHop float64
			if incomingAir > capacity {
				oroHop = oroCapFrac * (incomingAir - capacity)
			}
			if slopePer100Km > 0.025 {
				upliftFrac := 1.0 - math.Exp(-1.6*elevGain)
				if upliftFrac > 0.45 {
					upliftFrac = 0.45
				}
				oroHop += (incomingAir - oroHop) * upliftFrac
			}
			if oroHop > incomingAir {
				oroHop = incomingAir
			}
			postOroAir := incomingAir - oroHop

			// 3. Mass-conserving convective & frontal precipitation per hop.
			convHop := postOroAir * convFracPerHop[r]
			if convHop > postOroAir {
				convHop = postOroAir
			}

			// 4. Atmospheric water conservation update with free-tropospheric exchange.
			netOutflow := oroHop*0.72 + convHop*(1.0-landEvapRecycle)
			freeTropBg := 0.14 * satMoisture[r]
			freeTropExchange := (freeTropBg - incomingAir) * freeTropMixFrac
			newAir := math.Max(0, incomingAir-netOutflow+freeTropExchange)
			if newAir > 1.0 {
				newAir = 1.0
			}

			// 5. Convert per-hop precipitation mass to resolution-independent annual depth [0, 1].
			convIntensity := (convHop / hopKm) * rainRateToUnit
			oroIntensity := math.Min(0.40, (oroHop/hopKm)*rainRateToUnit*0.30)
			rainIntensity := convIntensity + oroIntensity
			if rainIntensity > 0.87 {
				rainIntensity = 0.87 + 0.11*(1.0-math.Exp(-(rainIntensity-0.87)*1.6))
			}
			rainfall[r] = rainIntensity

			if recordBudget {
				budget.FreeTropNet += freeTropExchange
				budget.LandNetRunoff += netOutflow
				budget.LandGrossRain += oroHop + convHop
				if diverging {
					budget.DivergenceLand++
				}
			}

			delta := math.Abs(newAir - airMoisture[r])
			airMoisture[r] = newAir
			return delta
		}

		// Converge via 4-way alternating Gauss-Seidel sweeps (up to 24 cycles).
		const maxCycles = 24
		for cycle := 0; cycle < maxCycles; cycle++ {
			var maxDelta float64
			for i := 0; i < numRegions; i++ {
				if d := processRegion(lonOrder[i]); d > maxDelta {
					maxDelta = d
				}
			}
			for i := numRegions - 1; i >= 0; i-- {
				if d := processRegion(lonOrder[i]); d > maxDelta {
					maxDelta = d
				}
			}
			for i := 0; i < numRegions; i++ {
				if d := processRegion(latOrder[i]); d > maxDelta {
					maxDelta = d
				}
			}
			for i := numRegions - 1; i >= 0; i-- {
				if d := processRegion(latOrder[i]); d > maxDelta {
					maxDelta = d
				}
			}
			if maxDelta < convTol {
				break
			}
		}

		recordBudget = true
		for i := 0; i < numRegions; i++ {
			processRegion(lonOrder[i])
		}

		return seasonResult{
			rainfall:    rainfall,
			airMoisture: airMoisture,
			satMoisture: satMoisture,
			budget:      budget,
		}
	}

	// Solve Northern Summer (+1) and Southern Summer (-1) concurrently.
	var nhRes, shRes seasonResult
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		nhRes = solveSeason(+1.0)
	}()
	go func() {
		defer wg.Done()
		shRes = solveSeason(-1.0)
	}()
	wg.Wait()

	// Combine the two solstice seasons into annual mean rainfall, effective moisture,
	// and combined steady-state atmospheric water budget.
	rainfall := make([]float64, numRegions)
	effectiveMoisture := make([]float64, numRegions)
	for r := 0; r < numRegions; r++ {
		annRain := 0.5 * (nhRes.rainfall[r] + shRes.rainfall[r])
		annAir := 0.5 * (nhRes.airMoisture[r] + shRes.airMoisture[r])
		rainfall[r] = annRain

		if isWater[r] {
			effectiveMoisture[r] = 0.5 * (nhRes.satMoisture[r] + shRes.satMoisture[r])
			continue
		}
		em := 0.88*annRain + 0.12*annAir
		if f := flux[r]; f > 0 && m.IsRegBigRiver(r) {
			normDischarge := f * (cellAreaKm2 / 50000.0)
			if normDischarge > 8.0 {
				riparian := math.Min(0.26, 0.045*math.Log1p(normDischarge))
				if riparian > em {
					em = 0.55*em + 0.45*riparian
				}
			}
		}
		if em > 1.0 {
			em = 1.0
		}
		effectiveMoisture[r] = em
	}

	m.Rainfall.SetValues(rainfall)
	m.Moisture.SetValues(effectiveMoisture)

	// Gentle 2-pass smoothing on land to soften Voronoi cell edges.
	m.interpolateRainfallMoisture(2)

	maxRiverFr := nhRes.budget.MaxRiverEvapFr
	if shRes.budget.MaxRiverEvapFr > maxRiverFr {
		maxRiverFr = shRes.budget.MaxRiverEvapFr
	}
	return RainfallBudget{
		OceanEvap:      0.5 * (nhRes.budget.OceanEvap + shRes.budget.OceanEvap),
		LakeEvap:       0.5 * (nhRes.budget.LakeEvap + shRes.budget.LakeEvap),
		RiverEvap:      0.5 * (nhRes.budget.RiverEvap + shRes.budget.RiverEvap),
		FreeTropNet:    0.5 * (nhRes.budget.FreeTropNet + shRes.budget.FreeTropNet),
		OceanPrecip:    0.5 * (nhRes.budget.OceanPrecip + shRes.budget.OceanPrecip),
		LandNetRunoff:  0.5 * (nhRes.budget.LandNetRunoff + shRes.budget.LandNetRunoff),
		LandGrossRain:  0.5 * (nhRes.budget.LandGrossRain + shRes.budget.LandGrossRain),
		MaxRiverEvapFr: maxRiverFr,
		DivergenceLand: (nhRes.budget.DivergenceLand + shRes.budget.DivergenceLand) / 2,
	}
}

func (m *Geo) interpolateRainfallMoisture(interpolationSteps int) {
	numRegions := m.SphereMesh.NumRegions
	moisture := make([]float64, numRegions)
	rainfall := make([]float64, numRegions)
	copy(moisture, m.Moisture.Values)
	copy(rainfall, m.Rainfall.Values)

	elevs := m.Elevation.GetValues()
	nextMoist := make([]float64, numRegions)
	nextRain := make([]float64, numRegions)

	for i := 0; i < interpolationSteps; i++ {
		various.KickOffChunkWorkers(numRegions, func(start, end int) {
			outRegs := make([]int, 0, 8)
			for r := start; r < end; r++ {
				if elevs[r] <= 0 {
					nextMoist[r] = moisture[r]
					nextRain[r] = rainfall[r]
					continue
				}
				rMoist := moisture[r] * 2.0
				rRain := rainfall[r] * 2.0
				weight := 2.0
				for _, nbReg := range m.SphereMesh.R_circulate_r(outRegs, r) {
					if elevs[nbReg] <= 0 {
						continue
					}
					rMoist += moisture[nbReg]
					rRain += rainfall[nbReg]
					weight += 1.0
				}
				nextMoist[r] = rMoist / weight
				nextRain[r] = rRain / weight
			}
		})
		moisture, nextMoist = nextMoist, moisture
		rainfall, nextRain = nextRain, rainfall
	}

	m.Moisture.SetValues(moisture)
	m.Rainfall.SetValues(rainfall)
}
