package geo

import (
	"math"
	"testing"

	"github.com/Flokey82/geoquad"
)

// TestTectonicsResolutionInvariance verifies that domain-warped spherical plates
// and physical-distance elevation fields produce the same continents, oceans,
// and elevation profiles across 10k, 40k, and 160k regions for the same seed.
func TestTectonicsResolutionInvariance(t *testing.T) {
	resolutions := []int{10000, 40000}
	if !testing.Short() {
		resolutions = append(resolutions, 160000)
	}

	// Build 1,000 fixed Fibonacci-sphere probe (lat, lon) coordinates.
	const numProbes = 1000
	probes := make([][2]float64, numProbes)
	goldenAngle := math.Pi * (3.0 - math.Sqrt(5.0))
	for i := 0; i < numProbes; i++ {
		z := 1.0 - 2.0*(float64(i)+0.5)/float64(numProbes)
		lat := math.Asin(z) * 180.0 / math.Pi
		lon := math.Mod(goldenAngle*float64(i)*180.0/math.Pi, 360.0)
		if lon > 180.0 {
			lon -= 360.0
		}
		probes[i] = [2]float64{lat, lon}
	}

	type resSample struct {
		nPts     int
		landFrac float64
		elevs    []float64
		isLand   []bool
	}
	var samples []resSample

	for _, nPts := range resolutions {
		cfg := NewGeoConfig()
		cfg.NumPoints = nPts
		cfg.NumPlates = 25
		cfg.NumVolcanoes = 10
		g, err := NewGeo(12345, cfg)
		if err != nil {
			t.Fatal(err)
		}
		g.generatePlates()
		g.assignOceanPlates()
		g.assignRegionElevation()

		elevs := g.Elevation.GetValues()
		var landCnt int
		qpts := make([]geoquad.Point, g.NumRegions)
		for r, ll := range g.LatLon {
			qpts[r] = geoquad.Point{Lat: ll[0], Lon: ll[1], Data: r}
			if elevs[r] > 0 {
				landCnt++
			}
		}
		qt := geoquad.NewQuadTree(qpts)

		pElev := make([]float64, numProbes)
		pLand := make([]bool, numProbes)
		var sumBestD float64
		for i, pr := range probes {
			cosLat := math.Cos(pr[0] * math.Pi / 180.0)
			if cosLat < 0.1 {
				cosLat = 0.1
			}
			bestR := 0
			bestD := math.Inf(1)
			for span := 3.0; span <= 30.0 && math.IsInf(bestD, 1); span *= 2.0 {
				lonSpan := math.Min(180.0, span/cosLat)
				pts := qt.FindPointsInRect(geoquad.Rect{
					MinLat: math.Max(-90, pr[0]-span),
					MaxLat: math.Min(90, pr[0]+span),
					MinLon: math.Max(-180, pr[1]-lonSpan),
					MaxLon: math.Min(180, pr[1]+lonSpan),
				})
				for _, pt := range pts {
					d := math.Hypot(pt.Lat-pr[0], (pt.Lon-pr[1])*cosLat)
					if d < bestD {
						bestD = d
						bestR = pt.Data.(int)
					}
				}
			}
			sumBestD += bestD
			pElev[i] = elevs[bestR]
			pLand[i] = elevs[bestR] > 0
		}

		lf := 100.0 * float64(landCnt) / float64(g.NumRegions)
		t.Logf("TECTONICS N=%6d | landFrac=%.2f%% maxElev=%.3f minElev=%.3f volcanoes=%d meanProbeDist=%.3fdeg",
			nPts, lf, g.Elevation.Max, g.Elevation.Min, len(g.RegionIsVolcano), sumBestD/numProbes)
		samples = append(samples, resSample{
			nPts:     nPts,
			landFrac: lf,
			elevs:    pElev,
			isLand:   pLand,
		})
	}

	pearson := func(a, b []float64) float64 {
		var ma, mb float64
		for i := range a {
			ma += a[i]
			mb += b[i]
		}
		ma /= float64(len(a))
		mb /= float64(len(b))
		var num, da, db float64
		for i := range a {
			xa := a[i] - ma
			xb := b[i] - mb
			num += xa * xb
			da += xa * xa
			db += xb * xb
		}
		if da == 0 || db == 0 {
			return 0
		}
		return num / math.Sqrt(da*db)
	}

	for i := 0; i+1 < len(samples); i++ {
		a, b := samples[i], samples[i+1]
		agree := 0
		for p := 0; p < numProbes; p++ {
			if a.isLand[p] == b.isLand[p] {
				agree++
			}
		}
		agreePct := 100.0 * float64(agree) / float64(numProbes)
		corr := pearson(a.elevs, b.elevs)
		landDiff := math.Abs(a.landFrac - b.landFrac)
		t.Logf("COMPARE %dk vs %dk | land/ocean agreement=%.1f%% | elev corr r=%.4f | landFrac diff=%.2f pp",
			a.nPts/1000, b.nPts/1000, agreePct, corr, landDiff)

		minAgree := 90.0
		minCorr := 0.88
		if a.nPts >= 40000 {
			minAgree = 94.0
			minCorr = 0.93
		}
		if agreePct < minAgree {
			t.Errorf("%dk vs %dk land/ocean agreement too low: %.1f%% (want >= %.1f%%)",
				a.nPts/1000, b.nPts/1000, agreePct, minAgree)
		}
		if corr < minCorr {
			t.Errorf("%dk vs %dk elevation correlation too low: %.4f (want >= %.2f)",
				a.nPts/1000, b.nPts/1000, corr, minCorr)
		}
		if landDiff > 3.0 {
			t.Errorf("%dk vs %dk land fraction drifted too far: %.2f pp (want <= 3.0 pp)",
				a.nPts/1000, b.nPts/1000, landDiff)
		}
	}
}
