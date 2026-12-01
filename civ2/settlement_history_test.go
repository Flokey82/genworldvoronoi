package civ2

import (
	"strings"
	"testing"

	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestSettlementLifecycleAndAbandonmentHistory(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2000
	g, err := geo.NewGeo(42, gCfg)
	if err != nil {
		t.Fatal(err)
	}
	g.GenerateGeology()

	cCfg := NewCivConfig()
	cCfg.NumCities = 6
	cCfg.NumCityStates = 2
	cCfg.NumEmpires = 1
	cCfg.NumTribes = 0
	c := NewCiv(g, cCfg)
	c.GenerateCivilization()

	// Find a dry land region without a city to found, abandon, and resettle a settlement.
	elevs := g.Elevation.GetValues()
	targetReg := -1
	for r := 0; r < g.NumRegions; r++ {
		if elevs[r] > 0 && g.Waterpool[r] == 0 && c.Cities.GetAt(r) == nil && c.Settlements.GetAt(r) == nil {
			targetReg = r
			break
		}
	}
	if targetReg < 0 {
		t.Fatal("could not find empty land region")
	}

	cult := c.Cultures.Objects[0]
	s := c.NewSettlement(targetReg, 120, cult)
	if s.Founded != g.Calendar.GetYear() {
		t.Fatalf("expected Founded=%d, got %d", g.Calendar.GetYear(), s.Founded)
	}

	// Simulate collapse/abandonment (pop -> 0) and tick settlements.
	g.Calendar.TickYear()
	s.Population = 0
	c.tickSettlements(365)

	if s.AbandonedYear != g.Calendar.GetYear() {
		t.Fatalf("expected AbandonedYear=%d, got %d", g.Calendar.GetYear(), s.AbandonedYear)
	}
	if s.AbandonCause == "" {
		t.Fatal("expected non-empty AbandonCause")
	}
	if !strings.HasSuffix(s.Name, "(abandoned)") {
		t.Fatalf("expected '(abandoned)' suffix on name, got %q", s.Name)
	}

	// Verify location history captured BOTH founding and abandonment!
	hist := c.History.GetLocationHistory(targetReg)
	if len(hist) < 2 {
		t.Fatalf("expected >= 2 location history events (founding + abandonment), got %d", len(hist))
	}
	foundFounding, foundAbandon := false, false
	for _, ev := range hist {
		if ev.Type == HistoryEventFounding {
			foundFounding = true
		}
		if strings.Contains(strings.ToLower(ev.Msg), "abandoned") {
			foundAbandon = true
		}
	}
	if !foundFounding || !foundAbandon {
		t.Fatalf("expected founding (%v) and abandonment (%v) events in location history", foundFounding, foundAbandon)
	}

	// Verify a Ruin was recorded at the abandoned settlement site!
	hasRuin := false
	for _, ru := range c.Ruins {
		if ru.RegionID == targetReg {
			hasRuin = true
			break
		}
	}
	if !hasRuin {
		t.Fatal("expected abandoned settlement to record a Ruin at its region")
	}
}
