package bio

import (
	"testing"

	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestRangeFitAndEcosphere(t *testing.T) {
	if got := getRangeFit(10, [2]float64{-10, 20}); got != 1 {
		t.Fatalf("in-range expected 1, got %v", got)
	}
	if got := getRangeFit(-13, [2]float64{-10, 20}); got <= 0 || got >= 1 {
		t.Fatalf("within 20%% margin of [-10, 20] expected (0,1), got %v", got)
	}
	if got := getRangeFit(-20, [2]float64{-10, 20}); got != -1 {
		t.Fatalf("far outside range expected -1, got %v", got)
	}

	if !(EcosphereTypeRiver | EcosphereTypeLake).IsWater() {
		t.Fatalf("combined water bitmask should satisfy IsWater()")
	}
	if EcosphereTypeLand.IsWater() {
		t.Fatalf("land should not satisfy IsWater()")
	}
}

func TestGenerateBiology(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2000
	gCfg.NumPlates = 10
	gCfg.NumVolcanoes = 5

	g, err := geo.NewGeo(42, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	b := NewBio(g, NewBioConfig())
	b.GenerateBiology()

	if len(b.Species.Objects) == 0 {
		t.Fatalf("expected placed species across flora/fauna/fungi, got 0")
	}
	if len(b.SpeciesFamilyToRegions) == 0 {
		t.Fatalf("expected populated SpeciesFamilyToRegions index")
	}
	var hasAg bool
	for _, s := range b.AgricultureScore {
		if s > 0 {
			hasAg = true
			break
		}
	}
	if !hasAg {
		t.Fatalf("expected positive AgricultureScore on habitable land")
	}
}
