package civ2

import (
	"testing"

	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestStorageInvariants(t *testing.T) {
	s := NewStorage()
	s.MaxStorage = 100
	s.AddResource(ResFood, 150)
	if got := s.GetResource(ResFood); got != 100 {
		t.Fatalf("MaxStorage not enforced: got %d, want 100", got)
	}
	if !s.HasAnyOfType(ResFood.Type) {
		t.Fatalf("expected HasAnyOfType true when food=100")
	}
	if !s.RemoveResource(ResFood, 100) {
		t.Fatalf("RemoveResource failed")
	}
	if s.HasAnyOfType(ResFood.Type) {
		t.Fatalf("expected HasAnyOfType false when depleted to 0")
	}
}

func TestCiv2SimulationLifecycle(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2000
	gCfg.NumPlates = 10
	gCfg.NumVolcanoes = 5

	g, err := geo.NewGeo(42, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	cCfg := NewCivConfig()
	cCfg.SeedEntities = true
	cCfg.NumCities = 10
	cCfg.NumCityStates = 4
	cCfg.NumEmpires = 2
	cCfg.NumCultures = 4
	cCfg.NumOrganizedReligions = 2
	cCfg.NumFarmingTowns = 2
	cCfg.NumMiningTowns = 2
	cCfg.NumQuarryTowns = 1
	cCfg.NumTradingTowns = 1
	cCfg.NumDesertOasis = 1
	cCfg.NumMiningGemsTowns = 1

	c := NewCiv(g, cCfg)
	c.GenerateCivilization()

	if len(c.Cities.Objects) == 0 {
		t.Fatalf("expected generated cities")
	}
	if len(c.People) == 0 {
		t.Fatalf("expected leadership/people to be active and populated")
	}

	// Run 10 simulation ticks to verify no panics in tribes, economy, trade, diplomacy, or factions.
	for i := 0; i < 10; i++ {
		c.Tick()
	}
}
