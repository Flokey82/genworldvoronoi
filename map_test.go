package genworldvoronoi

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestMapTilesAndExports(t *testing.T) {
	cfg := NewConfig()
	cfg.NumPoints = 2000
	cfg.NumPlates = 10
	cfg.NumVolcanoes = 5
	cfg.NumCities = 8
	cfg.NumCityStates = 3
	cfg.NumEmpires = 2
	cfg.NumCultures = 3
	cfg.NumOrganizedReligions = 2
	cfg.NumFarmingTowns = 1
	cfg.NumMiningTowns = 1
	cfg.NumQuarryTowns = 1
	cfg.NumTradingTowns = 1
	cfg.NumDesertOasis = 1
	cfg.NumMiningGemsTowns = 1

	m, err := NewMapFromConfig(42, cfg)
	if err != nil {
		t.Fatalf("NewMapFromConfig: %v", err)
	}

	// Verify zoom=0 does not divide by zero or panic.
	img0 := m.GetTile(0, 0, 0, DisplayModeDefault, 0, true, true, false, true, false)
	if img0 == nil || img0.Bounds().Dx() != 256 || img0.Bounds().Dy() != 256 {
		t.Fatalf("unexpected tile image at zoom 0: %v", img0)
	}

	// Verify heightmap tile produces 256x256 uint16 bytes.
	hm := m.GetHeightMapTile(0, 0, 1)
	if len(hm) != 256*256*2 {
		t.Fatalf("unexpected heightmap byte length: got %d, want %d", len(hm), 256*256*2)
	}

	// Verify quantized-mesh 3D tile writes cleanly.
	t3d := m.Get3DTile(0, 0, 1)
	var buf bytes.Buffer
	if err := t3d.Write(&buf); err != nil {
		t.Fatalf("Tile3D.Write failed: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatalf("expected non-empty quantized-mesh buffer")
	}

	// Verify OBJ and PNG exports succeed cleanly.
	tmpDir := t.TempDir()
	if err := m.ExportOBJ(filepath.Join(tmpDir, "world.obj")); err != nil {
		t.Fatalf("ExportOBJ: %v", err)
	}
	if err := m.ExportPng(filepath.Join(tmpDir, "world.png")); err != nil {
		t.Fatalf("ExportPng: %v", err)
	}
}
