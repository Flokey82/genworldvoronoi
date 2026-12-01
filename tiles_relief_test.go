package genworldvoronoi

import (
	"image"
	"math"
	"testing"
)

func TestReliefTileRenderingAndRivers(t *testing.T) {
	cfg := NewConfig()
	cfg.GeoConfig.NumPoints = 1200
	cfg.GeoConfig.NumPlates = 8
	cfg.GeoConfig.NumVolcanoes = 4
	cfg.CivConfig.NumCities = 6
	cfg.CivConfig.NumCityStates = 2
	cfg.CivConfig.NumEmpires = 1
	cfg.CivConfig.NumTribes = 2
	cfg.CivConfig.NumMiningTowns = 0
	cfg.CivConfig.NumMiningGemsTowns = 0
	cfg.CivConfig.NumQuarryTowns = 0
	cfg.CivConfig.NumFarmingTowns = 0
	cfg.CivConfig.NumTradingTowns = 0
	cfg.CivConfig.NumDesertOasis = 0

	m, err := NewMapFromConfig(12345, cfg)
	if err != nil {
		t.Fatalf("NewMapFromConfig: %v", err)
	}
	// Render a zoom-2 tile with rivers, lakes, and shadows enabled.
	img := m.GetTile(1, 1, 2, DisplayModeDefault, 0, true, false, true, true, false)
	rgba, ok := img.(*image.RGBA)
	if !ok {
		t.Fatalf("expected *image.RGBA tile, got %T", img)
	}
	if rgba.Bounds().Dx() != tileSize || rgba.Bounds().Dy() != tileSize {
		t.Fatalf("expected %dx%d tile, got %v", tileSize, tileSize, rgba.Bounds())
	}
	// Ensure zero transparent/uncovered pixels!
	transparent := 0
	for y := 0; y < tileSize; y++ {
		for x := 0; x < tileSize; x++ {
			if rgba.RGBAAt(x, y).A < 255 {
				transparent++
			}
		}
	}
	if transparent > 0 {
		t.Fatalf("expected fully covered relief tile, found %d transparent pixels", transparent)
	}

	// Verify antimeridian (+/-180°) tiles at zoom 5 have zero transparent pixels & seamless coverage!
	westEdge := m.GetTile(0, 15, 5, DisplayModeDefault, 0, true, false, true, true, false).(*image.RGBA)
	eastEdge := m.GetTile(31, 15, 5, DisplayModeDefault, 0, true, false, true, true, false).(*image.RGBA)
	for _, tile := range []*image.RGBA{westEdge, eastEdge} {
		for y := 0; y < tileSize; y++ {
			for x := 0; x < tileSize; x++ {
				if tile.RGBAAt(x, y).A < 255 {
					t.Fatalf("expected fully covered antimeridian tile pixel (%d,%d), got alpha=%d", x, y, tile.RGBAAt(x, y).A)
				}
			}
		}
	}
}

func TestCitiesAlwaysRenderOnDryLand(t *testing.T) {
	cfg := NewConfig()
	cfg.GeoConfig.NumPoints = 6000
	cfg.GeoConfig.NumPlates = 12
	cfg.GeoConfig.NumVolcanoes = 6
	cfg.CivConfig.NumCities = 40
	cfg.CivConfig.NumCityStates = 15
	cfg.CivConfig.NumEmpires = 3
	cfg.CivConfig.NumTribes = 10
	cfg.CivConfig.NumMiningTowns = 15
	cfg.CivConfig.NumMiningGemsTowns = 10
	cfg.CivConfig.NumQuarryTowns = 10
	cfg.CivConfig.NumFarmingTowns = 15
	cfg.CivConfig.NumTradingTowns = 5
	cfg.CivConfig.NumDesertOasis = 5
	cfg.CivConfig.SeedEntities = true

	m, err := NewMapFromConfig(12345, cfg)
	if err != nil {
		t.Fatalf("NewMapFromConfig: %v", err)
	}
	elevs := m.Elevation.GetValues()
	if len(m.Cities.Objects) == 0 {
		t.Fatalf("expected seeded cities, got 0")
	}

	// 1. Every city must have strictly positive elevation and not sit in a lake pool.
	for _, c := range m.Cities.Objects {
		if elevs[c.ID] <= 0 {
			t.Errorf("city %q (id=%d type=%s) placed at non-positive elevation %.6f", c.Name, c.ID, c.Type, elevs[c.ID])
		}
		if m.Waterpool[c.ID] > 0 {
			t.Errorf("city %q (id=%d type=%s) placed in waterpool %.6f", c.Name, c.ID, c.Type, m.Waterpool[c.ID])
		}
	}

	// 2. Every city's exact pixel in the zoom-7 relief surface must be dry land (not ocean or lake)!
	const zoom = 7
	tileCache := make(map[[2]int]*reliefSurface)
	for _, c := range m.Cities.Objects {
		lat, lon := m.LatLon[c.ID][0], m.LatLon[c.ID][1]
		if lat < -84 || lat > 84 {
			continue
		}
		// Convert lat/lon to TMS tile (tx, ty) and local screen coordinates (sx, sy).
		cpx, cpy := latLonToPixels(lat, lon, zoom)
		tx := int(math.Floor(cpx / tileSize))
		ty := (1 << zoom) - 1 - int(math.Floor(cpy/tileSize))
		tx, ty = wrapTileCoordinates(tx, ty, zoom)
		tbb := newTileBoundingBox(tx, ty, zoom)
		la1, lo1, la2, lo2 := tbb.toLatLon()
		dx, _ := latLonToPixels(la1, lo1, zoom)
		_, dy2 := latLonToPixels(la2, lo2, zoom)

		key := [2]int{tx, ty}
		rs, ok := tileCache[key]
		if !ok {
			distRegionDeg := (math.Sqrt(4*math.Pi/float64(m.NumRegions)) * 180) / math.Pi
			margin := math.Max(20.0/float64(zoom), distRegionDeg*10)
			dest := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
			rs = m.renderReliefTerrainTile(
				dest, tx, ty, zoom, DisplayModeDefault,
				true, true, true, nil,
				la1-margin, lo1-margin, la2+margin, lo2+margin, lo1, lo2, dx, dy2,
				nil,
			)
			tileCache[key] = rs
		}
		sx, sy := cpx-dx, cpy-dy2
		if rs == nil {
			t.Errorf("city %q (id=%d lat=%.3f lon=%.3f): nil reliefSurface for tile (%d,%d)", c.Name, c.ID, lat, lon, tx, ty)
			continue
		}
		if rs.isWaterPixel(sx, sy, true) {
			t.Errorf("city %q (id=%d type=%s elev=%.6f lat=%.3f lon=%.3f) landed on WATER pixel (%.1f,%.1f) of tile (%d,%d)",
				c.Name, c.ID, c.Type, elevs[c.ID], lat, lon, sx, sy, tx, ty)
		}
	}
}

func TestZoom1TilesAndRiverInvariance(t *testing.T) {
	cfg := NewConfig()
	cfg.GeoConfig.NumPoints = 2000
	cfg.GeoConfig.NumPlates = 10
	cfg.GeoConfig.NumVolcanoes = 4
	cfg.CivConfig.NumCities = 6
	cfg.CivConfig.NumCityStates = 2
	cfg.CivConfig.NumEmpires = 1
	cfg.CivConfig.NumTribes = 2
	cfg.CivConfig.NumMiningTowns = 0
	cfg.CivConfig.NumMiningGemsTowns = 0
	cfg.CivConfig.NumQuarryTowns = 0
	cfg.CivConfig.NumFarmingTowns = 0
	cfg.CivConfig.NumTradingTowns = 0
	cfg.CivConfig.NumDesertOasis = 0

	m, err := NewMapFromConfig(12345, cfg)
	if err != nil {
		t.Fatalf("NewMapFromConfig: %v", err)
	}

	// 1. All 4 zoom-1 tiles must render with zero transparent pixels and seamless vertical borders!
	var z1 [2][2]*image.RGBA
	for tx := 0; tx < 2; tx++ {
		for ty := 0; ty < 2; ty++ {
			img := m.GetTile(tx, ty, 1, DisplayModeDefault, 0, true, false, false, true, false).(*image.RGBA)
			for y := 0; y < tileSize; y++ {
				for x := 0; x < tileSize; x++ {
					if img.RGBAAt(x, y).A < 255 {
						t.Fatalf("zoom-1 tile (%d,%d) has transparent pixel at (%d,%d)", tx, ty, x, y)
					}
				}
			}
			z1[tx][ty] = img
		}
	}

	// Verify seam continuity between x=0 right edge (x=255) and x=1 left edge (x=0) at lon=0°,
	// and between x=1 right edge (x=255) and x=0 left edge (x=0) at lon=+/-180°!
	for ty := 0; ty < 2; ty++ {
		for _, pair := range [][2]int{{0, 1}, {1, 0}} {
			leftTile := z1[pair[0]][ty]
			rightTile := z1[pair[1]][ty]
			diffSum := 0.0
			for y := 4; y < tileSize-4; y++ {
				cL := leftTile.RGBAAt(tileSize-1, y)
				cR := rightTile.RGBAAt(0, y)
				diffSum += math.Abs(float64(cL.R)-float64(cR.R)) +
					math.Abs(float64(cL.G)-float64(cR.G)) +
					math.Abs(float64(cL.B)-float64(cR.B))
			}
			avgDiff := diffSum / float64((tileSize-8)*3)
			if avgDiff > 16.0 {
				t.Errorf("zoom-1 seam between tiles (%d,%d) and (%d,%d) has excessive discontinuity: avg channel diff %.2f",
					pair[0], ty, pair[1], ty, avgDiff)
			}
		}
	}
	// Also verify equator seam continuity between northern (ty=1, y=255) and southern (ty=0, y=0) tiles
	// (catches any North-to-South-Pole sphere-closure ghost triangles!).
	for tx := 0; tx < 2; tx++ {
		northTile := z1[tx][1]
		southTile := z1[tx][0]
		diffSum := 0.0
		for x := 4; x < tileSize-4; x++ {
			cN := northTile.RGBAAt(x, tileSize-1)
			cS := southTile.RGBAAt(x, 0)
			diffSum += math.Abs(float64(cN.R)-float64(cS.R)) +
				math.Abs(float64(cN.G)-float64(cS.G)) +
				math.Abs(float64(cN.B)-float64(cS.B))
		}
		avgDiff := diffSum / float64((tileSize-8)*3)
		if avgDiff > 16.0 {
			t.Errorf("zoom-1 equator seam on column %d has excessive discontinuity: avg channel diff %.2f", tx, avgDiff)
		}
	}

	// 2. Verify river meander curve is strictly zoom-invariant under uniform zoom scaling!
	baseChain := []riverPt{
		{x: 10, y: 20, regID: 101, fluxNorm: 0.01, slopeNorm: 0.1},
		{x: 20, y: 28, regID: 202, fluxNorm: 0.02, slopeNorm: 0.1},
		{x: 35, y: 31, regID: 303, fluxNorm: 0.04, slopeNorm: 0.2},
		{x: 48, y: 45, regID: 404, fluxNorm: 0.06, slopeNorm: 0.1},
	}
	scaleChain := func(scale float64) []riverPt {
		out := make([]riverPt, len(baseChain))
		for i, p := range baseChain {
			p.x *= scale
			p.y *= scale
			out[i] = p
		}
		return out
	}
	s2 := smoothAndMeanderRiver(scaleChain(1.0), 2, 12345)   // subdivs=6 -> mid of seg 1 is idx 6+3=9
	s5 := smoothAndMeanderRiver(scaleChain(8.0), 5, 12345)   // subdivs=10 -> mid of seg 1 is idx 10+5=15
	s7 := smoothAndMeanderRiver(scaleChain(32.0), 7, 12345)  // subdivs=14 -> mid of seg 1 is idx 14+7=21
	p2 := s2[9]
	p5 := riverPt{x: s5[15].x / 8.0, y: s5[15].y / 8.0}
	p7 := riverPt{x: s7[21].x / 32.0, y: s7[21].y / 32.0}
	if math.Hypot(p2.x-p5.x, p2.y-p5.y) > 1e-6 || math.Hypot(p2.x-p7.x, p2.y-p7.y) > 1e-6 {
		t.Fatalf("river meander shifted across zooms: z2=(%.6f,%.6f) z5=(%.6f,%.6f) z7=(%.6f,%.6f)",
			p2.x, p2.y, p5.x, p5.y, p7.x, p7.y)
	}

	// 3. Verify smooth low-flux visibility fading (never disappears above floor, fainter when zoomed out).
	vLowZ1 := riverVisibilityForZoom(0.005, 1)
	vLowZ4 := riverVisibilityForZoom(0.005, 4)
	vLowZ7 := riverVisibilityForZoom(0.005, 7)
	vHighZ1 := riverVisibilityForZoom(0.08, 1)
	if vLowZ1 <= 0.05 || vLowZ1 >= 0.30 {
		t.Errorf("expected faint low-flux visibility at z=1, got %.3f", vLowZ1)
	}
	if !(vLowZ1 < vLowZ4 && vLowZ4 < vLowZ7) {
		t.Errorf("expected low-flux visibility to rise with zoom: z1=%.3f z4=%.3f z7=%.3f", vLowZ1, vLowZ4, vLowZ7)
	}
	if vHighZ1 < 0.99 {
		t.Errorf("expected full visibility for major river at z=1, got %.3f", vHighZ1)
	}
}
