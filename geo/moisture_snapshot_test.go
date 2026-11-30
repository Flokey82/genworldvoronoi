package geo

import (
	"math"
	"sort"
	"testing"

	"github.com/Flokey82/genbiome"
)

type moistureBandStats struct {
	count         int
	meanMoist     float64
	medianMoist   float64
	p25Moist      float64
	p75Moist      float64
	wetFrac       float64 // fraction with moisture > 0.1
	meanRain      float64
	medianRain    float64
	nonzeroRainFr float64
}

func computeBandStats(moist, rain []float64) moistureBandStats {
	if len(moist) == 0 {
		return moistureBandStats{}
	}
	ms := append([]float64(nil), moist...)
	rs := append([]float64(nil), rain...)
	sort.Float64s(ms)
	sort.Float64s(rs)

	var sumM, sumR float64
	var wet, nonzeroR int
	for i := range ms {
		sumM += ms[i]
		sumR += rs[i]
		if ms[i] > 0.1 {
			wet++
		}
		if rs[i] > 0.01 {
			nonzeroR++
		}
	}
	n := float64(len(ms))
	pct := func(s []float64, p float64) float64 {
		idx := int(math.Round(p * float64(len(s)-1)))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(s) {
			idx = len(s) - 1
		}
		return s[idx]
	}
	return moistureBandStats{
		count:         len(ms),
		meanMoist:     sumM / n,
		medianMoist:   pct(ms, 0.5),
		p25Moist:      pct(ms, 0.25),
		p75Moist:      pct(ms, 0.75),
		wetFrac:       float64(wet) / n,
		meanRain:      sumR / n,
		medianRain:    pct(rs, 0.5),
		nonzeroRainFr: float64(nonzeroR) / n,
	}
}

func TestMoistureTransportBaseline(t *testing.T) {
	cfg := NewGeoConfig()
	cfg.NumPoints = 10000
	cfg.NumPlates = 16
	cfg.NumVolcanoes = 20

	g, err := NewGeo(42, cfg)
	if err != nil {
		t.Fatalf("NewGeo failed: %v", err)
	}
	g.GenerateGeology()

	elevs := g.Elevation.GetValues()
	moist := g.Moisture.GetValues()
	rain := g.Rainfall.GetValues()

	// Compute hop distance from ocean for every land region via BFS.
	n := g.SphereMesh.NumRegions
	dist := make([]int, n)
	for i := range dist {
		dist[i] = -1
	}
	queue := make([]int, 0, n)
	for r, e := range elevs {
		if e <= 0 {
			dist[r] = 0
			queue = append(queue, r)
		}
	}
	out := make([]int, 0, 8)
	for head := 0; head < len(queue); head++ {
		r := queue[head]
		for _, nb := range g.SphereMesh.R_circulate_r(out, r) {
			if dist[nb] == -1 {
				dist[nb] = dist[r] + 1
				queue = append(queue, nb)
			}
		}
	}

	bands := []struct {
		name   string
		minD   int
		maxD   int
		moist  []float64
		rain   []float64
	}{
		{name: "coastal(1-2)", minD: 1, maxD: 2},
		{name: "near-inland(3-6)", minD: 3, maxD: 6},
		{name: "mid-inland(7-12)", minD: 7, maxD: 12},
		{name: "deep-inland(13+)", minD: 13, maxD: 100000},
	}

	var allLandM, allLandR []float64
	for r, e := range elevs {
		if e <= 0 {
			continue
		}
		if math.IsNaN(moist[r]) || math.IsInf(moist[r], 0) {
			t.Fatalf("region %d has invalid moisture %v", r, moist[r])
		}
		if math.IsNaN(rain[r]) || math.IsInf(rain[r], 0) {
			t.Fatalf("region %d has invalid rainfall %v", r, rain[r])
		}
		allLandM = append(allLandM, moist[r])
		allLandR = append(allLandR, rain[r])
		d := dist[r]
		for i := range bands {
			if d >= bands[i].minD && d <= bands[i].maxD {
				bands[i].moist = append(bands[i].moist, moist[r])
				bands[i].rain = append(bands[i].rain, rain[r])
				break
			}
		}
	}

	overall := computeBandStats(allLandM, allLandR)
	t.Logf("OVERALL LAND (n=%d): meanMoist=%.4f medMoist=%.4f wetFrac=%.3f meanRain=%.4f medRain=%.4f nonzeroRain=%.3f",
		overall.count, overall.meanMoist, overall.medianMoist, overall.wetFrac,
		overall.meanRain, overall.medianRain, overall.nonzeroRainFr)

	for _, b := range bands {
		st := computeBandStats(b.moist, b.rain)
		t.Logf("BAND %-18s (n=%4d): meanMoist=%.4f medMoist=%.4f p25=%.4f p75=%.4f wetFrac=%.3f meanRain=%.4f medRain=%.4f",
			b.name, st.count, st.meanMoist, st.medianMoist, st.p25Moist, st.p75Moist, st.wetFrac, st.meanRain, st.medianRain)
	}
	// Diagnostics for mid/deep inland elevation and latitude.
	var sumLat, sumElev float64
	var deepN int
	for r, e := range elevs {
		if e > 0 && dist[r] >= 13 {
			sumLat += math.Abs(g.LatLon[r][0])
			sumElev += e / g.Elevation.Max
			deepN++
		}
	}
	if deepN > 0 {
		t.Logf("DEEP-INLAND DIAG: n=%d meanAbsLat=%.1f° meanElevNorm=%.3f", deepN, sumLat/float64(deepN), sumElev/float64(deepN))
	}

	// Log full Whittaker biome breakdown on land.
	bf := g.GetRegWhittakerModBiomeFunc()
	biomeCounts := make(map[int]int)
	landTotal := 0
	for r, e := range elevs {
		if e <= 0 {
			continue
		}
		biomeCounts[bf(r)]++
		landTotal++
	}
	var biomeKeys []int
	for b := range biomeCounts {
		biomeKeys = append(biomeKeys, b)
	}
	sort.Ints(biomeKeys)
	for _, b := range biomeKeys {
		c := biomeCounts[b]
		t.Logf("BIOME [%2d] %-30s: %4d (%.1f%%)", b, genbiome.WhittakerModBiomeToString(b), c, 100*float64(c)/float64(landTotal))
	}

	// Guard realistic Earth-like climate invariants:
	// 1. Coastal and near-inland regions stay well-hydrated (no premature drying).
	// 2. Continents exhibit realistic biome diversity (rainforests, seasonal forests,
	//    grasslands/savannas, and deserts — never 100% rainforest or 100% desert).
	if overall.wetFrac < 0.62 {
		t.Errorf("overall wetFrac too dry: got %.3f, want >= 0.62", overall.wetFrac)
	}
	nearStats := computeBandStats(bands[1].moist, bands[1].rain)
	if nearStats.meanMoist < 0.20 || nearStats.wetFrac < 0.65 {
		t.Errorf("near-inland moisture too dry: meanMoist=%.4f wetFrac=%.3f", nearStats.meanMoist, nearStats.wetFrac)
	}
	midStats := computeBandStats(bands[2].moist, bands[2].rain)
	if midStats.meanMoist < 0.06 {
		t.Errorf("mid-inland moisture dried out: meanMoist=%.4f", midStats.meanMoist)
	}
	if len(bands[3].moist) > 0 && computeBandStats(bands[3].moist, bands[3].rain).meanMoist < 0.015 {
		t.Errorf("deep-inland moisture collapsed to zero: meanMoist=%.4f", computeBandStats(bands[3].moist, bands[3].rain).meanMoist)
	}
	// Verify biome diversity: deserts shouldn't dominate (>45%), and forests/grasslands must coexist.
	desertFrac := float64(biomeCounts[genbiome.WhittakerModBiomeSubtropicalDesert]+biomeCounts[genbiome.WhittakerModBiomeColdDesert]) / float64(landTotal)
	if desertFrac < 0.05 || desertFrac > 0.45 {
		t.Errorf("unrealistic desert fraction: %.1f%% (want 5%%..45%%)", desertFrac*100)
	}
	if biomeCounts[genbiome.WhittakerModBiomeTropicalRainforest]+biomeCounts[genbiome.WhittakerModBiomeTemperateRainforest] == 0 {
		t.Errorf("expected rainforest biomes in wet equatorial/windward zones")
	}
	if biomeCounts[genbiome.WhittakerModBiomeTemperateGrassland]+biomeCounts[genbiome.WhittakerModBiomeSavannah] == 0 {
		t.Errorf("expected grassland/savannah transition biomes")
	}
}
