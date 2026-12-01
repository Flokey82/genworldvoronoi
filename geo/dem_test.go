package geo

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEarthHeightmapImages(t *testing.T) {
	dir := t.TempDir()
	topoPath := filepath.Join(dir, "topo.png")
	bathyPath := filepath.Join(dir, "bathy.png")

	const w, h = 36, 18
	topoImg := image.NewGray(image.Rect(0, 0, w, h))
	bathyImg := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x >= w/2 {
				// Eastern hemisphere: land (high mountain in northern half, coastal plain in southern half).
				bathyImg.SetGray(x, y, color.Gray{Y: 255})
				if y < h/2 {
					topoImg.SetGray(x, y, color.Gray{Y: 200})
				} else {
					topoImg.SetGray(x, y, color.Gray{Y: 0}) // sea-level lowland (like Netherlands)
				}
			} else {
				// Western hemisphere: ocean (shallow shelf vs deep trench).
				topoImg.SetGray(x, y, color.Gray{Y: 0})
				if y < h/2 {
					bathyImg.SetGray(x, y, color.Gray{Y: 240})
				} else {
					bathyImg.SetGray(x, y, color.Gray{Y: 20})
				}
			}
		}
	}

	writePNG := func(p string, img image.Image) {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	writePNG(topoPath, topoImg)
	writePNG(bathyPath, bathyImg)

	pts := [][2]float64{
		{45, 90},   // NE: mountain land
		{-45, 90},  // SE: sea-level lowland
		{45, -90},  // NW: shallow shelf ocean
		{-45, -90}, // SW: deep trench ocean
	}
	elevs, err := LoadEarthHeightmapImages(pts, topoPath, bathyPath)
	if err != nil {
		t.Fatalf("LoadEarthHeightmapImages: %v", err)
	}
	if elevs[0] < 0.70 || elevs[0] > 0.85 {
		t.Errorf("expected mountain elevation ~0.78, got %.4f", elevs[0])
	}
	if elevs[1] <= 0 || elevs[1] > 0.01 {
		t.Errorf("expected positive coastal lowland elevation ~0.002, got %.4f", elevs[1])
	}
	if elevs[2] >= 0 || elevs[2] < -0.15 {
		t.Errorf("expected shallow ocean elevation ~-0.06, got %.4f", elevs[2])
	}
	if elevs[3] >= -0.80 {
		t.Errorf("expected deep trench elevation ~-0.92, got %.4f", elevs[3])
	}
}
