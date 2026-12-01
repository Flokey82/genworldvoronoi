package geo

import (
	"log"
	"math"
	"math/rand"
	"time"

	"github.com/Flokey82/genworldvoronoi/noise"
	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/go_gens/vectors"
)

// =============================================================================
// 1. MULTI-ERA TECTONICS: ANCIENT OROGENIES, HOTSPOT CHAINS & LITHOLOGY
// =============================================================================

// paleoArc represents an ancient eroded mountain belt (Appalachians / Urals /
// Scottish Highlands) formed by a prior supercontinent collision cycle.
type paleoArc struct {
	pts     []vectors.Vec3 // Unit-sphere polyline points along the ancient fold belt
	center  vectors.Vec3   // Bounding-sphere center for fast O(1) spatial reject
	boundSq float64        // Squared bounding radius (arc extent + 2.8*width)
	height  float64        // Broad worn-down elevation boost (~0.10..0.22)
	width   float64        // Angular half-width in radians (~0.045..0.085)
}

// hotspotSeamount represents one volcano or eroded guyot along a mantle-plume trail
// (Hawaii-Emperor, Canary Islands, Azores, Madeira, Iceland).
type hotspotSeamount struct {
	pos    vectors.Vec3 // Unit-sphere center
	height float64      // Peak height boost (+0.12..+0.56)
	radius float64      // Angular radius in radians (~0.008..0.022)
}

// buildPaleoOrogenies generates 6 deterministic curved ancient fold belts on the
// unit sphere so continental interiors carry realistic weathered older mountain chains
// alongside young jagged plate-boundary collisions.
func (m *Geo) buildPaleoOrogenies() []paleoArc {
	rng := rand.New(rand.NewSource(m.Seed ^ 0x4a1e0a7c))
	const count = 6
	arcs := make([]paleoArc, 0, count)

	for i := 0; i < count; i++ {
		// Random starting point and tangent direction on unit sphere.
		p := vectors.Vec3{
			X: rng.NormFloat64(),
			Y: rng.NormFloat64(),
			Z: rng.NormFloat64(),
		}.Normalize()
		tRaw := vectors.Vec3{
			X: rng.NormFloat64(),
			Y: rng.NormFloat64(),
			Z: rng.NormFloat64(),
		}
		dir := vectors.Sub3(tRaw, p.Mul(vectors.Dot3(tRaw, p))).Normalize()

		// Walk a gently curving arc (~800..2200 km long) in 8 segments.
		nSeg := 6 + rng.Intn(5)
		stepRad := 0.032 + rng.Float64()*0.020
		turnRate := (rng.Float64() - 0.5) * 0.32
		pts := make([]vectors.Vec3, 0, nSeg+1)
		pts = append(pts, p)
		for s := 0; s < nSeg; s++ {
			// Advance p along dir on the sphere and gently curve dir.
			pNext := vectors.Add3(p, dir.Mul(stepRad)).Normalize()
			side := p.Cross(dir).Normalize()
			dir = vectors.Add3(dir, side.Mul(turnRate+(rng.Float64()-0.5)*0.18))
			dir = vectors.Sub3(dir, pNext.Mul(vectors.Dot3(dir, pNext))).Normalize()
			p = pNext
			pts = append(pts, p)
		}
		w := 0.042 + rng.Float64()*0.035
		// Compute tight bounding sphere around polyline + influence width for fast reject.
		var c vectors.Vec3
		for _, pt := range pts {
			c = vectors.Add3(c, pt)
		}
		if c.Len() > 1e-6 {
			c = c.Normalize()
		} else {
			c = pts[0]
		}
		maxR := 0.0
		for _, pt := range pts {
			d := vectors.Sub3(pt, c).Len()
			if d > maxR {
				maxR = d
			}
		}
		bound := maxR + w*2.8
		arcs = append(arcs, paleoArc{
			pts:     pts,
			center:  c,
			boundSq: bound * bound,
			height:  0.12 + rng.Float64()*0.11,
			width:   w,
		})
	}
	return arcs
}

// distToSphereArcSq returns the minimum squared 3D chord distance from unit-sphere
// point p to any segment of the spherical polyline pts.
func distToSphereArcSq(p vectors.Vec3, pts []vectors.Vec3) float64 {
	best := math.Inf(1)
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		abx, aby, abz := b.X-a.X, b.Y-a.Y, b.Z-a.Z
		apx, apy, apz := p.X-a.X, p.Y-a.Y, p.Z-a.Z
		ab2 := abx*abx + aby*aby + abz*abz
		t := 0.0
		if ab2 > 1e-12 {
			t = (apx*abx + apy*aby + apz*abz) / ab2
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		dx := apx - t*abx
		dy := apy - t*aby
		dz := apz - t*abz
		d2 := dx*dx + dy*dy + dz*dz
		if d2 < best {
			best = d2
		}
	}
	return best
}

// buildHotspotChains places deterministic mantle plumes on oceanic plates and traces
// each trail opposite its plate's velocity vector into a chain of active volcanic
// islands tapering into eroded atolls and submerged guyot seamounts.
func (m *Geo) buildHotspotChains() []hotspotSeamount {
	rng := rand.New(rand.NewSource(m.Seed ^ 0x6075f07))
	numRegions := m.SphereMesh.NumRegions
	if numRegions == 0 {
		return nil
	}
	// Collect oceanic plate seed regions to anchor mantle plumes cleanly on ocean plates.
	var oceanPlates []int
	for _, p := range m.PlateRegs {
		if m.PlateIsOcean[p] {
			oceanPlates = append(oceanPlates, p)
		}
	}
	if len(oceanPlates) == 0 {
		return nil
	}

	const numPlumes = 12
	var mounts []hotspotSeamount

	for i := 0; i < numPlumes; i++ {
		// Pick a deterministic unit-sphere plume head on an oceanic plate.
		var head vectors.Vec3
		var plateID int
		found := false
		for attempt := 0; attempt < 40; attempt++ {
			cand := vectors.Vec3{
				X: rng.NormFloat64(),
				Y: rng.NormFloat64(),
				Z: rng.NormFloat64(),
			}.Normalize()
			// Find plate owning this sphere point via plateField if available.
			if m.plateField != nil {
				qx, qy, qz := m.plateField.warp(cand.X, cand.Y, cand.Z)
				bestD := math.Inf(1)
				bestK := 0
				for k, s := range m.plateField.seeds {
					dx, dy, dz := qx-s.X, qy-s.Y, qz-s.Z
					d := math.Sqrt(dx*dx+dy*dy+dz*dz) * m.plateField.weights[k]
					if d < bestD {
						bestD = d
						bestK = k
					}
				}
				if bestK < len(m.PlateRegs) {
					pid := m.PlateRegs[bestK]
					if m.PlateIsOcean[pid] {
						head = cand
						plateID = pid
						found = true
						break
					}
				}
			}
		}
		if !found {
			pid := oceanPlates[i%len(oceanPlates)]
			head = various.ConvToVec3(m.XYZ[3*pid : 3*pid+3]).Normalize()
			plateID = pid
		}

		// Plate motion vector: trail of older seamounts extends IN the direction of plate motion
		// (plate carries older volcanoes away from the stationary plume head!).
		v := m.PlateToVector[plateID]
		// Project onto tangent plane at head.
		v = vectors.Sub3(v, head.Mul(vectors.Dot3(v, head)))
		if v.Len() < 1e-4 {
			v = vectors.Vec3{X: -head.Y, Y: head.X, Z: 0.1}
			v = vectors.Sub3(v, head.Mul(vectors.Dot3(v, head)))
		}
		dir := v.Normalize()

		// Trace 7 volcanic islands / seamounts with exponentially decaying age height.
		// First 2-3 break the surface as rugged volcanic islands (Hawaii/Canaries/Azores);
		// trailing 4-5 remain submerged seamounts & guyots on the seafloor!
		p := head
		baseHeight := 0.56 + rng.Float64()*0.20
		baseRad := 0.011 + rng.Float64()*0.008
		for k := 0; k < 7; k++ {
			decay := math.Exp(-float64(k) * 0.28)
			mounts = append(mounts, hotspotSeamount{
				pos:    p,
				height: baseHeight * decay * (0.85 + rng.Float64()*0.30),
				radius: baseRad * (0.85 + 0.08*float64(k)),
			})
			step := 0.024 + rng.Float64()*0.014
			// Slight curve in older trail (like the Hawaiian-Emperor bend!).
			side := p.Cross(dir).Normalize()
			bend := (rng.Float64() - 0.5) * 0.14
			if k == 3 {
				bend += (rng.Float64() - 0.5) * 0.35
			}
			dir = vectors.Add3(dir, side.Mul(bend))
			p = vectors.Add3(p, dir.Mul(step)).Normalize()
			dir = vectors.Sub3(dir, p.Mul(vectors.Dot3(dir, p))).Normalize()
		}
	}
	return mounts
}

// =============================================================================
// 2. MULTI-PASS STREAM-POWER FLUVIAL EROSION, DEPOSITION & LITHOLOGY
// =============================================================================

// runFluvialLandshaping performs iterative O(N) stream-power valley incision,
// sediment transport & alluvial deposition (plains, piedmont fans, deltas), and
// rock-hardness-modulated thermal hillslope slumping.
//
// Because each pass uses a 4096-bucket radix sort (O(N)) and single-sweep flow
// accumulation, 14 passes run in ~1.5s even on 1,000,000 regions!
func (m *Geo) runFluvialLandshaping(passes int) {
	start := time.Now()
	numRegions := m.SphereMesh.NumRegions
	elev := make([]float64, numRegions)
	copy(elev, m.Elevation.GetValues())

	rain := m.Rainfall.GetValues()
	hardness := m.RockHardness
	if len(hardness) != numRegions {
		hardness = m.buildDefaultRockHardness(elev)
		m.RockHardness = hardness
	}

	// Characteristic cell spacing in normalized radians -> scales erosion consistently across 10k..2M!
	avgStepRad := math.Sqrt(4.0 * math.Pi / float64(numRegions))
	// Resolution-invariant erosion scale: finer meshes have smaller dh per hop, so scale cleanly.
	resScale := math.Sqrt(40000.0 / float64(numRegions))
	if resScale > 1.35 {
		resScale = 1.35
	}
	if resScale < 0.35 {
		resScale = 0.35
	}

	// Working buffers reused across all passes (zero GC churn!).
	dh := make([]int, numRegions)
	flux := make([]float64, numRegions)
	sed := make([]float64, numRegions)
	order := make([]int, numRegions)
	thermalBuf := make([]float64, numRegions)

	const numBuckets = 4096
	var counts [numBuckets]int
	var offsets [numBuckets]int

	for pass := 0; pass < passes; pass++ {
		// 1. Parallel downhill neighbor pass (O(N)).
		various.KickOffChunkWorkers(numRegions, func(s, e int) {
			outR := make([]int, 0, 8)
			for r := s; r < e; r++ {
				if elev[r] <= 0 {
					dh[r] = -1
					continue
				}
				bestNb := -1
				bestE := elev[r]
				for _, nb := range m.SphereMesh.R_circulate_r(outR[:0], r) {
					if elev[nb] < bestE {
						bestE = elev[nb]
						bestNb = nb
					}
				}
				dh[r] = bestNb
			}
		})

		// 2. O(N) bucket sort of land regions from highest elevation to lowest!
		maxE := 1e-6
		for r := 0; r < numRegions; r++ {
			if elev[r] > maxE {
				maxE = elev[r]
			}
		}
		for i := range counts {
			counts[i] = 0
		}
		landCount := 0
		invMax := float64(numBuckets-1) / maxE
		for r := 0; r < numRegions; r++ {
			if elev[r] <= 0 {
				continue
			}
			b := int(elev[r] * invMax)
			if b < 0 {
				b = 0
			} else if b >= numBuckets {
				b = numBuckets - 1
			}
			counts[b]++
			landCount++
		}
		// Fill offsets in DESCENDING bucket order (highest peaks first -> sea level last).
		pos := 0
		for b := numBuckets - 1; b >= 0; b-- {
			offsets[b] = pos
			pos += counts[b]
		}
		for r := 0; r < numRegions; r++ {
			if elev[r] <= 0 {
				continue
			}
			b := int(elev[r] * invMax)
			if b < 0 {
				b = 0
			} else if b >= numBuckets {
				b = numBuckets - 1
			}
			order[offsets[b]] = r
			offsets[b]++
		}

		// 3. Single upstream-to-downstream sweep: accumulate flux, incise valleys & deposit alluvial plains!
		for r := 0; r < numRegions; r++ {
			if elev[r] > 0 {
				// Combine local rainfall with a small base runoff so even arid mountains carve canyons.
				rn := 0.08
				if r < len(rain) {
					rn += rain[r]
				}
				flux[r] = rn
			} else {
				flux[r] = 0
			}
			sed[r] = 0
		}

		// Normalize flux against total land scale so erosion strength stays resolution-invariant!
		fluxNormDiv := math.Max(1.0, float64(landCount)*0.00065)
		const (
			kErode   = 0.0115 // Stream-power incision strength per pass
			kCap     = 0.0160 // Sediment carrying capacity coefficient
			kDeposit = 0.24   // Fraction of excess sediment deposited on flat plains/deltas
		)

		for idx := 0; idx < landCount; idx++ {
			r := order[idx]
			d := dh[r]
			if d < 0 {
				// Local depression / sink: deposit carried sediment gently into the basin floor!
				if sed[r] > 0 {
					dep := math.Min(sed[r]*0.30, 0.004)
					elev[r] += dep
				}
				continue
			}

			drop := elev[r] - elev[d]
			if drop <= 1e-7 {
				flux[d] += flux[r]
				sed[d] += sed[r]
				continue
			}

			fNorm := math.Min(4.0, flux[r]/fluxNormDiv)
			slope := drop / avgStepRad
			// Erodibility: soft sedimentary basins (hardness=0.3) erode ~3x faster than granite shields (hardness=0.95).
			erodibility := 1.18 - hardness[r]

			// Sediment transport capacity scales strongly with both discharge and local slope.
			capSed := kCap * math.Pow(fNorm, 0.72) * math.Min(slope*0.32, 2.5)

			if sed[r] > capSed {
				// River slowed down (mountain front -> flat plain or coastal delta!): DEPOSIT sediment!
				dep := (sed[r] - capSed) * kDeposit
				if dep > drop*0.25 {
					dep = drop * 0.25
				}
				if elev[d] <= 0 {
					// Coastal river delta: gently aggrade the river mouth & shallow nearshore shelf!
					elev[r] += dep * 0.55
					if elev[d] > -0.06 {
						elev[d] += dep * 0.35
					}
				} else {
					elev[r] += dep
				}
				sed[d] += sed[r] - dep
			} else {
				// Active stream-power incision: carve dendritic V-valleys & passes into bedrock!
				incise := kErode * resScale * erodibility * math.Pow(fNorm, 0.45) * math.Min(slope*0.28, 2.0)
				// Never carve deeper than 30% of the step to downhill neighbor (prevents jagged sinks!).
				maxCut := drop * 0.30
				if incise > maxCut {
					incise = maxCut
				}
				// Protect coastal land from being eroded below sea level by river incision.
				if elev[r]-incise < 0.0012 {
					incise = math.Max(0, elev[r]-0.0012)
				}
				elev[r] -= incise
				sed[d] += sed[r] + incise*0.72
			}
			flux[d] += flux[r]
		}

		// 4. Thermal / talus hillslope diffusion every 2nd pass (sculpts smooth concave valley walls
		//    and talus aprons while preserving hard granite cliffs via hardness[r]!).
		if pass%2 == 1 {
			talusThresh := 0.028 * (avgStepRad / 0.0177) // calibrated to ~32° angle of repose
			if talusThresh < 0.005 {
				talusThresh = 0.005
			}
			various.KickOffChunkWorkers(numRegions, func(s, e int) {
				outR := make([]int, 0, 8)
				for r := s; r < e; r++ {
					hr := elev[r]
					if hr <= 0 {
						thermalBuf[r] = hr
						continue
					}
					// Hard granite cliffs tolerate steeper slopes before slumping!
					localTalus := talusThresh * (0.65 + 0.85*hardness[r])
					var delta float64
					nbs := m.SphereMesh.R_circulate_r(outR[:0], r)
					for _, nb := range nbs {
						if elev[nb] <= 0 {
							continue
						}
						diff := hr - elev[nb]
						if diff > localTalus {
							delta -= (diff - localTalus) * 0.14
						} else if -diff > localTalus {
							delta += (-diff - localTalus) * 0.14
						}
					}
					nh := hr + delta/math.Max(1.0, float64(len(nbs)))
					if nh < 0.001 {
						nh = 0.001
					}
					thermalBuf[r] = nh
				}
			})
			copy(elev, thermalBuf)
		}
	}

	m.Elevation.SetValues(elev)
	log.Println("Done fluvial stream-power landshaping in ", time.Since(start).String())
}

// buildDefaultRockHardness creates a resolution-invariant 3D crustal lithology map
// (hard granite craton shields & mountain cores vs soft sedimentary lowland basins).
func (m *Geo) buildDefaultRockHardness(elev []float64) []float64 {
	numRegions := m.SphereMesh.NumRegions
	xyz := m.XYZ
	hardNoise := noise.NewNoise(3, 0.52, m.Seed^0x70c4a9d)
	hardness := make([]float64, numRegions)

	various.KickOffChunkWorkers(numRegions, func(s, e int) {
		for r := s; r < e; r++ {
			px, py, pz := xyz[3*r], xyz[3*r+1], xyz[3*r+2]
			// Broad cratonic shields & sedimentary basins (freq ~3.5) + local ridges (~11).
			n1 := 0.5 + 0.5*hardNoise.Eval3(px*3.6, py*3.6, pz*3.6)
			n2 := 0.5 + 0.5*hardNoise.Eval3(px*11.0+17.3, py*11.0-9.1, pz*11.0+4.2)
			h := 0.28 + 0.52*n1 + 0.14*n2
			// High folded mountain cores tend to expose harder metamorphic/granite bedrock.
			if elev[r] > 0.20 {
				h += math.Min(0.18, (elev[r]-0.20)*0.35)
			}
			if h < 0.25 {
				h = 0.25
			} else if h > 0.98 {
				h = 0.98
			}
			hardness[r] = h
		}
	})
	return hardness
}

// =============================================================================
// 3. PLEISTOCENE ICE AGE EPOCH: GLACIERS, FJORDS, MORAINES & ISOSTASY
// =============================================================================

// runIceAgeGlaciation simulates a full Pleistocene Last Glacial Maximum epoch
// (global cooling -6.5°C with polar amplification, sea level lowered ~100m),
// followed by deglaciation and post-glacial sea-level rebound:
//   - Accumulates dome-shaped continental ice sheets & alpine valley glaciers
//   - Carves wide U-shaped alpine valleys & over-deepened below-sea-level coastal fjords
//   - Transports glacial till and piles up terminal moraine hills + outwash aprons
//   - Applies glacial isostatic crustal sag beneath thick ice sheets (Hudson Bay / Greenland / Baltic)
//   - Restores post-glacial sea level to flood coastal troughs into rias, fjords & archipelagos!
func (m *Geo) runIceAgeGlaciation() {
	start := time.Now()
	numRegions := m.SphereMesh.NumRegions
	elev := make([]float64, numRegions)
	copy(elev, m.Elevation.GetValues())

	rain := m.Rainfall.GetValues()
	hardness := m.RockHardness
	if len(hardness) != numRegions {
		hardness = m.buildDefaultRockHardness(elev)
		m.RockHardness = hardness
	}

	// Lower sea level slightly during Last Glacial Maximum (~100m -> -0.011 normalized)
	// so outlet glaciers & coastal rivers carve out onto the exposed continental shelf!
	const lgmSeaDrop = 0.011

	// 1. Compute Ice Age accumulation & equilibrium ice-sheet thickness!
	ice := make([]float64, numRegions)
	iceNext := make([]float64, numRegions)
	lgmTemp := make([]float64, numRegions)

	various.KickOffChunkWorkers(numRegions, func(s, e int) {
		for r := s; r < e; r++ {
			latRad := m.LatLon[r][0] * math.Pi / 180.0
			sinLat := math.Sin(latRad)
			// Polar amplification: -6.2°C globally, up to -10.0°C near poles!
			tMod := m.GetRegTemperature(r)
			tLgm := tMod - (6.2 + 3.8*sinLat*sinLat)
			lgmTemp[r] = tLgm

			// Exposed land during LGM (includes shallow continental shelf above -lgmSeaDrop).
			if elev[r] <= -lgmSeaDrop {
				ice[r] = 0
				continue
			}
			if tLgm < -0.5 {
				// Moisture supply fuels thicker maritime outlet glaciers (Norway/Alaska/Patagonia),
				// while cold polar interiors still accumulate ~2.5-3km ice domes over 100kyr.
				moist := 0.55
				if r < len(rain) {
					moist = 0.52 + 0.48*math.Min(1.0, rain[r]*3.2)
				}
				coldness := math.Min(1.0, (-tLgm-0.5)/15.0)
				// Continental sheets build up to ~1.0 normalized (~3 km ice dome); alpine peaks build valley glaciers.
				ice[r] = coldness * moist
			}
		}
	})

	// Diffuse ice thickness over 10 fast passes to form smooth parabolic ice-sheet domes
	// (ice flows outward under its own weight, spilling across warm margins & down coastal valleys!).
	for iter := 0; iter < 10; iter++ {
		various.KickOffChunkWorkers(numRegions, func(s, e int) {
			outR := make([]int, 0, 8)
			for r := s; r < e; r++ {
				if elev[r] < -0.06 {
					// Deep ocean calves icebergs immediately!
					iceNext[r] = 0
					continue
				}
				nbs := m.SphereMesh.R_circulate_r(outR[:0], r)
				sum := ice[r] * 2.0
				cnt := 2.0
				for _, nb := range nbs {
					sum += ice[nb]
					cnt++
				}
				avg := sum / cnt
				// Ablation melts ice at warmer margins (tLgm > +1.5°C), creating crisp glacial termini!
				if lgmTemp[r] > 1.0 {
					ablation := math.Min(0.85, (lgmTemp[r]-1.0)*0.12)
					avg *= (1.0 - ablation)
				}
				iceNext[r] = avg
			}
		})
		ice, iceNext = iceNext, ice
	}
	m.GlacialIceThickness = make([]float64, numRegions)
	copy(m.GlacialIceThickness, ice)

	// 2. Compute ice-surface downhill flow (glaciers flow downhill along bedrock + ice dome!).
	const iceElevScale = 0.28 // ~2.5km max ice dome thickness in normalized elevation units
	iceSurf := make([]float64, numRegions)
	for r := 0; r < numRegions; r++ {
		iceSurf[r] = elev[r] + ice[r]*iceElevScale
	}

	iceDh := make([]int, numRegions)
	various.KickOffChunkWorkers(numRegions, func(s, e int) {
		outR := make([]int, 0, 8)
		for r := s; r < e; r++ {
			if ice[r] < 0.015 {
				iceDh[r] = -1
				continue
			}
			bestNb := -1
			bestS := iceSurf[r]
			for _, nb := range m.SphereMesh.R_circulate_r(outR[:0], r) {
				if iceSurf[nb] < bestS {
					bestS = iceSurf[nb]
					bestNb = nb
				}
			}
			iceDh[r] = bestNb
		}
	})

	// O(N) bucket sort by iceSurf descending for single-pass glacial flow & till transport!
	minS, maxS := -0.2, 1.3
	for r := 0; r < numRegions; r++ {
		if iceSurf[r] > maxS {
			maxS = iceSurf[r]
		}
	}
	const numBuckets = 4096
	var counts [numBuckets]int
	var offsets [numBuckets]int
	invRange := float64(numBuckets-1) / (maxS - minS)
	iceCount := 0
	for r := 0; r < numRegions; r++ {
		if ice[r] < 0.015 {
			continue
		}
		b := int((iceSurf[r] - minS) * invRange)
		if b < 0 {
			b = 0
		} else if b >= numBuckets {
			b = numBuckets - 1
		}
		counts[b]++
		iceCount++
	}
	pos := 0
	for b := numBuckets - 1; b >= 0; b-- {
		offsets[b] = pos
		pos += counts[b]
	}
	order := make([]int, iceCount)
	for r := 0; r < numRegions; r++ {
		if ice[r] < 0.015 {
			continue
		}
		b := int((iceSurf[r] - minS) * invRange)
		if b < 0 {
			b = 0
		} else if b >= numBuckets {
			b = numBuckets - 1
		}
		order[offsets[b]] = r
		offsets[b]++
	}

	iceFlux := make([]float64, numRegions)
	till := make([]float64, numRegions)
	carve := make([]float64, numRegions)
	moraine := make([]float64, numRegions)
	for r := 0; r < numRegions; r++ {
		iceFlux[r] = ice[r]
	}

	avgStepRad := math.Sqrt(4.0 * math.Pi / float64(numRegions))
	iceFluxDiv := math.Max(1.0, float64(iceCount)*0.0025)

	// Single upstream-to-downstream glacial carving + till transport sweep!
	for idx := 0; idx < iceCount; idx++ {
		r := order[idx]
		d := iceDh[r]
		if d < 0 {
			// Terminal basin: dump remaining till as a gentle moraine mound.
			if till[r] > 0 && elev[r] > -0.02 {
				moraine[r] += math.Min(till[r]*0.45, 0.030)
			}
			continue
		}

		surfSlope := (iceSurf[r] - iceSurf[d]) / avgStepRad
		if surfSlope < 0 {
			surfSlope = 0
		}
		fNorm := math.Min(3.5, iceFlux[r]/iceFluxDiv)

		// Glacial abrasion peaks where fast outlet glaciers grind over steep mountain/coastal slopes!
		// Unlike rivers, thick coastal outlet glaciers CAN over-deepen troughs BELOW sea level -> FJORDS!
		if ice[r] > 0.06 && elev[r] > -0.055 {
			erod := 1.15 - hardness[r]*0.75 // Glaciers grind even hard granite (less selective than rivers!)
			scour := 0.022 * erod * math.Pow(fNorm, 0.52) * math.Min(surfSlope*0.32, 2.0)
			if scour > 0.052 {
				scour = 0.052
			}
			// Extra over-deepening where big outlet glaciers hit coastal escarpments (Norway / Greenland fjords!).
			isCoastalOutlet := elev[r] > -0.02 && elev[r] < 0.26 && elev[d] < 0.08 && fNorm > 0.25
			if isCoastalOutlet {
				scour *= 1.75
				if scour > 0.072 {
					scour = 0.072
				}
			}
			carve[r] += scour
			till[d] += till[r] + scour*0.85
		} else {
			till[d] += till[r]
		}

		// Melting terminus: when glacier flows onto thin/warm margin (ice[d] < 0.06), PILE UP TERMINAL MORAINE!
		if ice[r] >= 0.06 && ice[d] < 0.06 && elev[d] > -0.015 {
			dump := math.Min(till[d]*0.55, 0.032)
			moraine[d] += dump
			till[d] -= dump
		}

		iceFlux[d] += iceFlux[r]
	}

	// 3. Widen glacial carving laterally (1-ring U-shaped valley broadening) & spread outwash moraines!
	uCarve := make([]float64, numRegions)
	uMoraine := make([]float64, numRegions)
	various.KickOffChunkWorkers(numRegions, func(s, e int) {
		outR := make([]int, 0, 8)
		for r := s; r < e; r++ {
			cSelf := carve[r]
			mSelf := moraine[r]
			nbs := m.SphereMesh.R_circulate_r(outR[:0], r)
			var cNbMax, mNbSum float64
			for _, nb := range nbs {
				if carve[nb] > cNbMax {
					cNbMax = carve[nb]
				}
				mNbSum += moraine[nb]
			}
			// Broad U-shaped trough: valley walls flanking the glacial axis get smoothed down ~45% too!
			uCarve[r] = math.Max(cSelf, cNbMax*0.48)
			// Gently rounded moraine hills & outwash aprons!
			uMoraine[r] = mSelf*0.55 + (mNbSum/math.Max(1.0, float64(len(nbs))))*0.45
		}
	})

	// 4. Glacial Isostatic Crustal Sag beneath massive continental ice sheets!
	//    Thick interior ice sheets (ice > 0.42) gently depress the continental shield into a shallow
	//    bowl (Hudson Bay / Baltic Sea / Greenland bowl ringed by coastal mountains!).
	//    Apply elevation changes cleanly while preserving deep ocean floors.
	various.KickOffChunkWorkers(numRegions, func(s, e int) {
		for r := s; r < e; r++ {
			eNew := elev[r] - uCarve[r] + uMoraine[r]
			if ice[r] > 0.42 && elev[r] > 0 {
				sag := (ice[r] - 0.42) / 0.58 * 0.036
				// Keep polar coastal mountains standing tall while depressing interior shield bowls!
				if elev[r] < 0.25 {
					eNew -= sag
				}
			}
			// Clamp glacial fjord over-deepening cleanly so fjords stay realistic coastal troughs.
			if elev[r] > 0 && eNew < -0.065 {
				eNew = -0.065
			}
			elev[r] = eNew
		}
	})

	m.Elevation.SetValues(elev)
	log.Println("Done Pleistocene Ice Age glaciation (fjords, U-valleys, moraines & isostasy) in ", time.Since(start).String())
}
