package geo

import (
	"math"
	"testing"

	"github.com/Flokey82/genbiome"
)

func TestWeatherCloudSunlightAndStorms(t *testing.T) {
	cfg := NewGeoConfig()
	cfg.NumPoints = 20000
	cfg.NumPlates = 25
	cfg.NumVolcanoes = 5
	g, err := NewGeo(12345, cfg)
	if err != nil {
		t.Fatal(err)
	}
	g.GenerateFromElevation(BuildEarthElevation(g.LatLon))

	// 1. Verify cloud cover and effective sunlight bounds & rainforest vs desert contrast.
	elevs := g.Elevation.GetValues()
	bf := g.GetRegWhittakerModBiomeFunc()
	var rfCloud, desCloud, rfSun, desSun float64
	var rfN, desN int
	for r, e := range elevs {
		c := g.CloudCover[r]
		s := g.EffectiveSunlight[r]
		if c < 0 || c > 1 || math.IsNaN(c) {
			t.Fatalf("invalid cloud cover at r=%d: %v", r, c)
		}
		if s < 0 || s > 1 || math.IsNaN(s) {
			t.Fatalf("invalid effective sunlight at r=%d: %v", r, s)
		}
		if e <= 0 {
			continue
		}
		switch bf(r) {
		case genbiome.WhittakerModBiomeTropicalRainforest:
			rfCloud += c
			rfSun += s
			rfN++
		case genbiome.WhittakerModBiomeSubtropicalDesert:
			desCloud += c
			desSun += s
			desN++
		}
	}
	if rfN > 0 && desN > 0 {
		rfCloud /= float64(rfN)
		desCloud /= float64(desN)
		rfSun /= float64(rfN)
		desSun /= float64(desN)
		t.Logf("CLOUDS & SUN: TropicalRF cloud=%.2f sun=%.2f (n=%d) vs SubtropicalDesert cloud=%.2f sun=%.2f (n=%d)",
			rfCloud, rfSun, rfN, desCloud, desSun, desN)
		if rfCloud <= desCloud+0.20 {
			t.Errorf("expected tropical rainforest to be significantly cloudier than desert: rf=%.2f des=%.2f", rfCloud, desCloud)
		}
		if desSun <= rfSun {
			t.Errorf("expected subtropical desert to receive more effective sunlight than overcast rainforest: des=%.2f rf=%.2f", desSun, rfSun)
		}
	}

	// 2. Step 180 synoptic days and verify cyclones, extratropical storms, blizzards, and droughts.
	var totalCyclones, totalBlizzards, totalStrikes int
	seenStorms := make(map[int]bool)
	for d := 0; d < 180; d++ {
		strikes := g.TickWeather(1)
		totalStrikes += len(strikes)
		for _, st := range g.Weather.Storms {
			if !seenStorms[st.ID] {
				seenStorms[st.ID] = true
				switch st.Kind {
				case StormTropicalCyclone:
					totalCyclones++
					// Tropical cyclones should not spawn right on the equator (no Coriolis).
					if len(st.Track) > 0 && math.Abs(st.Track[0][0]) < 5.0 {
						t.Errorf("tropical cyclone %s spawned too close to equator: lat=%.1f", st.Name, st.Track[0][0])
					}
				case StormBlizzard:
					totalBlizzards++
				}
			}
		}
	}
	t.Logf("180-DAY SYNOPTIC RUN: uniqueStorms=%d cyclones=%d blizzards=%d landStrikes=%d activeDroughts=%d anomaly=%.2f",
		len(seenStorms), totalCyclones, totalBlizzards, totalStrikes, len(g.Weather.Droughts), g.Weather.ClimateAnomaly)
	if totalCyclones == 0 {
		t.Errorf("expected tropical cyclones to form over warm oceans during 180-day run")
	}
	if totalStrikes == 0 {
		t.Errorf("expected at least one storm landfall/inland strike during 180-day run")
	}

	// 3. Verify drought reduces GetHarvestMultiplier cleanly.
	if len(g.Weather.Droughts) == 0 {
		g.Weather.Droughts = append(g.Weather.Droughts, &DroughtZone{
			ID: 99, Name: "TestDrought", Lat: 40, Lon: 10, RadiusDeg: 10, Severity: 0.75, DaysLeft: 100,
		})
	}
	dr := g.Weather.Droughts[0]
	bestR := -1
	bestD := math.Inf(1)
	for r, ll := range g.LatLon {
		if elevs[r] <= 0 {
			continue
		}
		if d := angularDistDeg(ll[0], ll[1], dr.Lat, dr.Lon); d < bestD {
			bestD = d
			bestR = r
		}
	}
	if bestR >= 0 {
		mult := g.GetHarvestMultiplier(bestR)
		t.Logf("Drought center region %d (dist=%.1f° sev=%.2f): harvestMultiplier=%.2f", bestR, bestD, g.GetDroughtSeverity(bestR), mult)
		if mult >= 0.85 {
			t.Errorf("expected drought to depress harvest multiplier below 0.85, got %.2f", mult)
		}
	}

	// 4. Verify SimulateYearWeather determinism across two fresh worlds with same seed.
	g2, err := NewGeo(12345, cfg)
	if err != nil {
		t.Fatal(err)
	}
	g2.GenerateFromElevation(BuildEarthElevation(g2.LatLon))
	s1 := g2.SimulateYearWeather()

	g3, err := NewGeo(12345, cfg)
	if err != nil {
		t.Fatal(err)
	}
	g3.GenerateFromElevation(BuildEarthElevation(g3.LatLon))
	s2 := g3.SimulateYearWeather()

	if len(s1.StormStrikes) != len(s2.StormStrikes) || math.Abs(s1.ClimateAnomaly-s2.ClimateAnomaly) > 1e-12 {
		t.Errorf("SimulateYearWeather not deterministic: strikes %d vs %d, anomaly %.6f vs %.6f",
			len(s1.StormStrikes), len(s2.StormStrikes), s1.ClimateAnomaly, s2.ClimateAnomaly)
	}
	t.Logf("YEARLY WEATHER SUMMARY: strikes=%d droughts=%d anomaly=%.2f",
		len(s1.StormStrikes), len(s1.Droughts), s1.ClimateAnomaly)
}
