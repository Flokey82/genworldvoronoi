package civ2

import (
	"path/filepath"
	"testing"

	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestArchivePreservesDeceasedAndEvents(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 500
	gCfg.NumPlates = 6
	gCfg.NumVolcanoes = 3

	g, err := geo.NewGeo(42, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	c := NewCiv(g, NewCivConfig())
	c.cultureFunc = GetRegionCultureTypeFunc(g)
	c.placeNCultures(1)
	if len(c.Cultures.Objects) == 0 {
		t.Fatalf("expected at least 1 culture")
	}
	cul := c.Cultures.Objects[0]

	p := c.newRandomPersonAt(cul.ID, cul, GenderFemale, nil)
	if p == nil {
		t.Fatalf("expected new person")
	}
	c.AddEvent("Achievement", p.Name()+" founded a great library", p.Ref())

	// Kill the person and prune them from active simulation slice.
	c.killPerson(p, "dragon attack")
	c.tickPeople(365)

	// Confirm person was pruned from active m.People for simulation speed...
	for _, active := range c.People {
		if active.ID == p.ID {
			t.Fatalf("expected deceased person %d to be pruned from active m.People", p.ID)
		}
	}

	// ...yet remains fully queryable with cause of death and event timeline in Archive!
	bio, ok := c.Archive.GetPersonBiography(p.ID)
	if !ok {
		t.Fatalf("expected deceased person %d in Archive", p.ID)
	}
	if bio.Person.Alive {
		t.Fatalf("expected person to be marked deceased")
	}
	if bio.Person.CauseOfDeath != "dragon attack" {
		t.Fatalf("expected cause of death 'dragon attack', got %q", bio.Person.CauseOfDeath)
	}
	if len(bio.Events) < 2 {
		t.Fatalf("expected at least 2 archived events (Achievement + Death), got %d", len(bio.Events))
	}

	// Verify JSON persistence round-trip.
	outPath := filepath.Join(t.TempDir(), "archive.json")
	if err := c.Archive.SaveJSON(outPath); err != nil {
		t.Fatalf("SaveJSON: %v", err)
	}
	loaded, err := LoadJSON(outPath)
	if err != nil {
		t.Fatalf("LoadJSON: %v", err)
	}
	bio2, ok := loaded.GetPersonBiography(p.ID)
	if !ok || bio2.Person.CauseOfDeath != "dragon attack" || len(bio2.Events) != len(bio.Events) {
		t.Fatalf("loaded archive mismatch: ok=%v bio=%+v", ok, bio2)
	}
}
