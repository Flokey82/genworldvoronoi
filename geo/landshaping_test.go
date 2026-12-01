package geo

import (
	"math"
	"testing"
)

func TestLandshapingAndIceAgePipeline(t *testing.T) {
	cfgIce := NewGeoConfig()
	cfgIce.NumPoints = 8000
	cfgIce.EnableIceAge = true

	gIce, err := NewGeo(12345, cfgIce)
	if err != nil {
		t.Fatalf("NewGeo (IceAge=true) failed: %v", err)
	}
	gIce.GenerateGeology()

	cfgNoIce := NewGeoConfig()
	cfgNoIce.NumPoints = 8000
	cfgNoIce.EnableIceAge = false

	gNoIce, err := NewGeo(12345, cfgNoIce)
	if err != nil {
		t.Fatalf("NewGeo (IceAge=false) failed: %v", err)
	}
	gNoIce.GenerateGeology()

	// 1. Verify paleo-orogenies & hotspot chains generate deterministically.
	arcs := gIce.buildPaleoOrogenies()
	if len(arcs) < 4 {
		t.Fatalf("expected >=4 paleo-orogeny arcs, got %d", len(arcs))
	}
	hotspots := gIce.buildHotspotChains()
	if len(hotspots) < 20 {
		t.Fatalf("expected >=20 hotspot seamounts/islands, got %d", len(hotspots))
	}

	// 2. Verify RockHardness lithology map is populated and bounded.
	numRegions := gIce.SphereMesh.NumRegions
	if len(gIce.RockHardness) != numRegions {
		t.Fatalf("expected %d RockHardness entries, got %d", numRegions, len(gIce.RockHardness))
	}
	minH, maxH := 2.0, -1.0
	for _, h := range gIce.RockHardness {
		if math.IsNaN(h) || math.IsInf(h, 0) {
			t.Fatalf("invalid RockHardness value: %v", h)
		}
		if h < minH {
			minH = h
		}
		if h > maxH {
			maxH = h
		}
	}
	if minH < 0.24 || maxH > 0.99 || maxH-minH < 0.20 {
		t.Fatalf("unexpected RockHardness range [%.3f, %.3f]", minH, maxH)
	}

	// 3. Verify Pleistocene Ice Age accumulated substantial ice sheets & modified polar terrain!
	if len(gIce.GlacialIceThickness) != numRegions {
		t.Fatalf("expected %d GlacialIceThickness entries, got %d", numRegions, len(gIce.GlacialIceThickness))
	}
	var maxIce float64
	var glaciatedCount int
	var landCount int
	var polarDiffCount int
	var fjordCount int
	elevIce := gIce.Elevation.GetValues()
	elevNoIce := gNoIce.Elevation.GetValues()

	for r := 0; r < numRegions; r++ {
		e := elevIce[r]
		if math.IsNaN(e) || math.IsInf(e, 0) {
			t.Fatalf("invalid elevation at r=%d: %v", r, e)
		}
		if e > 0 {
			landCount++
		}
		if gIce.GlacialIceThickness[r] > maxIce {
			maxIce = gIce.GlacialIceThickness[r]
		}
		if gIce.GlacialIceThickness[r] > 0.15 {
			glaciatedCount++
		}
		if math.Abs(gIce.LatLon[r][0]) > 45.0 && math.Abs(e-elevNoIce[r]) > 0.004 {
			polarDiffCount++
		}
		if elevNoIce[r] > 0 && e <= 0 && e >= -0.075 {
			fjordCount++
		}
	}

	landFrac := float64(landCount) / float64(numRegions)
	t.Logf("Landshaping stats (8k): landFrac=%.3f, maxIce=%.3f, glaciated=%d, polarModified=%d, floodedFjordCells=%d",
		landFrac, maxIce, glaciatedCount, polarDiffCount, fjordCount)

	if landFrac < 0.20 || landFrac > 0.48 {
		t.Fatalf("unexpected landFrac=%.3f (expected 0.20..0.48)", landFrac)
	}
	if maxIce < 0.30 {
		t.Fatalf("expected substantial LGM ice sheet (maxIce >= 0.30), got %.3f", maxIce)
	}
	if polarDiffCount < 40 {
		t.Fatalf("expected Ice Age to reshape >=40 high-latitude cells, got %d", polarDiffCount)
	}
}
