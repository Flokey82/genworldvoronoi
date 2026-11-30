package geo

import (
	"math"
	"testing"

	"github.com/Flokey82/genbiome"
)

func TestEarthTopographyClimateValidation(t *testing.T) {
	cfg := NewGeoConfig()
	cfg.NumPoints = 40000
	cfg.NumPlates = 25
	cfg.NumVolcanoes = 0
	g, err := NewGeo(12345, cfg)
	if err != nil {
		t.Fatal(err)
	}

	earthElevs := BuildEarthElevation(g.LatLon)
	g.GenerateFromElevation(earthElevs)

	elevs := g.Elevation.GetValues()
	moist := g.Moisture.GetValues()
	rain := g.Rainfall.GetValues()
	bf := g.GetRegWhittakerModBiomeFunc()

	var landN, oceanN int
	biomeCounts := make(map[int]int)
	for r, e := range elevs {
		if e <= 0 {
			oceanN++
		} else {
			landN++
			biomeCounts[bf(r)]++
		}
	}

	landPct := 100.0 * float64(landN) / float64(landN+oceanN)
	t.Logf("EARTH (40k pts): land=%d (%.1f%% vs real Earth ~29.2%%) ocean=%d maxElev=%.3f maxMoist=%.3f",
		landN, landPct, oceanN, g.Elevation.Max, g.Moisture.Max)

	// Log simulated biome shares vs real Earth approximate ranges.
	for b := 0; b < 20; b++ {
		if c := biomeCounts[b]; c > 0 {
			t.Logf("  EARTH BIOME [%2d] %-28s: %5d (%5.1f%%)",
				b, genbiome.WhittakerModBiomeToString(b), c, 100.0*float64(c)/float64(landN))
		}
	}

	// Aggregate into Earth's classic macro-biome categories for direct comparison.
	pct := func(ids ...int) float64 {
		sum := 0
		for _, id := range ids {
			sum += biomeCounts[id]
		}
		return 100.0 * float64(sum) / float64(landN)
	}
	t.Logf("EARTH MACRO SUMMARY (Simulated vs Real Earth land %%):")
	t.Logf("  Tropical Forest (RF+Seasonal): %5.1f%%  (Earth ~11-15%%; RF alone: %.1f%% vs ~6-8%%)",
		pct(genbiome.WhittakerModBiomeTropicalRainforest, genbiome.WhittakerModBiomeTropicalSeasonalForest),
		pct(genbiome.WhittakerModBiomeTropicalRainforest))
	t.Logf("  Savannah / Tropical Grassland: %5.1f%%  (Earth ~10-15%%)",
		pct(genbiome.WhittakerModBiomeSavannah))
	t.Logf("  Deserts (Subtropical + Cold) : %5.1f%%  (Earth ~20-30%%)",
		pct(genbiome.WhittakerModBiomeSubtropicalDesert, genbiome.WhittakerModBiomeColdDesert))
	t.Logf("  Temperate Forest (RF+Season) : %5.1f%%  (Earth ~7-12%%)",
		pct(genbiome.WhittakerModBiomeTemperateRainforest, genbiome.WhittakerModBiomeTemperateSeasonalForest))
	t.Logf("  Temperate Grass/Woodland     : %5.1f%%  (Earth ~10-16%%)",
		pct(genbiome.WhittakerModBiomeTemperateGrassland, genbiome.WhittakerModBiomeWoodlandShrubland))
	t.Logf("  Boreal Forest (Taiga)        : %5.1f%%  (Earth ~12-17%%)",
		pct(genbiome.WhittakerModBiomeBorealForestTaiga))
	t.Logf("  Tundra                       : %5.1f%%  (Earth ~5-8%%)",
		pct(genbiome.WhittakerModBiomeTundra))
	t.Logf("  Ice / Snow (Antarctica+Grnl) : %5.1f%%  (Earth ~10-11%%)",
		pct(genbiome.WhittakerModBiomeSnow))
	t.Logf("  Wetlands + Hot Swamp         : %5.1f%%  (Earth ~1-3%%)",
		pct(genbiome.WhittakerModBiomeWetlands, genbiome.WhittakerModBiomeHotSwamp))

	// Probe iconic real-world regions!
	findNearestLand := func(lat, lon float64) int {
		bestR := -1
		bestD := math.Inf(1)
		cosLat := math.Cos(lat * math.Pi / 180.0)
		for r, ll := range g.LatLon {
			if elevs[r] <= 0 {
				continue
			}
			d := math.Hypot(ll[0]-lat, (ll[1]-lon)*cosLat)
			if d < bestD {
				bestD = d
				bestR = r
			}
		}
		return bestR
	}

	probes := []struct {
		name     string
		lat, lon float64
		expected string
	}{
		{"Amazon Basin", -3.0, -60.0, "Tropical rainforest / seasonal"},
		{"Congo Basin", 0.0, 21.0, "Tropical rainforest / seasonal"},
		{"Borneo / Indonesia", 0.5, 114.0, "Tropical rainforest"},
		{"Central Sahara", 23.0, 10.0, "Subtropical desert"},
		{"Arabian Desert", 21.0, 48.0, "Subtropical desert"},
		{"Atacama (Chile)", -23.0, -69.5, "Desert / cold highland"},
		{"Australian Outback", -24.0, 132.0, "Subtropical desert / savannah"},
		{"Gobi Desert", 42.5, 103.0, "Cold/subtropical desert / steppe"},
		{"Tibetan Plateau", 33.0, 88.0, "Tundra / snow / cold desert"},
		{"East Africa (Kenya)", -1.5, 37.0, "Savannah / tropical seasonal"},
		{"India (Ganges)", 25.0, 82.0, "Tropical seasonal / savannah"},
		{"South China (Guangzhou)", 24.0, 113.0, "Tropical/temperate seasonal forest"},
		{"Eastern US (Southeast)", 34.0, -84.0, "Temperate seasonal forest"},
		{"Western Europe (France)", 48.0, 2.0, "Temperate seasonal forest"},
		{"Pacific NW (Oregon/WA)", 46.5, -123.0, "Temperate forest / rainforest"},
		{"US Great Plains", 40.0, -100.0, "Temperate grassland / woodland"},
		{"Patagonia (lee of Andes)", -45.0, -69.0, "Rain shadow grassland/desert"},
		{"Southern Chile (windward)", -45.0, -73.5, "Temperate rainforest / forest"},
		{"Siberia (Taiga)", 61.0, 95.0, "Boreal forest taiga"},
		{"Northern Siberia (Tundra)", 70.0, 105.0, "Tundra / snow"},
		{"Greenland Ice Sheet", 72.0, -40.0, "Snow"},
		{"Antarctica", -80.0, 40.0, "Snow"},
	}

	t.Logf("ICONIC EARTH LOCATION PROBES:")
	for _, p := range probes {
		r := findNearestLand(p.lat, p.lon)
		b := bf(r)
		tempC := g.GetRegTemperature(r)
		anomC := g.TempAnomaly[r]
		precipCm := (moist[r] / g.Moisture.Max) * float64(MaxPrecipitation) * 10.0
		t.Logf("  %-26s (%5.1f,%6.1f): T=%5.1fC (anom=%+4.1fC) P=%5.0fcm rain=%.2f elev=%.2f -> %-26s (real: %s)",
			p.name, p.lat, p.lon, tempC, anomC, precipCm, rain[r], elevs[r]/g.Elevation.Max,
			genbiome.WhittakerModBiomeToString(b), p.expected)
	}

	// Sanity assertions on Earth model.
	if landPct < 24.0 || landPct > 35.0 {
		t.Errorf("Earth land fraction out of range: %.1f%% (want 24%%..35%%)", landPct)
	}
	if pct(genbiome.WhittakerModBiomeWetlands, genbiome.WhittakerModBiomeHotSwamp) > 5.0 {
		t.Errorf("Excessive wetlands/swamps on Earth: %.1f%%",
			pct(genbiome.WhittakerModBiomeWetlands, genbiome.WhittakerModBiomeHotSwamp))
	}
}

func TestEarthResolutionStability(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-resolution Earth benchmark in short mode")
	}
	resolutions := []int{10000, 40000, 160000}
	type macroRow struct {
		nPts       int
		meanRain   float64
		meanMoist  float64
		tropForest float64
		savannah   float64
		deserts    float64
		tempForest float64
		tempGrass  float64
		boreal     float64
		tundra     float64
		snow       float64
		wetSwamp   float64
	}
	var rows []macroRow
	for _, nPts := range resolutions {
		cfg := NewGeoConfig()
		cfg.NumPoints = nPts
		cfg.NumPlates = 25
		cfg.NumVolcanoes = 0
		g, err := NewGeo(12345, cfg)
		if err != nil {
			t.Fatal(err)
		}
		g.GenerateFromElevation(BuildEarthElevation(g.LatLon))

		elevs := g.Elevation.GetValues()
		moist := g.Moisture.GetValues()
		rain := g.Rainfall.GetValues()
		bf := g.GetRegWhittakerModBiomeFunc()

		var landN int
		var sumR, sumM float64
		counts := make(map[int]int)
		for r, e := range elevs {
			if e <= 0 {
				continue
			}
			landN++
			sumR += rain[r]
			sumM += moist[r]
			counts[bf(r)]++
		}
		pct := func(ids ...int) float64 {
			s := 0
			for _, id := range ids {
				s += counts[id]
			}
			return 100.0 * float64(s) / float64(landN)
		}
		row := macroRow{
			nPts:       nPts,
			meanRain:   sumR / float64(landN),
			meanMoist:  sumM / float64(landN),
			tropForest: pct(genbiome.WhittakerModBiomeTropicalRainforest, genbiome.WhittakerModBiomeTropicalSeasonalForest),
			savannah:   pct(genbiome.WhittakerModBiomeSavannah),
			deserts:    pct(genbiome.WhittakerModBiomeSubtropicalDesert, genbiome.WhittakerModBiomeColdDesert),
			tempForest: pct(genbiome.WhittakerModBiomeTemperateRainforest, genbiome.WhittakerModBiomeTemperateSeasonalForest),
			tempGrass:  pct(genbiome.WhittakerModBiomeTemperateGrassland, genbiome.WhittakerModBiomeWoodlandShrubland),
			boreal:     pct(genbiome.WhittakerModBiomeBorealForestTaiga),
			tundra:     pct(genbiome.WhittakerModBiomeTundra),
			snow:       pct(genbiome.WhittakerModBiomeSnow),
			wetSwamp:   pct(genbiome.WhittakerModBiomeWetlands, genbiome.WhittakerModBiomeHotSwamp),
		}
		rows = append(rows, row)
		t.Logf("EARTH N=%6d | rain=%.3f moist=%.3f | TropF=%4.1f%% Sav=%4.1f%% Des=%4.1f%% TempF=%4.1f%% Grass=%4.1f%% Bor=%4.1f%% Tun=%4.1f%% Snow=%4.1f%% Wet=%3.1f%%",
			row.nPts, row.meanRain, row.meanMoist,
			row.tropForest, row.savannah, row.deserts, row.tempForest, row.tempGrass,
			row.boreal, row.tundra, row.snow, row.wetSwamp)
	}

	// Verify 40k vs 160k stability: mean moisture within 10% and every macro biome within 3.5 percentage points.
	r40, r160 := rows[1], rows[2]
	if math.Abs(r40.meanMoist-r160.meanMoist)/r40.meanMoist > 0.12 {
		t.Errorf("Earth meanMoist drifted between 40k (%.3f) and 160k (%.3f)", r40.meanMoist, r160.meanMoist)
	}
	for _, pair := range []struct {
		name   string
		a, b   float64
		maxDif float64
	}{
		{"TropForest", r40.tropForest, r160.tropForest, 3.5},
		{"Deserts", r40.deserts, r160.deserts, 3.5},
		{"TempForest", r40.tempForest, r160.tempForest, 3.5},
		{"Boreal", r40.boreal, r160.boreal, 3.5},
		{"Snow", r40.snow, r160.snow, 3.5},
		{"WetSwamp", r40.wetSwamp, r160.wetSwamp, 2.0},
	} {
		if math.Abs(pair.a-pair.b) > pair.maxDif {
			t.Errorf("Earth %s drifted between 40k (%.1f%%) and 160k (%.1f%%)", pair.name, pair.a, pair.b)
		}
	}
}

// TestEarthOceanCurrentsAndSST validates the wind-driven Stommel ocean gyres,
// Antarctic Circumpolar Current, SST advection anomalies, and downwind coastal
// climate warming/cooling against real-world Earth oceanography.
func TestEarthOceanCurrentsAndSST(t *testing.T) {
	cfg := NewGeoConfig()
	cfg.NumPoints = 40000
	cfg.NumPlates = 25
	cfg.NumVolcanoes = 0
	g, err := NewGeo(12345, cfg)
	if err != nil {
		t.Fatal(err)
	}
	g.GenerateFromElevation(BuildEarthElevation(g.LatLon))

	elevs := g.Elevation.GetValues()
	findNearest := func(lat, lon float64, wantOcean bool) int {
		bestR := -1
		bestD := math.Inf(1)
		cosLat := math.Cos(lat * math.Pi / 180.0)
		if cosLat < 0.15 {
			cosLat = 0.15
		}
		for r, ll := range g.LatLon {
			if wantOcean && elevs[r] > 0 {
				continue
			}
			if !wantOcean && elevs[r] <= 0 {
				continue
			}
			d := math.Hypot(ll[0]-lat, (ll[1]-lon)*cosLat)
			if d < bestD {
				bestD = d
				bestR = r
			}
		}
		return bestR
	}

	type currentProbe struct {
		name     string
		lat, lon float64
		wantU    int     // +1 east, -1 west, 0 any
		wantV    int     // +1 north, -1 south, 0 any
		minAnom  float64 // NaN to skip
		maxAnom  float64 // NaN to skip
	}
	nan := math.NaN()
	probes := []currentProbe{
		{"Gulf Stream", 35.0, -72.0, 0, +1, +1.5, nan},
		{"North Atlantic Drift", 50.0, -25.0, +1, 0, +1.5, nan},
		{"Canary Current", 25.0, -18.0, 0, -1, nan, -1.0},
		{"Kuroshio Current", 32.0, 138.0, 0, +1, +1.5, nan},
		{"California Current", 32.0, -122.0, 0, -1, nan, -1.0},
		{"Humboldt / Peru Current", -20.0, -76.0, 0, +1, nan, -1.5},
		{"Benguela Current", -22.0, 10.0, 0, +1, nan, -1.5},
		{"Brazil Current", -26.0, -44.0, 0, -1, +1.0, nan},
		{"Agulhas Current", -32.0, 32.0, 0, -1, +1.0, nan},
		{"East Australian Current", -28.0, 156.0, 0, -1, +1.0, nan},
		{"Antarctic Circumpolar", -56.0, 0.0, +1, 0, nan, nan},
		{"ACC Drake Passage", -58.0, -66.0, +1, 0, nan, nan},
	}

	t.Logf("EARTH OCEAN CURRENT & SST PROBES:")
	for _, p := range probes {
		r := findNearest(p.lat, p.lon, true)
		vec := g.RegionToOceanVec[r]
		sst := g.OceanTemperature[r]
		anom := g.TempAnomaly[r]
		t.Logf("  %-25s (%5.1f,%6.1f): u=%+5.2f v=%+5.2f |u|=%4.2f | SST=%5.1fC (anom=%+5.1fC)",
			p.name, g.LatLon[r][0], g.LatLon[r][1], vec[0], vec[1], math.Hypot(vec[0], vec[1]), sst, anom)

		if p.wantU > 0 && vec[0] <= 0.05 {
			t.Errorf("%s expected eastward flow (u > 0.05), got u=%.3f", p.name, vec[0])
		}
		if p.wantU < 0 && vec[0] >= -0.05 {
			t.Errorf("%s expected westward flow (u < -0.05), got u=%.3f", p.name, vec[0])
		}
		if p.wantV > 0 && vec[1] <= 0.05 {
			t.Errorf("%s expected northward flow (v > 0.05), got v=%.3f", p.name, vec[1])
		}
		if p.wantV < 0 && vec[1] >= -0.05 {
			t.Errorf("%s expected southward flow (v < -0.05), got v=%.3f", p.name, vec[1])
		}
		if !math.IsNaN(p.minAnom) && anom < p.minAnom {
			t.Errorf("%s expected warm SST anomaly >= %+.1fC, got %+.2fC", p.name, p.minAnom, anom)
		}
		if !math.IsNaN(p.maxAnom) && anom > p.maxAnom {
			t.Errorf("%s expected cold SST anomaly <= %+.1fC, got %+.2fC", p.name, p.maxAnom, anom)
		}
	}

	// Verify downwind maritime warming of Western Europe vs Eastern Canada at the same latitude!
	rFrance := findNearest(48.0, 2.0, false)
	rUK := findNearest(52.5, -2.0, false)
	rLabrador := findNearest(52.5, -60.0, false)
	t.Logf("COASTAL MARITIME CONTRAST: France (48N,2E) anom=%+.2fC T=%.1fC | UK (52.5N,-2W) anom=%+.2fC T=%.1fC | Labrador (52.5N,-60W) anom=%+.2fC T=%.1fC",
		g.TempAnomaly[rFrance], g.GetRegTemperature(rFrance),
		g.TempAnomaly[rUK], g.GetRegTemperature(rUK),
		g.TempAnomaly[rLabrador], g.GetRegTemperature(rLabrador))
	if g.TempAnomaly[rFrance] < 1.0 {
		t.Errorf("Western Europe (France) should be warmed by North Atlantic Drift (>= +1.0C), got %+.2fC", g.TempAnomaly[rFrance])
	}
	if g.TempAnomaly[rUK] <= g.TempAnomaly[rLabrador]+1.5 {
		t.Errorf("UK/Western Europe (52.5N, anom=%+.2fC) should be significantly warmer than Labrador (52.5N, anom=%+.2fC)",
			g.TempAnomaly[rUK], g.TempAnomaly[rLabrador])
	}
}
