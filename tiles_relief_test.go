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
