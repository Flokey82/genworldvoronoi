package geo

import (
	"math"

	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/go_gens/utils"
)

// Erode erodes all region by the given amount and returns the resulting heightmap.
//
// NOTE: This is based on mewo2's erosion code but limits the eroded height
// to a fraction of the height difference to the downhill neighbor, which
// prevents extreme sinks from forming.
//
// See: https://github.com/mewo2/terrain
func (m *Geo) Erode(amount float64) []float64 {
	// Select the erosion method.
	useAlternative := true

	// Get current elevation values.
	elev := m.Elevation.GetValues()

	// Get downhill height diffs so we can ensure that we do not erode
	// any more than that, which would produce sinks (which we try to avoid).
	dhDiff := make([]float64, m.SphereMesh.NumRegions)
	dh := m.DownhillNoPool.GetValues()
	for r, dhr := range dh {
		// Skip all sinks which have a downhill value of -1
		if dhr < 0 {
			// NOTE: Sinks have no height diff, but in theory we could give it a
			// negative height diff to fill the sinks during the erosion steps?
			continue
		}
		dhDiff[r] = elev[r] - elev[dhr]
	}

	// This will hold our new heightmap.
	newh := make([]float64, m.SphereMesh.NumRegions)

	// Get the erosion rate for all regions.
	// TODO: https://www.youtube.com/watch?v=UBivwxBgdPQ (How rivers move)
	//
	// Lane's balance (a) describes how changes in sediment load, sediment size,
	// slope, and discharge determine whether a stream system will aggrade or incise.
	var er []float64
	if useAlternative {
		er = m.GetErosionRate2()
	} else {
		er = m.GetErosionRate()
	}

	// Get the maximum erosion rate, so we can normalize the erosion values.
	maxr := utils.MaxArray(er)

	// Calculate the new heightmap by applying the erosion rates we have calculated.
	for r, e := range er {
		// We can at most erode amount*dhDiff[r].
		newh[r] = elev[r] - amount*dhDiff[r]*(e/maxr)
	}
	return newh
}

// GetErosionRate returns the erosion rate per region.
// NOTE: This is based on mewo2's erosion code
// See: https://github.com/mewo2/terrain
func (m *Geo) GetErosionRate() []float64 {
	// TODO: Change to distance so that it is independent of resolution.
	const nbErosionFactor = 0.125

	erodeNeighbors := true         // Traverse neighbors to erode them
	erodeNeighborsRiver := 1       // How deep should we traverse the neighbor-graph? (rivers)
	erodeNeighborsGlacier := 1     // How deep should we traverse the neighbor-graph? (glaciers)
	erodeOnlyAboveSealevel := true // Should we skip erosion below sea level?

	// Get the flux values for all regions.
	flux := m.Flux.GetValues()
	maxFlux := m.Flux.Max
	if maxFlux == 0 {
		maxFlux = 1
	}

	// Get the slope values for all regions.
	slope := m.GetSlope()

	// This will hold the erosion values for each region.
	newh := make([]float64, m.SphereMesh.NumRegions)

	// Get current elevation values.
	elev := m.Elevation.GetValues()

	// erodeRegion sets the erosion rate for the given region and
	// traverses the neighbor graph up to the remaining depth (rem).
	var erodeRegion func(out_r []int, r, rem int, toErode float64)

	erodeRegion = func(out_r []int, r, rem int, toErode float64) {
		// If we have erosion below sea level, skip this region.
		if erodeOnlyAboveSealevel && elev[r] < 0 {
			return
		}

		// If the given erosion rate is higher than the currently
		// assigned one, override the value.
		//
		// TODO: If we have a higher erosion rate in newh[r], should we use
		// newh[r] instead of toErode to continue?
		if toErode > newh[r] {
			newh[r] = toErode
		}

		// Check if we have exhausted the max traversal depth.
		rem--
		if rem < 0 || !erodeNeighbors {
			return
		}

		// Additionally visit all neighbors and erode them by a certain
		// fraction of the given erosion value.
		toErode *= nbErosionFactor

		// Instantiate new re-usable slices for the sequential recursive call in the children.
		out_rc := make([]int, 0, 8)

		// Circulate through the neighbors of the current region using the out_r slice
		// to avoid allocating a new slice for each recursive call from the parent.
		for _, nb := range m.R_circulate_r(out_r, r) {
			erodeRegion(out_rc, nb, rem, toErode)
		}
	}

	// Traverse all regions and calculate the erosion rate.
	out_r := make([]int, 0, 8)
	for r, rSlope := range slope {
		// NOTE: This was directly taken from mewo2's code.
		//
		// Honestly, I have no idea how this works, especially how the river
		// creep is supposed to work or where these constants come from.
		river := math.Sqrt(flux[r]/maxFlux) * rSlope
		creep := rSlope * rSlope
		total := 1000*river + creep
		if total > 200 {
			total = 200
		}

		// Determine how "deep" we traverse the neighbor-graph based on
		// the type of erosion we want to perform.
		erodeNbs := erodeNeighborsRiver

		// If we have avg. temp. below 0, we need to imitate glacial erosion, which
		// is carving "wider" valleys than hydraulic erosion.
		// TODO: This would erode a wider area, but slower than hydraulic erosion.
		if m.GetRegTemperature(r) < 0 {
			erodeNbs = erodeNeighborsGlacier
		}

		// Traverse the neighbor-graph up to the determined depth and calculate
		// the remaining erosion affecting them given their distance to r.
		erodeRegion(out_r, r, erodeNbs, total)
	}
	return newh
}

// GetErosionRate2 is an alternative erosion calculation which takes in account
// the steepness and flux of each region to determine the shape of eroded
// riverbeds and valleys.
//
// TODO: Add glacier erosion.
func (m *Geo) GetErosionRate2() []float64 {
	const (
		distRegions = 3.0 // Number of regions to traverse at max flux.
		minExp      = 1.0 // Minimum exponent (see below)
		varExp      = 3.0 // Variable exponent (see further below)
	)

	// For now we set the maximum erosion distance to 'distRegions' times the distance
	// between two regions. This is a bit arbitrary, but it seems to work well.
	distRegion := math.Sqrt(4 * math.Pi / float64(m.SphereMesh.NumRegions))
	maxErosionDistance := distRegions * distRegion

	// Get the steepness of each region to its downhill neighbor.
	steeps := m.GetSteepness()

	// This will collect the erosion values for each region.
	toE := make([]float64, m.SphereMesh.NumRegions)

	// If true, we do not consider erosion below sea level.
	erodeOnlyAboveSealevel := true

	// Get the water flux for each region.
	flux := m.Flux.GetValues()
	maxFlux := m.Flux.Max

	// Get current elevation values.
	elev := m.Elevation.GetValues()

	dh := m.Downhill.GetValues()
	seenGen := make([]uint32, m.SphereMesh.NumRegions)
	var gen uint32
	stack := make([]int, 0, 64)
	outRegs := make([]int, 0, 8)

	for r, fl := range flux {
		if erodeOnlyAboveSealevel && elev[r] < 0 {
			continue
		}
		if maxFlux <= 0 {
			continue
		}
		exponent := minExp + varExp*(1.0-steeps[r])
		fluxVal := math.Sqrt(fl / maxFlux)
		maxDist := fluxVal * maxErosionDistance
		if maxDist == 0 {
			continue
		}

		toE[r] = math.Max(maxDist, toE[r])

		rLatLon := m.LatLon[r]
		dLatLon := rLatLon
		if rdh := dh[r]; rdh >= 0 {
			dLatLon = m.LatLon[rdh]
		}

		gen++
		if gen == 0 {
			clear(seenGen)
			gen = 1
		}
		seenGen[r] = gen
		stack = append(stack[:0], r)

		for len(stack) > 0 {
			reg := stack[len(stack)-1]
			stack = stack[:len(stack)-1]

			for _, nb := range m.SphereMesh.R_circulate_r(outRegs, reg) {
				if seenGen[nb] == gen {
					continue
				}
				nbLatLon := m.LatLon[nb]
				dist := various.CrossArc(rLatLon[0], rLatLon[1], dLatLon[0], dLatLon[1], nbLatLon[0], nbLatLon[1])
				if math.IsNaN(dist) || dist > maxDist {
					continue
				}
				seenGen[nb] = gen

				distRes := dist / maxDist
				erode := math.Pow(distRes, exponent)
				if erode >= 1.0 {
					continue
				}
				toErode := maxDist * (1.0 - erode)
				if toErode > toE[nb] {
					toE[nb] = toErode
				}
				stack = append(stack, nb)
			}
		}
	}
	return toE
}
