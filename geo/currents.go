package geo

import (
	"math"

	"github.com/Flokey82/genworldvoronoi/various"
)

const (
	oceanGridLon = 144 // 2.5° longitude resolution (matches synoptic weather grid)
	oceanGridLat = 72  // 2.5° latitude resolution
)

// oceanWindStressU returns the smooth zonal wind stress (eastward > 0, westward < 0)
// driving Earth-like ocean gyres:
//   - Tropical Trade Winds (0°..30°): westward, peaking near 13°
//   - Mid-latitude Westerlies (30°..65°): eastward, peaking near 49°
//   - Polar Easterlies (65°..90°): westward, peaking near 74°
func oceanWindStressU(latDeg float64) float64 {
	a := math.Abs(latDeg)
	// Smooth Earth-calibrated zonal wind stress:
	//   Trades peak ~13° (-1.0), zero ~30°, Westerlies peak ~44.5° (+1.18),
	//   zero ~62°, Polar Easterlies peak ~75° (-0.50).
	// Placing the westerly stress peak near 44.5° separates the subtropical gyre
	// (Gulf Stream / Kuroshio) from the subpolar gyre (cold southward Labrador /
	// Oyashio currents along 46°..64° western margins) just like real Earth.
	trades := -1.00 * math.Exp(-math.Pow((a-13.0)/12.5, 2))
	eqFill := -0.40 * math.Exp(-math.Pow(a/9.0, 2))
	west := 1.18 * math.Exp(-math.Pow((a-44.5)/12.0, 2))
	polar := -0.50 * math.Exp(-math.Pow((a-75.0)/9.5, 2))
	return trades + eqFill + west + polar
}

// assignOceanCurrents3 computes resolution-invariant, physics-based global ocean
// currents, Sea Surface Temperatures (SST), and wind-advected marine temperature
// anomalies on a fixed 144×72 spherical grid:
//
//  1. Solves Stommel's (1948) wind-driven barotropic streamfunction PDE
//     (r * nabla^2(psi) + beta * d(psi)/dx = curl(tau)) with psi = 0 on mid/low-lat
//     continents and island-integral boundary values on polar continents separated
//     by circumpolar ocean channels (producing western-boundary jets like the Gulf
//     Stream, Kuroshio, Brazil, Agulhas, and East Australian currents; broad cool
//     eastern-boundary currents like Humboldt, Benguela, California, and Canary;
//     subpolar gyres; and the Antarctic Circumpolar Current).
//  2. Derives strictly non-divergent velocities (u = -dpsi/dy, v = +dpsi/dx).
//  3. Solves steady-state SST upwind advection-diffusion-relaxation + eastern-boundary
//     coastal upwelling cooling on the ocean grid, populating m.OceanTemperature.
//  4. Advects marine SST anomalies inland along prevailing surface winds to populate
//     m.TempAnomaly and m.AirTemperature, so warm/cold currents shape coastal climates.
func (m *Geo) assignOceanCurrents3() {
	numRegions := m.SphereMesh.NumRegions
	elevs := m.Elevation.GetValues()

	// 1. Rasterize ocean mask onto the 144×72 spherical grid (resolution-invariant).
	var totCnt, ocnCnt [oceanGridLat][oceanGridLon]float64
	for r := 0; r < numRegions; r++ {
		j, i := latLonToOceanCell(m.LatLon[r][0], m.LatLon[r][1])
		totCnt[j][i]++
		if elevs[r] <= 0 {
			ocnCnt[j][i]++
		}
	}

	var isOcean [oceanGridLat][oceanGridLon]bool
	for j := 0; j < oceanGridLat; j++ {
		for i := 0; i < oceanGridLon; i++ {
			if totCnt[j][i] > 0 {
				isOcean[j][i] = (ocnCnt[j][i] / totCnt[j][i]) >= 0.45
			} else {
				// Fallback for very coarse meshes: borrow nearest populated neighbor.
				isOcean[j][i] = true
			}
		}
	}

	// 2. Detect polar landmasses separated from equatorial continents by a circumpolar
	//    ocean channel (e.g. Antarctica across the Southern Ocean / Drake Passage).
	//    Assigning a non-zero constant streamfunction on such polar continents yields
	//    a strictly non-divergent Antarctic Circumpolar Current (ACC).
	var landComp [oceanGridLat][oceanGridLon]int
	compMinLat := make(map[int]float64)
	compMaxLat := make(map[int]float64)
	compID := 0
	type cell struct{ j, i int }
	queue := make([]cell, 0, 256)
	for j := 0; j < oceanGridLat; j++ {
		for i := 0; i < oceanGridLon; i++ {
			if isOcean[j][i] || landComp[j][i] != 0 {
				continue
			}
			compID++
			landComp[j][i] = compID
			lat0 := oceanCellLat(j)
			minL, maxL := lat0, lat0
			queue = queue[:0]
			queue = append(queue, cell{j, i})
			for head := 0; head < len(queue); head++ {
				cur := queue[head]
				latC := oceanCellLat(cur.j)
				if latC < minL {
					minL = latC
				}
				if latC > maxL {
					maxL = latC
				}
				// 4-connected neighbors with longitude wrap.
				nbs := [4]cell{
					{cur.j - 1, cur.i},
					{cur.j + 1, cur.i},
					{cur.j, (cur.i - 1 + oceanGridLon) % oceanGridLon},
					{cur.j, (cur.i + 1) % oceanGridLon},
				}
				for _, nb := range nbs {
					if nb.j < 0 || nb.j >= oceanGridLat {
						continue
					}
					if !isOcean[nb.j][nb.i] && landComp[nb.j][nb.i] == 0 {
						landComp[nb.j][nb.i] = compID
						queue = append(queue, nb)
					}
				}
			}
			compMinLat[compID] = minL
			compMaxLat[compID] = maxL
		}
	}

	// Check if there is an open circumpolar ocean channel in the mid/subpolar westerly
	// belt (~45°..68°, i.e. rows 9..18 in SH and 54..63 in NH — excluding the Arctic Ocean
	// polar cap north of 70°N so northern continents are not misclassified as open channels).
	hasSouthernChannel := hasCircumpolarOceanChannel(&isOcean, 8, 19)
	hasNorthernChannel := hasCircumpolarOceanChannel(&isOcean, oceanGridLat-19, oceanGridLat-8)

	var psi [oceanGridLat][oceanGridLon]float64
	const accStreamVal = 1.85
	for j := 0; j < oceanGridLat; j++ {
		for i := 0; i < oceanGridLon; i++ {
			if isOcean[j][i] {
				continue
			}
			cid := landComp[j][i]
			if hasSouthernChannel && compMaxLat[cid] < -55.0 {
				// Southern polar continent (e.g. Antarctica): psi > 0 drives eastward ACC
				// (u = -dpsi/dy > 0) northward of the polar continent.
				psi[j][i] = accStreamVal
			} else if hasNorthernChannel && compMinLat[cid] > 55.0 {
				psi[j][i] = -accStreamVal
			}
		}
	}

	// 3. Precompute metric terms and wind-stress curl = -d(tau_u)/dy on each latitude band.
	const (
		dyRad    = math.Pi / float64(oceanGridLat) // 2.5° in radians
		rDrag    = 0.095                           // Rayleigh friction scale (delta_S = r/beta ~ 6°)
		sorOmega = 1.45
		sorIters = 180
	)
	var cosLat, dxRad, beta, curlTau [oceanGridLat]float64
	for j := 0; j < oceanGridLat; j++ {
		lat := oceanCellLat(j)
		c := math.Cos(various.DegToRad(lat))
		if c < 0.14 {
			c = 0.14
		}
		cosLat[j] = c
		dxRad[j] = dyRad * c
		beta[j] = c

		// Central difference curl(tau) = -d(tau_u)/dy.
		latN := math.Min(89.5, lat+1.25)
		latS := math.Max(-89.5, lat-1.25)
		dTauDy := (oceanWindStressU(latN) - oceanWindStressU(latS)) / various.DegToRad(latN-latS)
		curlTau[j] = -dTauDy
	}

	// 4. Solve Stommel PDE via east-to-west SOR (strict M-matrix: unconditional stability).
	//    r*(psi_xx + psi_yy) + beta*(psi_{i+1} - psi_i)/dx = curl(tau)
	invDy2 := 1.0 / (dyRad * dyRad)
	for iter := 0; iter < sorIters; iter++ {
		for j := 1; j < oceanGridLat-1; j++ {
			dx := dxRad[j]
			invDx2 := 1.0 / (dx * dx)
			cEast := rDrag*invDx2 + beta[j]/dx
			cWest := rDrag * invDx2
			cMerid := rDrag * invDy2
			denom := cEast + cWest + 2.0*cMerid
			rhs := curlTau[j]

			// Sweep east-to-west so Sverdrup balance propagates rapidly along Rossby waves.
			for i := oceanGridLon - 1; i >= 0; i-- {
				if !isOcean[j][i] {
					continue
				}
				iE := (i + 1) % oceanGridLon
				iW := (i - 1 + oceanGridLon) % oceanGridLon
				num := cEast*psi[j][iE] + cWest*psi[j][iW] + cMerid*(psi[j+1][i]+psi[j-1][i]) - rhs
				psiNew := num / denom
				psi[j][i] += sorOmega * (psiNew - psi[j][i])
			}
		}
	}

	// 5. Derive non-divergent velocity u = -dpsi/dy, v = +dpsi/dx on ocean cells.
	var uGrid, vGrid [oceanGridLat][oceanGridLon]float64
	const velNorm = 1.0 / 8.5 // Maps western boundary jets to ~1.0..1.6, interior to ~0.25..0.55
	const maxVel = 1.85
	for j := 1; j < oceanGridLat-1; j++ {
		inv2Dx := 1.0 / (2.0 * dxRad[j])
		inv2Dy := 1.0 / (2.0 * dyRad)
		for i := 0; i < oceanGridLon; i++ {
			if !isOcean[j][i] {
				continue
			}
			iE := (i + 1) % oceanGridLon
			iW := (i - 1 + oceanGridLon) % oceanGridLon
			u := -(psi[j+1][i] - psi[j-1][i]) * inv2Dy * velNorm
			v := (psi[j][iE] - psi[j][iW]) * inv2Dx * velNorm
			if spd := math.Hypot(u, v); spd > maxVel {
				s := maxVel / spd
				u *= s
				v *= s
			}
			uGrid[j][i] = u
			vGrid[j][i] = v
		}
	}

	// 6. Solve steady-state Sea Surface Temperature (SST) advection-diffusion-relaxation
	//    on the 144×72 ocean grid, including eastern-boundary coastal upwelling cooling.
	const (
		earthRadiusKm = 6371.0
		dyKm          = earthRadiusKm * dyRad // ~278 km
		relaxLengthKm = 5200.0                // Thermal equilibration scale for |u|=1
		kappaOceanKm  = 110.0                 // Lateral eddy mixing length
		sstIters      = 120
	)
	var tEq [oceanGridLat]float64
	var sstGrid [oceanGridLat][oceanGridLon]float64
	var sstTarget [oceanGridLat][oceanGridLon]float64
	for j := 0; j < oceanGridLat; j++ {
		lat := oceanCellLat(j)
		eq := GetMeanAnnualTemp(lat)
		tEq[j] = eq
		absLat := math.Abs(lat)
		hemiSign := 1.0
		if lat < 0 {
			hemiSign = -1.0
		}
		for i := 0; i < oceanGridLon; i++ {
			sstGrid[j][i] = eq
			target := eq
			if isOcean[j][i] && absLat >= 8.0 && absLat <= 35.0 {
				// Eastern boundary upwelling: cold deep water rises along subtropical
				// continental west coasts (8°..35°) when equatorward eastern-boundary
				// currents and trade winds push surface water offshore (Humboldt,
				// Benguela, California, Canary).
				iE1 := (i + 1) % oceanGridLon
				iE2 := (i + 2) % oceanGridLon
				nearEastLand := !isOcean[j][iE1] || !isOcean[j][iE2]
				if nearEastLand && vGrid[j][i]*hemiSign <= 0.05 {
					bell := math.Exp(-math.Pow((absLat-20.5)/9.5, 2))
					coastW := 1.0
					if isOcean[j][iE1] {
						coastW = 0.55
					}
					target -= 4.2 * bell * coastW
				}
			}
			sstTarget[j][i] = target
		}
	}

	const gammaOcean = 1.0 / relaxLengthKm
	for iter := 0; iter < sstIters; iter++ {
		for j := 1; j < oceanGridLat-1; j++ {
			lat := oceanCellLat(j)
			absLat := math.Abs(lat)
			hemiSign := 1.0
			if lat < 0 {
				hemiSign = -1.0
			}
			// Warm-core mid-latitude subtropical extensions (North Atlantic Drift,
			// North Pacific Drift) slant poleward via inertial western-boundary overshoot
			// & thermohaline/eddy heat transport across 30°..62° (only where the eastward
			// drift is already warm, so cold subpolar currents like Labrador & Oyashio
			// stay equatorward and cool, and tapered to zero in open circumpolar channels).
			polewardDriftFactor := 0.0
			inCircumpolarBand := (lat < -46.0 && hasSouthernChannel) || (lat > 46.0 && hasNorthernChannel)
			if !inCircumpolarBand && absLat >= 28.0 && absLat <= 64.0 {
				polewardDriftFactor = 0.72 * math.Exp(-math.Pow((absLat-46.0)/14.5, 2))
			}

			dxKm := dyKm * cosLat[j]
			diffX := kappaOceanKm / (dxKm * dxKm)
			diffY := kappaOceanKm / (dyKm * dyKm)
			for i := 0; i < oceanGridLon; i++ {
				if !isOcean[j][i] {
					continue
				}
				u := uGrid[j][i]
				v := vGrid[j][i]
				iE := (i + 1) % oceanGridLon
				iW := (i - 1 + oceanGridLon) % oceanGridLon
				// Warm eastward mid-latitude jets deflect poleward toward eastern basin coasts;
				// cold subpolar waters (Labrador / Oyashio) do not.
				if u > 0 && polewardDriftFactor > 0 {
					upwindWarm := sstGrid[j][iW] - tEq[j]
					if upwindWarm > 0.2 {
						warmWeight := math.Min(1.0, upwindWarm/2.5)
						v += polewardDriftFactor * warmWeight * hemiSign * u
					}
				}

				num := gammaOcean * sstTarget[j][i]
				den := gammaOcean

				// Upwind zonal advection + ocean-only lateral diffusion.
				if isOcean[j][iW] {
					w := diffX
					if u > 0 {
						w += u / dxKm
					}
					num += w * sstGrid[j][iW]
					den += w
				}
				if isOcean[j][iE] {
					w := diffX
					if u < 0 {
						w += -u / dxKm
					}
					num += w * sstGrid[j][iE]
					den += w
				}
				// Upwind meridional advection + ocean-only lateral diffusion.
				if isOcean[j-1][i] {
					w := diffY
					if v > 0 {
						w += v / dyKm
					}
					num += w * sstGrid[j-1][i]
					den += w
				}
				if isOcean[j+1][i] {
					w := diffY
					if v < 0 {
						w += -v / dyKm
					}
					num += w * sstGrid[j+1][i]
					den += w
				}
				sstGrid[j][i] = num / den
			}
		}
	}

	// Clamp SST anomalies to physically realistic bounds ([-8°C, +8°C]).
	// Sea-ice latitudes (tEq < -1°C) insulate the ocean from the atmosphere, so we damp
	// the advected atmospheric anomaly smoothly toward 0°C rather than letting the -1.8°C
	// seawater freezing floor create an artificial warm anomaly over polar ice sheets.
	var sstAnom [oceanGridLat][oceanGridLon]float64
	for j := 0; j < oceanGridLat; j++ {
		eq := tEq[j]
		// Smooth open-water factor: 1.0 when eq >= +2°C, tapering to 0.0 below -2°C (sea ice).
		openWater := (eq + 2.0) / 4.0
		if openWater < 0 {
			openWater = 0
		} else if openWater > 1 {
			openWater = 1
		}
		for i := 0; i < oceanGridLon; i++ {
			if !isOcean[j][i] {
				continue
			}
			anom := sstGrid[j][i] - eq
			if anom > 8.0 {
				anom = 8.0
			} else if anom < -8.0 {
				anom = -8.0
			}
			tFinal := eq + anom
			if tFinal < -1.8 {
				tFinal = -1.8
			}
			sstGrid[j][i] = tFinal
			sstAnom[j][i] = anom * openWater
		}
	}

	// 7. Advect marine SST anomalies across oceans and inland along prevailing surface
	//    winds. Over ocean cells the marine boundary layer equilibrates smoothly toward
	//    sstAnom (L_marine ~ 650 km) so warm Atlantic air isn't instantly erased by narrow
	//    marginal seas (English Channel / North Sea); over land it decays toward 0°C
	//    over ~1700 km so maritime warmth penetrates across Western Europe & Pacific NW
	//    while continental interiors remain neutral.
	const (
		marineRelaxKm = 700.0
		landRelaxKm   = 2100.0
		kappaLandKm   = 140.0
		airIters      = 90
	)
	var airAnom [oceanGridLat][oceanGridLon]float64
	for j := 0; j < oceanGridLat; j++ {
		for i := 0; i < oceanGridLon; i++ {
			if isOcean[j][i] {
				airAnom[j][i] = sstAnom[j][i]
			}
		}
	}

	var windU, windV [oceanGridLat][oceanGridLon]float64
	for j := 0; j < oceanGridLat; j++ {
		lat := oceanCellLat(j)
		for i := 0; i < oceanGridLon; i++ {
			w := getGlobalWindVectorAt(lat, oceanCellLon(i))
			mag := math.Hypot(w[0], w[1])
			if mag > 1e-6 {
				windU[j][i] = w[0] / mag
				windV[j][i] = w[1] / mag
			}
		}
	}

	const gammaMarine = 1.0 / marineRelaxKm
	const gammaLand = 1.0 / landRelaxKm
	for iter := 0; iter < airIters; iter++ {
		for j := 1; j < oceanGridLat-1; j++ {
			dxKm := dyKm * cosLat[j]
			diffX := kappaLandKm / (dxKm * dxKm)
			diffY := kappaLandKm / (dyKm * dyKm)
			for i := 0; i < oceanGridLon; i++ {
				wu := windU[j][i]
				wv := windV[j][i]
				iE := (i + 1) % oceanGridLon
				iW := (i - 1 + oceanGridLon) % oceanGridLon

				var num, den float64
				if isOcean[j][i] {
					num = gammaMarine * sstAnom[j][i]
					den = gammaMarine
				} else {
					num = 0.0 // Relaxes toward 0°C anomaly deep inland.
					den = gammaLand
				}

				wW := diffX
				if wu > 0 {
					wW += wu / dxKm
				}
				num += wW * airAnom[j][iW]
				den += wW

				wE := diffX
				if wu < 0 {
					wE += -wu / dxKm
				}
				num += wE * airAnom[j][iE]
				den += wE

				wS := diffY
				if wv > 0 {
					wS += wv / dyKm
				}
				num += wS * airAnom[j-1][i]
				den += wS

				wN := diffY
				if wv < 0 {
					wN += -wv / dyKm
				}
				num += wN * airAnom[j+1][i]
				den += wN

				airAnom[j][i] = num / den
			}
		}
	}

	// 8. Bilinearly interpolate ocean currents, SST, and temperature anomaly back onto
	//    all Voronoi regions (masked cleanly to ocean vs land).
	if len(m.RegionToOceanVec) != numRegions {
		m.RegionToOceanVec = make([][2]float64, numRegions)
	}
	if len(m.OceanTemperature) != numRegions {
		m.OceanTemperature = make([]float64, numRegions)
	}
	if len(m.TempAnomaly) != numRegions {
		m.TempAnomaly = make([]float64, numRegions)
	}
	if len(m.AirTemperature) != numRegions {
		m.AirTemperature = make([]float64, numRegions)
	}

	various.KickOffChunkWorkers(numRegions, func(start, end int) {
		for r := start; r < end; r++ {
			lat, lon := m.LatLon[r][0], m.LatLon[r][1]
			if elevs[r] <= 0 {
				u := sampleOceanGridMasked(&uGrid, &isOcean, lat, lon, 0)
				v := sampleOceanGridMasked(&vGrid, &isOcean, lat, lon, 0)
				m.RegionToOceanVec[r] = [2]float64{u, v}
				tSST := sampleOceanGridMasked(&sstGrid, &isOcean, lat, lon, GetMeanAnnualTemp(lat))
				m.OceanTemperature[r] = tSST
				m.TempAnomaly[r] = sampleOceanGridMasked(&sstAnom, &isOcean, lat, lon, 0)
			} else {
				m.RegionToOceanVec[r] = [2]float64{0, 0}
				m.OceanTemperature[r] = 0
				m.TempAnomaly[r] = sampleOceanGrid(&airAnom, lat, lon)
			}
			m.AirTemperature[r] = m.GetRegTemperature(r)
		}
	})
}

func latLonToOceanCell(lat, lon float64) (j, i int) {
	j = int((lat + 90.0) / 180.0 * oceanGridLat)
	if j < 0 {
		j = 0
	} else if j >= oceanGridLat {
		j = oceanGridLat - 1
	}
	lonNorm := math.Mod(lon+180.0, 360.0)
	if lonNorm < 0 {
		lonNorm += 360.0
	}
	i = int(lonNorm / 360.0 * oceanGridLon)
	if i >= oceanGridLon {
		i = oceanGridLon - 1
	}
	return j, i
}

func oceanCellLat(j int) float64 {
	return -90.0 + (float64(j)+0.5)*(180.0/oceanGridLat)
}

func oceanCellLon(i int) float64 {
	return -180.0 + (float64(i)+0.5)*(360.0/oceanGridLon)
}

// hasCircumpolarOceanChannel checks whether an uninterrupted ocean path wraps all
// 360° in longitude within latitude row range [jStart, jEnd).
func hasCircumpolarOceanChannel(isOcean *[oceanGridLat][oceanGridLon]bool, jStart, jEnd int) bool {
	if jStart < 0 {
		jStart = 0
	}
	if jEnd > oceanGridLat {
		jEnd = oceanGridLat
	}
	var visited [oceanGridLat][oceanGridLon]bool
	type node struct{ j, i int }
	var queue []node
	for j := jStart; j < jEnd; j++ {
		if isOcean[j][0] {
			visited[j][0] = true
			queue = append(queue, node{j, 0})
		}
	}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		if cur.i == oceanGridLon-1 {
			return true
		}
		nbs := [4]node{
			{cur.j - 1, cur.i},
			{cur.j + 1, cur.i},
			{cur.j, cur.i + 1},
			{cur.j, cur.i - 1},
		}
		for _, nb := range nbs {
			if nb.j < jStart || nb.j >= jEnd || nb.i < 0 || nb.i >= oceanGridLon {
				continue
			}
			if isOcean[nb.j][nb.i] && !visited[nb.j][nb.i] {
				visited[nb.j][nb.i] = true
				queue = append(queue, nb)
			}
		}
	}
	return false
}

func sampleOceanGrid(grid *[oceanGridLat][oceanGridLon]float64, lat, lon float64) float64 {
	fy := (lat+90.0)/(180.0/oceanGridLat) - 0.5
	if fy < 0 {
		fy = 0
	} else if fy > float64(oceanGridLat-1) {
		fy = float64(oceanGridLat - 1)
	}
	j0 := int(math.Floor(fy))
	j1 := j0 + 1
	if j1 >= oceanGridLat {
		j1 = oceanGridLat - 1
	}
	ty := fy - float64(j0)

	fx := (lon+180.0)/(360.0/oceanGridLon) - 0.5
	fx = math.Mod(fx, float64(oceanGridLon))
	if fx < 0 {
		fx += float64(oceanGridLon)
	}
	i0 := int(math.Floor(fx)) % oceanGridLon
	i1 := (i0 + 1) % oceanGridLon
	tx := fx - math.Floor(fx)

	v00 := grid[j0][i0]
	v10 := grid[j0][i1]
	v01 := grid[j1][i0]
	v11 := grid[j1][i1]
	return (1-ty)*((1-tx)*v00+tx*v10) + ty*((1-tx)*v01+tx*v11)
}

func sampleOceanGridMasked(grid *[oceanGridLat][oceanGridLon]float64, mask *[oceanGridLat][oceanGridLon]bool, lat, lon, fallback float64) float64 {
	fy := (lat+90.0)/(180.0/oceanGridLat) - 0.5
	if fy < 0 {
		fy = 0
	} else if fy > float64(oceanGridLat-1) {
		fy = float64(oceanGridLat - 1)
	}
	j0 := int(math.Floor(fy))
	j1 := j0 + 1
	if j1 >= oceanGridLat {
		j1 = oceanGridLat - 1
	}
	ty := fy - float64(j0)

	fx := (lon+180.0)/(360.0/oceanGridLon) - 0.5
	fx = math.Mod(fx, float64(oceanGridLon))
	if fx < 0 {
		fx += float64(oceanGridLon)
	}
	i0 := int(math.Floor(fx)) % oceanGridLon
	i1 := (i0 + 1) % oceanGridLon
	tx := fx - math.Floor(fx)

	var wSum, vSum float64
	add := func(j, i int, w float64) {
		if mask[j][i] {
			wSum += w
			vSum += w * grid[j][i]
		}
	}
	add(j0, i0, (1-ty)*(1-tx))
	add(j0, i1, (1-ty)*tx)
	add(j1, i0, ty*(1-tx))
	add(j1, i1, ty*tx)
	if wSum > 0 {
		return vSum / wSum
	}
	return fallback
}

// bfsMetaVoronoi partitions regions matching includeCondition by assigning each
// to the closest seed via randomized breadth-first search.
func (m *BaseObject) bfsMetaVoronoi(seeds []int, includeCondition func(int) bool, forceIncludeIsolatedRegions bool) []int {
	m.ResetRand()
	mesh := m.SphereMesh
	numRegions := mesh.NumRegions
	rGroup := initRegionSlice(numRegions)

	queue := make([]int, len(seeds), numRegions)
	for i, r := range seeds {
		queue[i] = r
		rGroup[r] = r
	}

	outRegs := make([]int, 0, 6)
	for queueOut := 0; queueOut < len(queue); queueOut++ {
		pos := queueOut + m.Rand.Intn(len(queue)-queueOut)
		currentReg := queue[pos]
		queue[pos] = queue[queueOut]
		for _, nbReg := range mesh.R_circulate_r(outRegs, currentReg) {
			if rGroup[nbReg] >= 0 || !includeCondition(nbReg) {
				continue
			}
			rGroup[nbReg] = rGroup[currentReg]
			queue = append(queue, nbReg)
		}

		if queueOut > 10000 {
			n := copy(queue, queue[queueOut+1:])
			queue = queue[:n]
			queueOut = -1
		}
	}
	return rGroup
}

func (m *Geo) getPreviousNeighbor(outregs []int, r int, vec [2]float64) int {
	return m.GetClosestNeighbor(outregs, r, [2]float64{-vec[0], -vec[1]})
}

// CalcCurrentPressure computes the net inflow/outflow divergence of ocean
// current vectors for every ocean region.
func (m *Geo) CalcCurrentPressure(currentVecs [][2]float64) []float64 {
	numRegions := m.SphereMesh.NumRegions
	elevs := m.Elevation.GetValues()
	pressure := make([]float64, numRegions)

	various.KickOffChunkWorkers(numRegions, func(start, end int) {
		outRegs := make([]int, 0, 8)
		for reg := start; reg < end; reg++ {
			if elevs[reg] > 0 {
				continue
			}
			rLat, rLon := m.LatLon[reg][0], m.LatLon[reg][1]
			regVec := currentVecs[reg]
			regLen := various.Len2(regVec)
			var regNorm [2]float64
			if regLen > 0 {
				regNorm = [2]float64{regVec[0] / regLen, regVec[1] / regLen}
			}
			var p float64
			for _, nb := range m.SphereMesh.R_circulate_r(outRegs, reg) {
				if elevs[nb] > 0 {
					continue
				}
				nLat, nLon := m.LatLon[nb][0], m.LatLon[nb][1]
				if nbVec := currentVecs[nb]; nbVec != ([2]float64{}) {
					dirNbToReg := various.Normalize2(various.CalcVecFromLatLong(nLat, nLon, rLat, rLon))
					if dot := various.Dot2(dirNbToReg, various.Normalize2(nbVec)); dot > 0 {
						p += dot * various.Len2(nbVec)
					}
				}
				if regLen > 0 {
					dirRegToNb := various.Normalize2(various.CalcVecFromLatLong(rLat, rLon, nLat, nLon))
					if dot := various.Dot2(dirRegToNb, regNorm); dot > 0 {
						p -= dot * regLen
					}
				}
			}
			pressure[reg] = p
		}
	})
	return pressure
}
