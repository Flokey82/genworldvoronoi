package geo

import (
	"math"
	"sort"

	"github.com/Flokey82/genworldvoronoi/noise"
	"github.com/Flokey82/genworldvoronoi/various"
)

// assignLeyLines computes a resolution-invariant tectonic ley intensity field in [0, 1]
// derived from continuous 3D spherical ridge noise coupled with plate compression,
// tectonic margins, and volcanism. Because it evaluates directly on unit-sphere 3D
// coordinates, ley networks stay geographically consistent from 10k to 400k points.
func (m *Geo) assignLeyLines() {
	n := m.SphereMesh.NumRegions
	if len(m.LeyIntensity) != n {
		m.LeyIntensity = make([]float64, n)
	}
	leyNoise := noise.NewNoise(4, 0.55, m.Seed^0x4C4559)
	fluxNoise := noise.NewNoise(3, 0.50, m.Seed^0x5350454C)

	maxComp := 0.0
	for _, c := range m.Compression {
		if ac := math.Abs(c); ac > maxComp {
			maxComp = ac
		}
	}
	if maxComp < 1e-6 {
		maxComp = 1.0
	}

	various.KickOffChunkWorkers(n, func(start, end int) {
		for r := start; r < end; r++ {
			latRad := various.DegToRad(m.LatLon[r][0])
			lonRad := various.DegToRad(m.LatLon[r][1])
			cosLat := math.Cos(latRad)
			x := cosLat * math.Cos(lonRad)
			y := cosLat * math.Sin(lonRad)
			z := math.Sin(latRad)

			// Ridged filamentary 3D spherical pattern (creates crisp ley veins & intersections).
			n1 := leyNoise.Eval3(x*2.4, y*2.4, z*2.4)
			n2 := fluxNoise.Eval3(x*2.8+4.1, y*2.8-2.3, z*2.8+1.7)
			ridge1 := 1.0 - math.Abs(n1)
			ridge2 := 1.0 - math.Abs(n2)
			// Filament intersections peak sharply when both ridges cross.
			vein := math.Pow(math.Max(0, ridge1), 3.0)*0.55 + math.Pow(math.Max(0, ridge1*ridge2), 2.0)*0.45

			// Couple to tectonic compression / subduction & volcanism.
			tectBoost := 0.0
			if r < len(m.Compression) {
				tectBoost += 0.25 * math.Min(1.0, math.Abs(m.Compression[r])/maxComp)
			}
			if m.RegionIsVolcano[r] {
				tectBoost += 0.35
			}
			if m.RegionIsMountain[r] {
				tectBoost += 0.08
			}

			val := math.Min(1.0, math.Max(0.0, vein*0.85+tectBoost))
			m.LeyIntensity[r] = val
		}
	})
}

// GetLeyNexuses returns well-separated peak ley nexus regions whose intensity
// meets or exceeds threshold (typically 0.72-0.80), sorted strongest first.
func (m *Geo) GetLeyNexuses(threshold float64, maxCount int) []int {
	if len(m.LeyIntensity) != m.SphereMesh.NumRegions {
		return nil
	}
	if maxCount <= 0 {
		maxCount = 12
	}
	type cand struct {
		r   int
		val float64
	}
	var cands []cand
	for r, v := range m.LeyIntensity {
		if v >= threshold && m.Elevation.Values[r] > 0 {
			cands = append(cands, cand{r: r, val: v})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].val != cands[j].val {
			return cands[i].val > cands[j].val
		}
		return cands[i].r < cands[j].r
	})

	var nexuses []int
	const minSepDeg = 18.0
	for _, c := range cands {
		if len(nexuses) >= maxCount {
			break
		}
		tooClose := false
		for _, ex := range nexuses {
			dLat := m.LatLon[c.r][0] - m.LatLon[ex][0]
			dLon := m.LatLon[c.r][1] - m.LatLon[ex][1]
			if dLon > 180 {
				dLon -= 360
			} else if dLon < -180 {
				dLon += 360
			}
			if math.Hypot(dLat, dLon) < minSepDeg {
				tooClose = true
				break
			}
		}
		if !tooClose {
			nexuses = append(nexuses, c.r)
		}
	}
	return nexuses
}
