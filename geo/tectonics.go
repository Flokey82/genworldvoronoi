package geo

import (
	"container/heap"
	"math"
	"math/rand"
	"sort"

	"github.com/Flokey82/genideas/genfibonaccisphere"
	"github.com/Flokey82/genworldvoronoi/noise"
	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/go_gens/utils"
	"github.com/Flokey82/go_gens/vectors"
)

const (
	tecTypeFibonacci = iota
	tecTypeNoise
	tecTypeRandom
	tecTypeSphericalVoronoi
)

// generatePlates generates tectonic plates and their movement vectors.
// By default (tecTypeSphericalVoronoi), plate centers, movement vectors, and
// domain-warped boundaries are evaluated directly on the 3D unit sphere so that
// continents and mountain ranges stay consistent across mesh resolutions (10k..400k+).
func (m *Geo) generatePlates() {
	m.ResetRand()
	mesh := m.SphereMesh
	regPlate := make([]int, mesh.NumRegions)
	for i := range regPlate {
		regPlate[i] = -1
	}

	numPlates := min(m.NumPlates, m.NumPoints)
	mode := tecTypeSphericalVoronoi
	if m.GeoConfig.UseLegacyPlateGrowth {
		mode = tecTypeNoise
	}

	if mode == tecTypeSphericalVoronoi {
		m.generatePlatesSphericalVoronoi(numPlates, regPlate)
		return
	}

	// Legacy mesh-dependent seed selection.
	randRegs := m.PickRandomRegions(numPlates*2, true)
	m.Rand.Shuffle(len(randRegs), func(i, j int) {
		randRegs[i], randRegs[j] = randRegs[j], randRegs[i]
	})
	plateRegs := randRegs[:numPlates]
	vectorRegs := randRegs[numPlates:]

	switch mode {
	case tecTypeFibonacci:
		seedLatLons := make([][2]float64, numPlates)
		for i, r := range plateRegs {
			seedLatLons[i] = m.LatLon[r]
		}
		s := genfibonaccisphere.NewSphereWithContinents(seedLatLons, 12345)

		for n := 0; n < m.NumRegions; n++ {
			idx := s.FindIndexToPoint(m.LatLon[n][0], m.LatLon[n][1])
			regPlate[n] = plateRegs[idx]
		}
	case tecTypeNoise:
		// To add variety, use a random search instead of a breadth first
		// search. The frontier of elements to be expanded is still
		// queue[queue_out ... queue.length-1], but pick a random element
		// to pop instead of the earliest one. Do this by swapping
		// queue[pos] and queue[queue_out].
		outReg := make([]int, 0, 6)

		// Set up a new noise generator.
		noise := noise.NewNoise(5, 2.0/3.0, m.Seed)

		// Use a priority queue with noise value and distance to seed point as priority.
		var queue AscPriorityQueue
		heap.Init(&queue)

		plateRegionCount := make(map[int]int)
		// Initialize the queue with the seed regions.
		// TODO: Start with the noise value of the true LAT/LON coordinates of the seed regions
		// (the lat/lon that we used initially to find the closest region).
		for _, r := range plateRegs {
			heap.Push(&queue, &QueueEntry{
				Destination: r,
				Score:       0,
				Origin:      r,
			})
		}

		// Work through the queue.
		for queue.Len() > 0 {
			// Pop the region with the highest priority.
			currentItem := heap.Pop(&queue).(*QueueEntry)
			currentReg := currentItem.Destination

			// If the region is already assigned to a plate, skip it.
			if regPlate[currentReg] != -1 {
				continue
			}

			// Assign the region to the current plate.
			regPlate[currentReg] = currentItem.Origin
			plateRegionCount[currentItem.Origin]++

			// Get the Neighbors of the current region.
			outReg = mesh.R_circulate_r(outReg, currentReg)

			// Iterate through the neighbors.
			for _, nbReg := range outReg {
				// If the neighbor is already assigned to a plate, skip it.
				if regPlate[nbReg] != -1 {
					continue
				}

				// Calculate the priority of the neighbor.
				// The priority is the distance to the seed point plus some noise.
				// This is to ensure that the plate growth is not uniform.
				score := noise.Eval3(m.XYZ[3*nbReg], m.XYZ[3*nbReg+1], m.XYZ[3*nbReg+2])
				score *= float64(plateRegionCount[currentItem.Origin])
				// score *= m.GetDistance(currentItem.Origin, nbReg)

				// Push the neighbor onto the queue.
				heap.Push(&queue, &QueueEntry{
					Destination: nbReg,
					Score:       score,
					Origin:      currentItem.Origin,
				})
			}
		}
	case tecTypeRandom:
		outReg := make([]int, 0, 6)

		// Assign seed regions to plates.
		var queue []int
		for _, r := range plateRegs {
			queue = append(queue, r)
			regPlate[r] = r
		}

		// TODO: How can we make the growth consistent across different mesh resolutions?
		for queueOut := 0; queueOut < len(queue); queueOut++ {
			pos := queueOut + m.Rand.Intn(len(queue)-queueOut)
			currentReg := queue[pos]
			queue[pos] = queue[queueOut]
			outReg = mesh.R_circulate_r(outReg, currentReg)
			for _, nbReg := range outReg {
				if regPlate[nbReg] == -1 {
					regPlate[nbReg] = regPlate[currentReg]
					queue = append(queue, nbReg)
				}
			}
		}
	}

	// Assign a random movement vector for each plate
	// and normalize it.
	// TODO: Use raw lat/lon to calculate the plate vectors.
	regXYZ := m.XYZ
	plateVectors := make([]vectors.Vec3, mesh.NumRegions)
	for i, centerReg := range plateRegs {
		// Get the random region that we use to calculate the vector.
		distReg := vectorRegs[i]

		// Get the vector from the center region to the random region.
		p0 := various.ConvToVec3(regXYZ[3*centerReg : 3*centerReg+3])
		p1 := various.ConvToVec3(regXYZ[3*distReg : 3*distReg+3])
		plateVectors[centerReg] = vectors.Sub3(p1, p0).Normalize()
	}

	m.PlateRegs = plateRegs
	m.RegionToPlate = regPlate
	m.PlateToVector = plateVectors
}

// sphericalPlateField stores the analytical 3D domain-warped Voronoi plate
// parameters so boundary normals and convergence velocities can be evaluated
// continuously on the unit sphere without Voronoi edge-angle aliasing.
type sphericalPlateField struct {
	seeds        []vectors.Vec3
	weights      []float64
	plateRegToK  map[int]int
	warpMacro    *noise.Noise
	warpMeso     *noise.Noise
	freqMacro    float64
	ampMacro     float64
	freqMeso     float64
	ampMeso      float64
}

func (pf *sphericalPlateField) warp(px, py, pz float64) (qx, qy, qz float64) {
	fm, am := pf.freqMacro, pf.ampMacro
	fs, as := pf.freqMeso, pf.ampMeso
	wx1 := pf.warpMacro.Eval3(px*fm, py*fm, pz*fm)
	wy1 := pf.warpMacro.Eval3(px*fm+31.7, py*fm-12.3, pz*fm+5.1)
	wz1 := pf.warpMacro.Eval3(px*fm-19.4, py*fm+47.3, pz*fm-8.9)

	wx2 := pf.warpMeso.Eval3(px*fs+11.3, py*fs-7.1, pz*fs+23.9)
	wy2 := pf.warpMeso.Eval3(px*fs-29.2, py*fs+17.4, pz*fs-4.6)
	wz2 := pf.warpMeso.Eval3(px*fs+41.8, py*fs+3.5, pz*fs-37.2)

	qx = px + am*wx1 + as*wx2
	qy = py + am*wy1 + as*wy2
	qz = pz + am*wz1 + as*wz2
	invLen := 1.0 / math.Sqrt(qx*qx+qy*qy+qz*qz)
	return qx * invLen, qy * invLen, qz * invLen
}

// boundaryNormal returns the analytical unit tangent normal pointing from plate pA
// toward plate pB at unit-sphere point pos, independent of mesh discretization.
func (pf *sphericalPlateField) boundaryNormal(pos vectors.Vec3, pA, pB int) (vectors.Vec3, bool) {
	kA, okA := pf.plateRegToK[pA]
	kB, okB := pf.plateRegToK[pB]
	if !okA || !okB {
		return vectors.Vec3{}, false
	}
	// Build orthonormal tangent basis (e1, e2) at pos.
	ref := vectors.Vec3{X: 0, Y: 0, Z: 1}
	if math.Abs(pos.Z) > 0.9 {
		ref = vectors.Vec3{X: 1, Y: 0, Z: 0}
	}
	e1 := pos.Cross(ref).Normalize()
	e2 := pos.Cross(e1).Normalize()

	evalDiff := func(p vectors.Vec3) float64 {
		p = p.Normalize()
		qx, qy, qz := pf.warp(p.X, p.Y, p.Z)
		sA, sB := pf.seeds[kA], pf.seeds[kB]
		dA := math.Sqrt((qx-sA.X)*(qx-sA.X)+(qy-sA.Y)*(qy-sA.Y)+(qz-sA.Z)*(qz-sA.Z)) * pf.weights[kA]
		dB := math.Sqrt((qx-sB.X)*(qx-sB.X)+(qy-sB.Y)*(qy-sB.Y)+(qz-sB.Z)*(qz-sB.Z)) * pf.weights[kB]
		return dA - dB // <0 in plate A, >0 in plate B
	}

	const eps = 0.015
	g1 := evalDiff(vectors.Add3(pos, e1.Mul(eps))) - evalDiff(vectors.Sub3(pos, e1.Mul(eps)))
	g2 := evalDiff(vectors.Add3(pos, e2.Mul(eps))) - evalDiff(vectors.Sub3(pos, e2.Mul(eps)))
	grad := vectors.Add3(e1.Mul(g1), e2.Mul(g2))
	if grad.Len() < 1e-9 {
		return vectors.Vec3{}, false
	}
	return grad.Normalize(), true
}

// generatePlatesSphericalVoronoi assigns every Voronoi region to a tectonic plate
// via 3D domain-warped spherical Voronoi cells seeded purely on the unit sphere.
// Because plate seeds, movement vectors, and warp noise depend only on (Seed, x, y, z)
// and never on mesh region indices or neighbor-hop counts, landmasses stay stable
// across arbitrary mesh resolutions (10k..400k+ regions).
func (m *Geo) generatePlatesSphericalVoronoi(numPlates int, regPlate []int) {
	rng := rand.New(rand.NewSource(m.Seed ^ 0x51a7e5))
	numRegions := m.SphereMesh.NumRegions
	xyz := m.XYZ

	// Sample well-distributed major/medium plate centers (~68%) on the unit sphere,
	// then wedge minor microplates (~32%, analogous to Arabia, Caribbean, Nazca,
	// Adriatic, Philippines) directly along the margins between nearby major plates
	// to create organic peninsulas, straits, inland seas, and intricate borders.
	seeds := make([]vectors.Vec3, numPlates)
	vecs := make([]vectors.Vec3, numPlates)
	weights := make([]float64, numPlates)

	nMain := numPlates
	if numPlates >= 8 {
		nMain = int(math.Round(float64(numPlates) * 0.68))
		if nMain < 5 {
			nMain = 5
		}
	}

	makeTangentVel := func(s vectors.Vec3) vectors.Vec3 {
		rx, ry, rz := rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()
		rawV := vectors.Vec3{X: rx, Y: ry, Z: rz}
		dot := vectors.Dot3(rawV, s)
		tangent := vectors.Sub3(rawV, s.Mul(dot))
		if tangent.Len() < 1e-6 {
			tangent = vectors.Vec3{X: -s.Y, Y: s.X, Z: 0}
		}
		return tangent.Normalize()
	}

	goldenAngle := math.Pi * (3.0 - math.Sqrt(5.0))
	for k := 0; k < nMain; k++ {
		z := 1.0 - 2.0*(float64(k)+0.5)/float64(nMain)
		rad := math.Sqrt(math.Max(0, 1.0-z*z))
		theta := goldenAngle*float64(k) + (rng.Float64()-0.5)*1.1
		sx := rad*math.Cos(theta) + (rng.Float64()-0.5)*0.35
		sy := rad*math.Sin(theta) + (rng.Float64()-0.5)*0.35
		sz := z + (rng.Float64()-0.5)*0.35
		s := vectors.Vec3{X: sx, Y: sy, Z: sz}.Normalize()
		seeds[k] = s
		vecs[k] = makeTangentVel(s)

		// Mix of large major plates (~40%) and medium plates (~60%).
		if float64(k)/float64(nMain) < 0.40 {
			weights[k] = 0.68 + rng.Float64()*0.18
		} else {
			weights[k] = 0.90 + rng.Float64()*0.18
		}
	}

	// Collect candidate neighboring major-plate pairs to host margin microplates.
	type platePair struct{ a, b int }
	var pairs []platePair
	for a := 0; a < nMain; a++ {
		for b := a + 1; b < nMain; b++ {
			if vectors.Dist3(seeds[a], seeds[b]) < 1.35 {
				pairs = append(pairs, platePair{a, b})
			}
		}
	}
	rng.Shuffle(len(pairs), func(i, j int) { pairs[i], pairs[j] = pairs[j], pairs[i] })

	for k := nMain; k < numPlates; k++ {
		var s vectors.Vec3
		if len(pairs) > 0 {
			pr := pairs[(k-nMain)%len(pairs)]
			// Place microplate near the margin midpoint between two adjacent major plates.
			t := 0.35 + rng.Float64()*0.30
			mid := vectors.Add3(seeds[pr.a].Mul(t), seeds[pr.b].Mul(1.0-t))
			// Add small tangential jitter along the seam.
			mid.X += (rng.Float64() - 0.5) * 0.16
			mid.Y += (rng.Float64() - 0.5) * 0.16
			mid.Z += (rng.Float64() - 0.5) * 0.16
			s = mid.Normalize()
		} else {
			s = vectors.Vec3{X: rng.NormFloat64(), Y: rng.NormFloat64(), Z: rng.NormFloat64()}.Normalize()
		}
		seeds[k] = s
		vecs[k] = makeTangentVel(s)
		// Slightly higher weight gives a compact microplate footprint wedged along the margin.
		weights[k] = 1.16 + rng.Float64()*0.22
	}

	// Shuffle seed order deterministically so ocean/continent assignment is spatially unbiased.
	perm := rng.Perm(numPlates)
	sShuf := make([]vectors.Vec3, numPlates)
	vShuf := make([]vectors.Vec3, numPlates)
	wShuf := make([]float64, numPlates)
	for i, p := range perm {
		sShuf[i] = seeds[p]
		vShuf[i] = vecs[p]
		wShuf[i] = weights[p]
	}
	seeds, vecs, weights = sShuf, vShuf, wShuf

	// 2-stage zero-mean 3D domain warp noise (evaluated strictly on unit-sphere xyz ->
	// resolution-invariant). Note: opensimplex.NewNormalized Eval3 is already zero-mean
	// in [-1, 1], so we apply it directly without shifting.
	pf := &sphericalPlateField{
		seeds:     seeds,
		weights:   weights,
		warpMacro: noise.NewNoise(3, 0.55, m.Seed+7919),
		warpMeso:  noise.NewNoise(3, 0.55, m.Seed+15401),
		freqMacro: 1.4,
		ampMacro:  0.44,
		freqMeso:  3.8,
		ampMeso:   0.14,
	}

	regPlateIdx := make([]int, numRegions)
	various.KickOffChunkWorkers(numRegions, func(start, end int) {
		for r := start; r < end; r++ {
			px, py, pz := xyz[3*r], xyz[3*r+1], xyz[3*r+2]
			qx, qy, qz := pf.warp(px, py, pz)

			bestK := 0
			bestScore := math.Inf(1)
			for k := 0; k < numPlates; k++ {
				dx := qx - seeds[k].X
				dy := qy - seeds[k].Y
				dz := qz - seeds[k].Z
				sc := math.Sqrt(dx*dx+dy*dy+dz*dz) * weights[k]
				if sc < bestScore {
					bestScore = sc
					bestK = k
				}
			}
			regPlateIdx[r] = bestK
		}
	})

	// Pick each plate's representative region ID from among the regions that actually
	// belong to that plate (closest to seeds[k]), avoiding orphan 1-pixel seed islands
	// inside other plates after domain warping.
	plateRegs := make([]int, numPlates)
	bestDist := make([]float64, numPlates)
	for k := 0; k < numPlates; k++ {
		plateRegs[k] = -1
		bestDist[k] = math.Inf(1)
	}
	for r := 0; r < numRegions; r++ {
		k := regPlateIdx[r]
		s := seeds[k]
		dx := xyz[3*r] - s.X
		dy := xyz[3*r+1] - s.Y
		dz := xyz[3*r+2] - s.Z
		d2 := dx*dx + dy*dy + dz*dz
		if d2 < bestDist[k] {
			bestDist[k] = d2
			plateRegs[k] = r
		}
	}
	// Fallback only if a plate has zero cells on a very coarse mesh.
	used := make(map[int]bool, numPlates)
	for _, pr := range plateRegs {
		if pr >= 0 {
			used[pr] = true
		}
	}
	for k := 0; k < numPlates; k++ {
		if plateRegs[k] >= 0 {
			continue
		}
		s := seeds[k]
		bestR := 0
		bestD := math.Inf(1)
		for r := 0; r < numRegions; r++ {
			if used[r] {
				continue
			}
			dx := xyz[3*r] - s.X
			dy := xyz[3*r+1] - s.Y
			dz := xyz[3*r+2] - s.Z
			d2 := dx*dx + dy*dy + dz*dz
			if d2 < bestD {
				bestD = d2
				bestR = r
			}
		}
		plateRegs[k] = bestR
		used[bestR] = true
	}

	for r := 0; r < numRegions; r++ {
		regPlate[r] = plateRegs[regPlateIdx[r]]
	}

	plateVectors := make([]vectors.Vec3, numRegions)
	pf.plateRegToK = make(map[int]int, numPlates)
	for k, pr := range plateRegs {
		plateVectors[pr] = vecs[k]
		pf.plateRegToK[pr] = k
	}

	m.PlateRegs = plateRegs
	m.RegionToPlate = regPlate
	m.PlateToVector = plateVectors
	m.plateField = pf
}

// assignOceanPlates randomly assigns approx. 50% of the plates as ocean plates.
func (m *Geo) assignOceanPlates() {
	m.ResetRand()
	m.PlateIsOcean = make(map[int]bool)
	if m.GeoConfig.OceanPlatesAltSelection {
		numOceanPlates := int(math.Ceil(float64(m.NumPlates) * m.GeoConfig.OceanPlatesFraction))
		for i, idx := range m.Rand.Perm(len(m.PlateRegs)) {
			if i >= numOceanPlates {
				break
			}
			// TODO: either make tiny plates non-ocean, or make sure tiny plates don't create seeds for rivers
			m.PlateIsOcean[m.PlateRegs[idx]] = true
		}
	} else {
		for _, r := range m.PlateRegs {
			if m.Rand.Float64() < m.GeoConfig.OceanPlatesFraction {
				// TODO: either make tiny plates non-ocean, or make sure tiny plates don't create seeds for rivers
				m.PlateIsOcean[r] = true
			}
		}
	}
}

// Calculate the collision measure, which is the amount
// that any neighbor's plate vector is pushing against
// the current plate vector.
const collisionThreshold = 0.75

// findCollisions iterates through all regions and finds the regions whose neighbor points
// belong to a different plate. This subset of points is than moved using their respective
// tectonic plate vector and if they approach each other to an extent where they exceed the
// collision threshold, a collision is noted. Depending on the type of plates involved in a
// collision, they produce certain effects like forming a coastline, mountains, etc.
//
// FIXME: The smaller the distance of the cells, the more likely a plate moves past the neighbor plate.
// This causes all kinds of issues.
func (m *Geo) findCollisions() ([]int, []int, []int, map[int]float64) {
	// Use either the largest or smallest compression value.
	useLargestCompression := true

	plateIsOcean := m.PlateIsOcean
	regPlate := m.RegionToPlate
	plateVectors := m.PlateToVector
	numRegions := m.SphereMesh.NumRegions
	compressionReg := make(map[int]float64)

	// Initialize the compression measure to either the largest or smallest
	// possible float64 value.
	inf := math.Inf(1)
	if useLargestCompression {
		inf = math.Inf(-1)
	}

	// For each region, compute the analytical convergence velocity along the
	// boundary normal with any adjacent region on a different plate. This is
	// completely dimensionless and independent of Voronoi cell spacing.
	var mountainRegs, coastlineRegs, oceanRegs []int
	rOut := make([]int, 0, 6)
	var bestReg int
	var bestCompression float64
	for currentReg := 0; currentReg < numRegions; currentReg++ {
		bestCompression = inf
		bestReg = -1
		rOut = m.SphereMesh.R_circulate_r(rOut, currentReg)
		for _, nbReg := range rOut {
			if regPlate[currentReg] != regPlate[nbReg] {
				currentPos := various.ConvToVec3(m.XYZ[3*currentReg : 3*currentReg+3])
				neighborPos := various.ConvToVec3(m.XYZ[3*nbReg : 3*nbReg+3])

				// Analytical relative convergence velocity along the boundary normal:
				// positive when the two plates push toward each other, negative when diverging.
				dir := vectors.Sub3(neighborPos, currentPos).Normalize()
				relVel := vectors.Sub3(plateVectors[regPlate[currentReg]], plateVectors[regPlate[nbReg]])
				compression := vectors.Dot3(relVel, dir)

				compressionReg[nbReg] += compression

				if (compression > bestCompression) == useLargestCompression {
					bestReg = nbReg
					bestCompression = compression
				}
			}
		}

		// Check if we have a ocean region.
		if m.RegionToPlate[currentReg] == currentReg && m.PlateIsOcean[currentReg] {
			oceanRegs = append(oceanRegs, currentReg)
		}

		// Check if we have a collision candidate.
		if bestReg == -1 {
			continue
		}

		compressionReg[currentReg] = bestCompression

		// bestCompression is the dimensionless relative convergence speed in [-2, +2].
		collided := bestCompression > collisionThreshold

		enablePlateCheck := true
		if enablePlateCheck {
			currentPlate := m.RegionToPlate[currentReg]
			bestPlate := m.RegionToPlate[bestReg]
			if plateIsOcean[currentPlate] && plateIsOcean[bestPlate] {
				// If both plates are ocean plates and they collide, a coastline is produced.
				if collided {
					coastlineRegs = append(coastlineRegs, currentReg)
				}
			} else if !plateIsOcean[currentPlate] && !plateIsOcean[bestPlate] {
				// If both plates are non-ocean plates and they collide, mountains are formed.
				if collided {
					mountainRegs = append(mountainRegs, currentReg)
				}
			} else {
				// If the plates are of different types, a collision results in a mountain and
				// drifting apart results in a coastline being defined.
				if collided {
					// If one plate is ocean, mountains only fold up on the non-ocean plate.
					if !plateIsOcean[currentPlate] {
						mountainRegs = append(mountainRegs, currentReg)
					}
				} else {
					// This is incorrect, since can't be certain that we are drifting apart
					// without checking if we have actually a negative compression.
					// I leave this in here, because it just looks cool.
					coastlineRegs = append(coastlineRegs, currentReg)
				}
			}
		} else {
			// If both plates collide, mountains are formed.
			if collided {
				mountainRegs = append(mountainRegs, currentReg)
			}
		}
	}
	return mountainRegs, coastlineRegs, oceanRegs, compressionReg
}

// PropagateCompression propagates plate boundary compression values across the
// sphere using deterministic physical-distance Dijkstra with exponential decay
// (~900 km e-folding length), making tectonic stress fields resolution-independent.
func (m *BaseObject) PropagateCompression(compression map[int]float64) []float64 {
	numRegions := m.SphereMesh.NumRegions
	xyz := m.XYZ
	cmp := make([]float64, numRegions)
	if len(compression) == 0 {
		return cmp
	}

	// Normalize boundary seed compression values to [-1, 1].
	var minSeed, maxSeed float64
	for _, c := range compression {
		if c < minSeed {
			minSeed = c
		}
		if c > maxSeed {
			maxSeed = c
		}
	}

	dist := make([]float64, numRegions)
	seedVal := make([]float64, numRegions)
	inf := math.Inf(1)
	for i := range dist {
		dist[i] = inf
	}

	cmpSeeds := make([]int, 0, len(compression))
	for r := range compression {
		cmpSeeds = append(cmpSeeds, r)
	}
	sort.Ints(cmpSeeds)

	pq := make(AscPriorityQueue, 0, len(cmpSeeds)*2)
	for _, r := range cmpSeeds {
		v := compression[r]
		if v > 0 && maxSeed > 0 {
			v /= maxSeed
		} else if v < 0 && minSeed < 0 {
			v /= math.Abs(minSeed)
		}
		dist[r] = 0
		seedVal[r] = v
		pq = append(pq, &QueueEntry{
			Destination: r,
			Score:       0,
		})
	}
	heap.Init(&pq)

	outRegs := make([]int, 0, 8)
	for pq.Len() > 0 {
		item := heap.Pop(&pq).(*QueueEntry)
		cur := item.Destination
		curDist := item.Score
		if curDist > dist[cur] {
			continue
		}
		cx, cy, cz := xyz[3*cur], xyz[3*cur+1], xyz[3*cur+2]
		for _, nb := range m.SphereMesh.R_circulate_r(outRegs, cur) {
			dx := xyz[3*nb] - cx
			dy := xyz[3*nb+1] - cy
			dz := xyz[3*nb+2] - cz
			nd := curDist + math.Sqrt(dx*dx+dy*dy+dz*dz)
			if nd < dist[nb] {
				dist[nb] = nd
				seedVal[nb] = seedVal[cur]
				heap.Push(&pq, &QueueEntry{
					Destination: nb,
					Score:       nd,
				})
			}
		}
	}

	// Exponential decay over physical angular distance (~0.14 rad ≈ 890 km).
	const decayRad = 0.14
	for r := 0; r < numRegions; r++ {
		if !math.IsInf(dist[r], 1) {
			v := seedVal[r] * math.Exp(-dist[r]/decayRad)
			cmp[r] = v * math.Abs(v)
		}
	}
	return cmp
}

// assignRegionElevation finds collisions between plate regions and assigns
// elevation for each point on the sphere accordingly, which will result in
// mountains, coastlines, etc.
// To ensure variation, opensimplex noise is used to break up any uniformity.
func (m *Geo) assignRegionElevation() {
	// TODO: Use collision values to determine intensity of generated landscape features.
	m.Mountain_r, m.Coastline_r, m.Ocean_r, m.RegionCompression = m.findCollisions()

	// Sort mountains by compression.
	sort.Slice(m.Mountain_r, func(i, j int) bool {
		return m.RegionCompression[m.Mountain_r[i]] > m.RegionCompression[m.Mountain_r[j]]
	})

	// Take note of all mountains and place volcanoes spaced across highest-compression
	// subduction/collision zones (at least ~0.12 rad ≈ 760 km apart so volcanoes
	// don't clump onto adjacent cells at high mesh resolutions).
	var volcCoords [][3]float64
	const minVolcDist2 = 0.12 * 0.12
	for _, r := range m.Mountain_r {
		m.RegionIsMountain[r] = true
		if len(volcCoords) < m.NumVolcanoes {
			x, y, z := m.XYZ[3*r], m.XYZ[3*r+1], m.XYZ[3*r+2]
			tooClose := false
			for _, vc := range volcCoords {
				dx, dy, dz := x-vc[0], y-vc[1], z-vc[2]
				if dx*dx+dy*dy+dz*dz < minVolcDist2 {
					tooClose = true
					break
				}
			}
			if !tooClose {
				m.RegionIsVolcano[r] = true
				volcCoords = append(volcCoords, [3]float64{x, y, z})
			}
		}
	}

	// Propagate the compression values.
	m.Compression = m.PropagateCompression(m.RegionCompression)

	if m.GeoConfig.UseLegacyPlateGrowth {
		m.assignRegionElevationLegacy()
		return
	}

	m.assignRegionElevationTectonic()
}

// evalRidged3 evaluates a 3D ridged multifractal noise in [0, 1] for sharp
// tectonic mountain crests, valleys, and passes.
func evalRidged3(n *noise.Noise, x, y, z float64) float64 {
	var sum, weight, norm float64
	weight = 1.0
	amp := 1.0
	freq := 1.0
	for oct := 0; oct < n.Octaves; oct++ {
		v := 1.0 - math.Abs(n.OS.Eval3(x*freq, y*freq, z*freq))
		v *= v
		v *= weight
		weight = math.Max(0.25, math.Min(1.0, v*1.8))
		sum += v * amp
		norm += amp
		amp *= n.Persistence
		freq *= 2.05
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// propagateWeightedField runs a deterministic physical-distance Dijkstra from
// seedStrengths (region -> strength) returning both shortest angular distance
// (radians) and the originating seed strength at every region.
// If seedInitDist is non-nil, each seed starts at seedInitDist[r] (e.g., half the
// cross-boundary edge length) so distances from plate boundaries stay unbiased
// across mesh resolutions.
func (m *BaseObject) propagateWeightedField(seedStrengths map[int]float64, seedInitDist map[int]float64) (dist []float64, strength []float64) {
	numRegions := m.SphereMesh.NumRegions
	xyz := m.XYZ
	inf := math.Inf(1)
	dist = make([]float64, numRegions)
	strength = make([]float64, numRegions)
	for i := range dist {
		dist[i] = inf
	}
	if len(seedStrengths) == 0 {
		return dist, strength
	}

	seeds := make([]int, 0, len(seedStrengths))
	for r := range seedStrengths {
		seeds = append(seeds, r)
	}
	sort.Ints(seeds)

	pq := make(AscPriorityQueue, 0, len(seeds)*2)
	for _, r := range seeds {
		d0 := 0.0
		if seedInitDist != nil {
			d0 = seedInitDist[r]
		}
		dist[r] = d0
		strength[r] = seedStrengths[r]
		pq = append(pq, &QueueEntry{Destination: r, Score: d0})
	}
	heap.Init(&pq)

	outRegs := make([]int, 0, 8)
	for pq.Len() > 0 {
		item := heap.Pop(&pq).(*QueueEntry)
		cur := item.Destination
		curDist := item.Score
		if curDist > dist[cur] {
			continue
		}
		cx, cy, cz := xyz[3*cur], xyz[3*cur+1], xyz[3*cur+2]
		for _, nb := range m.SphereMesh.R_circulate_r(outRegs, cur) {
			dx := xyz[3*nb] - cx
			dy := xyz[3*nb+1] - cy
			dz := xyz[3*nb+2] - cz
			nd := curDist + math.Sqrt(dx*dx+dy*dy+dz*dz)
			if nd < dist[nb] {
				dist[nb] = nd
				strength[nb] = strength[cur]
				heap.Push(&pq, &QueueEntry{Destination: nb, Score: nd})
			}
		}
	}
	return dist, strength
}

// assignRegionElevationTectonic builds organic, resolution-invariant planetary
// topography from physical tectonic boundary features + additive multi-scale 3D
// fractal coastline sculpting:
//   - Smooth continental shelves across continent–ocean margins
//   - Ridged multifractal mountain chains & plateaus along convergent land zones
//   - Deep subduction trenches + noise-broken volcanic island arcs on ocean collisions
//   - Submerged mid-ocean ridges & continental rift valleys on divergent seams
//   - Additive 3D fBm coastline carving (peninsulas, bays, inland seas, archipelagos)
func (m *Geo) assignRegionElevationTectonic() {
	numRegions := m.SphereMesh.NumRegions
	xyz := m.XYZ
	regPlate := m.RegionToPlate
	plateIsOcean := m.PlateIsOcean
	plateVecs := m.PlateToVector

	// 1. Classify physical plate boundary segments by crust types and relative velocity.
	//    Initialize each boundary seed at half the cross-boundary edge length (distance
	//    from cell center to the Voronoi plate seam) so physical distances stay strictly
	//    unbiased across 10k..400k+ meshes.
	marginSeeds := make(map[int]float64)     // Ocean-continent passive/active margins
	boundaryOffset := make(map[int]float64)  // Half-edge distance to plate seam
	landConvSeeds := make(map[int]float64)   // Mountain belts (continent-continent & ocean-continent)
	trenchSeeds := make(map[int]float64)     // Oceanic subduction trenches
	islandArcSeeds := make(map[int]float64)  // Ocean-ocean volcanic island arcs
	oceanRidgeSeeds := make(map[int]float64) // Submerged mid-ocean spreading ridges
	landRiftSeeds := make(map[int]float64)   // Continental rift valleys

	outRegs := make([]int, 0, 8)
	for r := 0; r < numRegions; r++ {
		pA := regPlate[r]
		oceanA := plateIsOcean[pA]
		nbs := m.SphereMesh.R_circulate_r(outRegs, r)
		var maxConv, minConv float64
		var hasDiffPlate, hasOceanLandMargin, convWithLand, convWithOcean, divWithLand, divWithOcean bool
		minBoundaryHalfDist := math.Inf(1)

		posA := various.ConvToVec3(xyz[3*r : 3*r+3])
		for _, nb := range nbs {
			pB := regPlate[nb]
			if pA == pB {
				continue
			}
			hasDiffPlate = true
			oceanB := plateIsOcean[pB]
			if oceanA != oceanB {
				hasOceanLandMargin = true
			}
			posB := various.ConvToVec3(xyz[3*nb : 3*nb+3])
			diff := vectors.Sub3(posB, posA)
			edgeLen := diff.Len()
			if 0.5*edgeLen < minBoundaryHalfDist {
				minBoundaryHalfDist = 0.5 * edgeLen
			}
			dir := diff.Normalize()
			if m.plateField != nil {
				if anaDir, ok := m.plateField.boundaryNormal(posA, pA, pB); ok {
					dir = anaDir
				}
			}
			comp := vectors.Dot3(vectors.Sub3(plateVecs[pA], plateVecs[pB]), dir)
			if comp > maxConv {
				maxConv = comp
			}
			if comp < minConv {
				minConv = comp
			}
			if comp > 0.30 {
				if oceanB {
					convWithOcean = true
				} else {
					convWithLand = true
				}
			}
			if comp < -0.30 {
				if oceanB {
					divWithOcean = true
				} else {
					divWithLand = true
				}
			}
		}
		if !hasDiffPlate {
			continue
		}
		if !math.IsInf(minBoundaryHalfDist, 1) {
			boundaryOffset[r] = minBoundaryHalfDist
		}
		if hasOceanLandMargin {
			marginSeeds[r] = 1.0
		}

		// Convergent boundary classification.
		if maxConv > 0.30 {
			normStr := math.Min(1.0, (maxConv-0.25)/1.15)
			if !oceanA {
				// Continent-continent (Himalayan) is taller/broader than ocean-continent (Andean).
				if convWithLand {
					landConvSeeds[r] = normStr
				} else if convWithOcean {
					landConvSeeds[r] = 0.75 * normStr
				}
			} else {
				// Oceanic subduction trench alongside any convergent oceanic margin.
				trenchSeeds[r] = normStr
				// Ocean-ocean collision forms volcanic island arcs on the higher plate ID side.
				if convWithOcean && !convWithLand {
					islandArcSeeds[r] = normStr
				}
			}
		}

		// Divergent boundary classification.
		if minConv < -0.30 {
			normStr := math.Min(1.0, (-minConv-0.25)/1.15)
			if oceanA && divWithOcean {
				oceanRidgeSeeds[r] = normStr
			} else if !oceanA && divWithLand {
				landRiftSeeds[r] = normStr
			}
		}
	}

	// 2. Compute deterministic, unbiased physical-distance fields (in radians) from each boundary class.
	distMargin, _ := m.propagateWeightedField(marginSeeds, boundaryOffset)
	distMtn, strMtn := m.propagateWeightedField(landConvSeeds, boundaryOffset)
	distTrench, strTrench := m.propagateWeightedField(trenchSeeds, boundaryOffset)
	distArc, strArc := m.propagateWeightedField(islandArcSeeds, boundaryOffset)
	distRidge, strRidge := m.propagateWeightedField(oceanRidgeSeeds, boundaryOffset)
	distRift, strRift := m.propagateWeightedField(landRiftSeeds, boundaryOffset)

	// 3. Multi-scale 3D noise generators (evaluated strictly on unit sphere xyz).
	//    Macro/meso octaves stay below the 40k Nyquist limit (~28) for cross-resolution stability,
	//    while resolution-adaptive high-frequency octaves (24..110) activate smoothly on 160k..2M
	//    meshes to carve realistic fjords, Mediterranean/Aegean-scale islands, and jagged alpine spurs!
	macroNoise := noise.NewNoise(3, 0.52, m.Seed+101)
	mesoNoise := noise.NewNoise(3, 0.52, m.Seed+202)
	fineNoise := noise.NewNoise(2, 0.50, m.Seed+303)
	ridgedNoise := noise.NewNoise(4, 0.52, m.Seed+404)
	arcNoise := noise.NewNoise(3, 0.55, m.Seed+505)
	basinNoise := noise.NewNoise(2, 0.50, m.Seed+606)
	microNoise := noise.NewNoise(3, 0.52, m.Seed+707)
	fragNoise := noise.NewNoise(3, 0.55, m.Seed+808)

	// Precompute two-epoch ancient paleo-orogenies (Appalachians/Urals) and oceanic
	// mantle-plume hotspot volcanic island & guyot seamount chains (Hawaii/Canaries/Azores).
	paleoArcs := m.buildPaleoOrogenies()
	hotspots := m.buildHotspotChains()

	// Smooth Nyquist-aware weights for high-resolution coastal/island/spur octaves.
	nyquist := 0.30 * math.Sqrt(float64(numRegions))
	hiDetailW := math.Max(0, math.Min(1, (nyquist-45.0)/65.0))
	ultraDetailW := math.Max(0, math.Min(1, (nyquist-120.0)/110.0))

	elevs := make([]float64, numRegions)
	various.KickOffChunkWorkers(numRegions, func(start, end int) {
		for r := start; r < end; r++ {
			px, py, pz := xyz[3*r], xyz[3*r+1], xyz[3*r+2]
			isOcean := plateIsOcean[regPlate[r]]

			// A. Earth-like passive continental shelves & interior sedimentary river basins:
			//    - Ocean: shallow turquoise shelf (~200-350 km) dropping down a crisp continental
			//      slope into deep abyssal plains (rather than a uniform linear gradient).
			//    - Land: low flat drainage basins (Amazon/Congo/Ganges style) with gentle interior
			//      undulation instead of uniform convex dome-shaped continents!
			dm := distMargin[r]
			if math.IsInf(dm, 1) {
				dm = 1.0
			}
			var h float64
			if isOcean {
				// Passive continental shelf smoothly transitioning from 0 at dm=0 to deep abyssal plain
				// (zero discrete step cliff on the Voronoi plate boundary!).
				shelf := -0.50 * math.Tanh(dm/0.13)
				if hiDetailW > 0 {
					// On high-res meshes (160k..2M), sharpen the continental shelf/slope break
					// while staying continuous (0.0) right at the passive margin dm=0!
					shelfDrop0 := 1.0 / (1.0 + math.Exp(0.065/0.022))
					shelfDrop := 1.0/(1.0+math.Exp(-(dm-0.065)/0.022)) - shelfDrop0
					hiShelf := -0.10*math.Tanh(dm/0.045) - 0.44*shelfDrop
					shelf = shelf*(1.0-hiDetailW) + hiShelf*hiDetailW
				}
				h = shelf
			} else {
				h = 0.28 * math.Tanh(dm/0.12)
				if hiDetailW > 0 {
					// On high-res meshes (160k..2M), carve subtle interior sedimentary river basins!
					basin := basinNoise.Eval3(px*2.8, py*2.8, pz*2.8) // [-1, 1]
					h += hiDetailW * (0.045*basin*math.Tanh(dm/0.07) - 0.04*math.Tanh(dm/0.12))
				}
			}

			// Smooth coastal foothill ramp: 0 right at an ocean-continent plate suture (dm=0),
			// reaching ~0.95 within ~150 km inland (and ~1.0 everywhere inside continental interiors)
			// so coastal cordilleras rise organically from sea level instead of shearing off as a
			// saw-tooth Voronoi cliff wall!
			marginRamp := math.Tanh(dm / 0.018)

			// B. Folded mountain ranges & high collision plateaus (Himalayas + Tibet / Andes + Altiplano).
			if !isOcean && !math.IsInf(distMtn[r], 1) {
				d := distMtn[r]
				if d < 0.36 {
					ridge := evalRidged3(ridgedNoise, px*5.2, py*5.2, pz*5.2)
					if hiDetailW > 0 {
						fineRidge := evalRidged3(microNoise, px*22.0, py*22.0, pz*22.0)
						ridge = ridge*(1.0-0.22*hiDetailW) + fineRidge*(0.22*hiDetailW)
					}
					oro := strMtn[r] * (0.64*math.Exp(-d/0.055) + 0.22*math.Exp(-d/0.115))
					h += oro * (0.35 + 0.95*ridge) * marginRamp
				}
				// Broad flat-topped high plateau behind strong continent-continent collisions (Tibet/Altiplano).
				if strMtn[r] > 0.62 && d < 0.26 {
					pStr := (strMtn[r] - 0.62) / 0.38
					pEnv := 1.0 / (1.0 + math.Exp((d-0.165)/0.032))
					pNoise := 0.80 + 0.20*macroNoise.Eval3(px*4.0, py*4.0, pz*4.0)
					h += 0.20 * pStr * pEnv * pNoise * marginRamp
				}
			}

			// B2. Ancient weathered paleo-orogenies (Appalachians / Urals / Scottish Highlands).
			if !isOcean {
				pVec := vectors.Vec3{X: px, Y: py, Z: pz}
				for i := range paleoArcs {
					arc := &paleoArcs[i]
					cdx, cdy, cdz := px-arc.center.X, py-arc.center.Y, pz-arc.center.Z
					if cdx*cdx+cdy*cdy+cdz*cdz > arc.boundSq {
						continue
					}
					d2 := distToSphereArcSq(pVec, arc.pts)
					w2 := arc.width * arc.width
					if d2 < w2*7.5 {
						fold := 0.68 + 0.32*evalRidged3(mesoNoise, px*6.8, py*6.8, pz*6.8)
						h += arc.height * math.Exp(-d2/w2) * fold * marginRamp
					}
				}
			}

			// C. Deep oceanic subduction trenches, discrete volcanic island arcs, shelf micro-islands & hotspots.
			if isOcean && !math.IsInf(distTrench[r], 1) && distTrench[r] < 0.14 {
				d := distTrench[r]
				// Offset trench axis slightly offshore (~100 km) and ramp smoothly from 0 at dm=0.
				dT := d - 0.016
				h -= 0.34 * strTrench[r] * math.Exp(-(dT*dT)/(0.022*0.022)) * math.Tanh(dm/0.014)
			}
			if isOcean && !math.IsInf(distArc[r], 1) && distArc[r] < 0.12 {
				d := distArc[r]
				// Offset island arc slightly (~200 km) behind the trench and break into
				// discrete islands via high-frequency 3D noise (like Japan / Aleutians).
				dArc := d - 0.032
				arcEnv := strArc[r] * math.Exp(-(dArc*dArc)/(0.022*0.022))
				nArc := arcNoise.Eval3(px*11.0, py*11.0, pz*11.0) // [-1, 1]
				if nArc > 0.08 {
					t := math.Min(1.0, (nArc-0.08)/0.50)
					h += 0.72 * arcEnv * t * t
				}
			}
			// C2. Rifted continental shelf fragments & coastal islands (Mallorca / Corsica / British Isles).
			if isOcean && hiDetailW > 0 && dm > 0.010 && dm < 0.125 {
				shelfEnv := math.Sin(math.Pi * (dm - 0.010) / 0.115)
				nFrag := fragNoise.Eval3(px*15.5+0.15*px, py*15.5-0.15*py, pz*15.5)
				if nFrag > 0.36 {
					t := math.Min(1.0, (nFrag-0.36)/0.42)
					h += hiDetailW * 0.42 * shelfEnv * t * t
				}
			}
			// C3. Mantle-plume hotspot volcanic island & guyot seamount chains (Hawaii / Canaries / Azores).
			if isOcean {
				for i := range hotspots {
					hs := &hotspots[i]
					dx, dy, dz := px-hs.pos.X, py-hs.pos.Y, pz-hs.pos.Z
					d2 := dx*dx + dy*dy + dz*dz
					r2 := hs.radius * hs.radius
					if d2 < r2*7.5 {
						flank := 0.80 + 0.20*fineNoise.Eval3(px*26.0, py*26.0, pz*26.0)
						h += hs.height * math.Exp(-d2/r2) * flank
					}
				}
			}

			// D. Divergent features: sqrt(age)-subsiding mid-ocean ridges with Atlantic-style
			//    transform fracture zones, plus continental rift valleys with raised shoulders.
			if isOcean && !math.IsInf(distRidge[r], 1) && distRidge[r] < 0.46 {
				d := distRidge[r]
				ageFrac := math.Sqrt(d / 0.46)
				ridgeLift := 0.22 * strRidge[r] * math.Max(0, 1.0-ageFrac)
				nRidge := 0.78 + 0.38*fineNoise.Eval3(px*9.0, py*9.0, pz*9.0)
				if hiDetailW > 0 {
					// Transform-fault fracture-zone scars cutting across the spreading ridge flanks.
					pv := plateVecs[regPlate[r]]
					proj := px*pv.Y - py*pv.X + pz*(pv.X-pv.Y)*0.5
					fracture := math.Sin(proj*46.0 + 3.2*fineNoise.Eval3(px*8.0, py*8.0, pz*8.0))
					ridgeLift += 0.026 * hiDetailW * strRidge[r] * math.Exp(-d/0.22) * fracture
					nRidge += 0.20 * hiDetailW * microNoise.Eval3(px*28.0, py*28.0, pz*28.0)
				}
				h += ridgeLift * nRidge
			}
			if !isOcean && !math.IsInf(distRift[r], 1) && distRift[r] < 0.18 {
				d := distRift[r]
				// Carve central rift valley (~200 km) with modest uplifted rift shoulders.
				h -= 0.28 * strRift[r] * math.Exp(-(d*d)/(0.028*0.028))
				dShoulder := d - 0.055
				h += 0.08 * strRift[r] * math.Exp(-(dShoulder*dShoulder)/(0.030*0.030))
			}

			// E. Additive multi-scale 3D fractal coastline & terrain sculpting:
			//    domain-warped fBm moves the elev=0 shoreline organically to form jagged
			//    peninsulas, bays, fjords, inland seas, and coastal archipelagos (Mallorca/Aegean scale at 1M-2M!).
			nMacro := macroNoise.Eval3(px*2.2, py*2.2, pz*2.2)
			wShift := 0.22 * nMacro
			nMeso := mesoNoise.Eval3(px*5.2+wShift, py*5.2-wShift, pz*5.2+wShift)
			nFine := fineNoise.Eval3(px*11.5, py*11.5, pz*11.5)

			// Strongest fractal carving near continental margins/shelves, gentler on deep abyssal plains.
			coastFactor := 1.0
			if isOcean && dm > 0.18 {
				coastFactor = 0.55
			}
			h += coastFactor * (0.40*nMacro + 0.24*nMeso + 0.08*nFine)

			if hiDetailW > 0 {
				// Resolution-adaptive fine coastal islands, fjords & valley corrugations (24..54 rad^-1).
				nHi := microNoise.Eval3(px*25.0+wShift*0.4, py*25.0-wShift*0.4, pz*25.0)
				h += coastFactor * hiDetailW * 0.048 * nHi
			}
			if ultraDetailW > 0 {
				// Ultra-fine 1M-2M micro-islands, capes, and rocky headlands (~60 rad^-1).
				nUltra := microNoise.Eval3(px*58.0, py*58.0, pz*58.0)
				h += coastFactor * ultraDetailW * 0.022 * nUltra
			}

			elevs[r] = h
		}
	})

	// 4. Calibrate sea level to a resolution-invariant ocean quantile derived from
	//    OceanPlatesFraction (0.50 -> ~58% ocean, 0.65 -> ~68% ocean like Earth).
	targetOcean := 0.58 + 0.67*(m.GeoConfig.OceanPlatesFraction-0.50)
	if targetOcean < 0.30 {
		targetOcean = 0.30
	} else if targetOcean > 0.85 {
		targetOcean = 0.85
	}
	sorted := make([]float64, numRegions)
	copy(sorted, elevs)
	sort.Float64s(sorted)
	qIdx := int(targetOcean * float64(numRegions-1))
	seaLevel := sorted[qIdx]
	for r := range elevs {
		elevs[r] -= seaLevel
	}

	// 5. Normalize to [-1, 1] and apply realistic hypsometric curve on land so broad
	//    lowland plains and dramatic mountain peaks both read cleanly.
	if m.GeoConfig.NormalizeElevation {
		minE, maxE := utils.MinMax(elevs)
		for r := range elevs {
			if elevs[r] < 0 && minE < 0 {
				elevs[r] /= math.Abs(minE)
			} else if elevs[r] > 0 && maxE > 0 {
				elevs[r] /= maxE
			}
		}
	}
	if m.GeoConfig.TectonicFalloff {
		// Earth-like hypsometry anchored by the resolution-invariant land median:
		// ~50% of land lies on habitable lowland plains (<= 0.085 normalized, ~750m)
		// while folded mountain chains soar to 1.0 (~8800m), even on seeds without an
		// extreme continent-continent Himalayan collision peak.
		landVals := make([]float64, 0, numRegions/2)
		for _, e := range elevs {
			if e > 0 {
				landVals = append(landVals, e)
			}
		}
		hypsoExp := 2.15
		if len(landVals) > 0 {
			sort.Float64s(landVals)
			med := landVals[len(landVals)/2]
			if med > 0.05 && med < 0.95 {
				targetExp := math.Log(0.068) / math.Log(med)
				if targetExp > hypsoExp {
					hypsoExp = targetExp
				}
				if hypsoExp > 4.0 {
					hypsoExp = 4.0
				}
			}
		}
		for r := range elevs {
			if elevs[r] > 0 {
				elevs[r] = math.Pow(elevs[r], hypsoExp)
			}
		}
	}

	m.Elevation.SetValues(elevs)
	m.RockHardness = m.buildDefaultRockHardness(elevs)
}

// assignRegionElevationLegacy preserves the original harmonic-distance elevation
// formula when GeoConfig.UseLegacyPlateGrowth is enabled.
func (m *Geo) assignRegionElevationLegacy() {
	stopReg := make(map[int]bool)
	for _, r := range m.Mountain_r {
		stopReg[r] = true
	}
	for _, r := range m.Coastline_r {
		stopReg[r] = true
	}
	for _, r := range m.Ocean_r {
		stopReg[r] = true
	}

	rDistanceA := m.AssignPhysicalDistanceField(m.Mountain_r, convToMap(m.Ocean_r))
	rDistanceB := m.AssignPhysicalDistanceField(m.Ocean_r, convToMap(m.Coastline_r))
	rDistanceC := m.AssignPhysicalDistanceField(m.Coastline_r, stopReg)

	const epsilon = 1e-4
	r_xyz := m.XYZ
	elevs := make([]float64, m.SphereMesh.NumRegions)
	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		a := rDistanceA[r] + epsilon
		b := rDistanceB[r] + epsilon
		c := rDistanceC[r] + epsilon
		if m.PlateIsOcean[m.RegionToPlate[r]] {
			elevs[r] = -0.1
		}
		if math.IsInf(rDistanceA[r], 0) && math.IsInf(rDistanceB[r], 0) {
			elevs[r] += 0.1
		} else {
			f := (1/a - 1/b) / (1/a + 1/b + 1/c)
			f = (f + m.Compression[r]) * 0.5
			elevs[r] += f
		}
	}

	if m.GeoConfig.MultiplyNoise {
		for r := 0; r < m.SphereMesh.NumRegions; r++ {
			elevs[r] *= m.noise.Eval3(r_xyz[3*r], r_xyz[3*r+1], r_xyz[3*r+2])
		}
	} else {
		for r := 0; r < m.SphereMesh.NumRegions; r++ {
			elevs[r] += m.noise.Eval3(r_xyz[3*r], r_xyz[3*r+1], r_xyz[3*r+2])*2 - 1
		}
	}

	if m.GeoConfig.NormalizeElevation {
		minElevation, maxElevation := utils.MinMax(elevs)
		for r := 0; r < m.SphereMesh.NumRegions; r++ {
			if elevs[r] < 0 {
				elevs[r] /= math.Abs(minElevation)
			} else {
				elevs[r] /= maxElevation
			}
		}
	}

	if m.GeoConfig.TectonicFalloff {
		for r := range elevs {
			if elevs[r] > 0 {
				elevs[r] *= elevs[r]
			}
		}
	}

	m.Elevation.SetValues(elevs)
	m.RockHardness = m.buildDefaultRockHardness(elevs)
}

// GetTectonicActivity returns the tectonic activity for all regions at the given
// year, day, and hour.
func (m *Geo) GetTectonicActivity(year, day, hour int) []float64 {
	pressure := make([]float64, m.SphereMesh.NumRegions)

	// Get the propagated pressure values.
	propagatedPressure := m.Compression

	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		// Get the vec3 for the region.
		vec := m.XYZ[3*r : 3*r+3]

		// Get the noise value for the region using 4 dimensions.
		timeVal := (float64(year) + (float64(day)+float64(hour)/24.0)/365.0) / 100.0

		getNoiseValue := func(x, y, z float64) float64 {
			noiseValue := m.noise.OS.Eval3(x, y, z)

			// Add a few more octaves of noise.
			noiseValue += m.noise.OS.Eval3(x*2, y*2, z*2) * 0.5
			noiseValue += m.noise.OS.Eval3(x*4, y*4, z*4) * 0.25
			noiseValue += m.noise.OS.Eval3(x*8, y*8, z*8) * 0.125
			noiseValue += m.noise.OS.Eval3(x*16, y*16, z*16) * 0.0625

			sum := 1 + 0.5 + 0.25 + 0.125 + 0.0625

			// Normalize the noise value.
			noiseValue = noiseValue / sum

			// Now shift to -0.5 - 0.5 and then take the absolute value divided by 0.5.
			noiseValue = 1 - math.Abs((noiseValue-0.5)/0.5)

			// Quad the noise value to make the peaks even peakier.
			noiseValue = math.Pow(noiseValue, 4)

			return noiseValue
		}

		sinVal := math.Sin(timeVal)
		cosVal := math.Cos(timeVal)

		x := vec[0]
		y := vec[1]
		z := vec[2]

		noiseValueA := getNoiseValue(x+sinVal+sinVal/2, y+cosVal, z+sinVal+cosVal)
		noiseValueB := getNoiseValue(y+sinVal+cosVal, z+sinVal, x+cosVal+cosVal/3)
		noiseValueC := getNoiseValue(z+cosVal, x+sinVal+cosVal, y+sinVal)

		// Get the tectonic pressure for the region.
		pressure[r] = math.Abs(propagatedPressure[r]) * noiseValueA * noiseValueB * noiseValueC
	}

	// Normalize the pressure values.
	minPressure, maxPressure := utils.MinMax(pressure)
	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		if pressure[r] < 0 {
			pressure[r] /= minPressure // This will turn the value positive.
		} else {
			pressure[r] /= maxPressure
		}

		// Apply a square falloff to the pressure values.
		pressure[r] *= math.Abs(pressure[r])
	}
	return pressure
}
