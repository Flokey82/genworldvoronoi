package geo

import (
	"math"
	"testing"
)

func TestLeyIntensityResolutionInvariance(t *testing.T) {
	cfgA := NewGeoConfig()
	cfgA.NumPoints = 2000
	cfgA.NumPlates = 12
	cfgA.NumVolcanoes = 6
	gA, err := NewGeo(777, cfgA)
	if err != nil {
		t.Fatalf("NewGeo A: %v", err)
	}
	gA.GenerateGeology()

	cfgB := NewGeoConfig()
	cfgB.NumPoints = 6000
	cfgB.NumPlates = 12
	cfgB.NumVolcanoes = 6
	gB, err := NewGeo(777, cfgB)
	if err != nil {
		t.Fatalf("NewGeo B: %v", err)
	}
	gB.GenerateGeology()

	if len(gA.LeyIntensity) != gA.SphereMesh.NumRegions || len(gB.LeyIntensity) != gB.SphereMesh.NumRegions {
		t.Fatalf("LeyIntensity length mismatch")
	}

	var sumA, sumB float64
	for _, v := range gA.LeyIntensity {
		if v < 0 || v > 1 {
			t.Fatalf("out-of-range LeyIntensity: %v", v)
		}
		sumA += v
	}
	for _, v := range gB.LeyIntensity {
		sumB += v
	}
	meanA := sumA / float64(len(gA.LeyIntensity))
	meanB := sumB / float64(len(gB.LeyIntensity))
	if math.Abs(meanA-meanB) > 0.08 {
		t.Fatalf("expected similar global LeyIntensity means across resolutions, got %.3f vs %.3f", meanA, meanB)
	}

	nexuses := gB.GetLeyNexuses(0.65, 8)
	if len(nexuses) == 0 {
		t.Fatalf("expected at least one ley nexus on land")
	}
	t.Logf("Ley mean 2k=%.3f 6k=%.3f; found %d ley nexuses", meanA, meanB, len(nexuses))
}
