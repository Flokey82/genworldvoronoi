package genworldvoronoi

import (
	"bytes"
	"image/png"
	"testing"
	"time"
)

func TestTileAndGeoJSONPerfBaseline(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping perf test in short mode")
	}
	cfg := NewConfig()
	cfg.GeoConfig.NumPoints = 100000
	cfg.CivConfig.NumCities = 25
	cfg.CivConfig.NumCityStates = 10
	cfg.CivConfig.NumEmpires = 3
	cfg.CivConfig.NumTribes = 0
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

	// Warm caches once for fair steady-state measurement, and also time cold first call.
	t0 := time.Now()
	data, err := m.GetGeoJSONCities(-85, -180, 85, 180, 3)
	if err != nil {
		t.Fatalf("GetGeoJSONCities: %v", err)
	}
	t.Logf("GetGeoJSONCities (cold, %d bytes): %v", len(data), time.Since(t0))

	t0 = time.Now()
	data, err = m.GetGeoJSONCities(-85, -180, 85, 180, 3)
	if err != nil {
		t.Fatalf("GetGeoJSONCities: %v", err)
	}
	t.Logf("GetGeoJSONCities (warm, %d bytes): %v", len(data), time.Since(t0))

	t0 = time.Now()
	bdata, err := m.GetGeoJSONBorders(-85, -180, 85, 180, 3, 0)
	if err != nil {
		t.Fatalf("GetGeoJSONBorders: %v", err)
	}
	t.Logf("GetGeoJSONBorders d=0 (cold, %d bytes): %v", len(bdata), time.Since(t0))

	t0 = time.Now()
	bdata, err = m.GetGeoJSONBorders(-85, -180, 85, 180, 3, 0)
	if err != nil {
		t.Fatalf("GetGeoJSONBorders: %v", err)
	}
	t.Logf("GetGeoJSONBorders d=0 (warm, %d bytes): %v", len(bdata), time.Since(t0))

	tWarm := time.Now()
	m.WarmTileCaches()
	t.Logf("WarmTileCaches (100k): %v", time.Since(tWarm))

	tiles := [][3]int{
		{0, 0, 1},
		{1, 2, 2},
		{3, 4, 3},
		{15, 17, 5},
		{60, 70, 7},
	}
	for _, tc := range tiles {
		tStart := time.Now()
		img := m.GetTile(tc[0], tc[1], tc[2], DisplayModeDefault, 0, true, false, false, true, false)
		renderDur := time.Since(tStart)

		eStart := time.Now()
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		encDef := time.Since(eStart)

		e2Start := time.Now()
		var buf2 bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		_ = enc.Encode(&buf2, img)
		encFast := time.Since(e2Start)

		t.Logf("Tile z=%d (%d,%d): render=%v | pngDef=%v (%dB) | pngFast=%v (%dB)",
			tc[2], tc[0], tc[1], renderDur, encDef, buf.Len(), encFast, buf2.Len())
	}
}
