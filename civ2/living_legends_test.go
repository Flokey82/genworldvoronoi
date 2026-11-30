package civ2

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func buildLivingLegendsTestCiv(t *testing.T, seed int64) *Civ {
	t.Helper()
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 1600
	gCfg.NumPlates = 8
	gCfg.NumVolcanoes = 5
	g, err := geo.NewGeo(seed, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	cCfg := NewCivConfig()
	cCfg.SeedEntities = true
	cCfg.NumCultures = 5
	cCfg.NumCities = 8
	cCfg.NumCityStates = 4
	cCfg.NumEmpires = 2
	cCfg.NumTribes = 12
	cCfg.NumMiningTowns = 1
	cCfg.NumMiningGemsTowns = 0
	cCfg.NumQuarryTowns = 0
	cCfg.NumFarmingTowns = 1
	cCfg.NumTradingTowns = 2
	cCfg.NumDesertOasis = 0
	cCfg.NumOrganizedReligions = 4
	cCfg.MagicLevel = MagicMythic

	c := NewCiv(g, cCfg)
	c.SetBio(b)
	c.GenerateCivilization()
	return c
}

func TestLivingLegends_ClansHousesFolkloreRuinsPlaguesFestivals(t *testing.T) {
	c := buildLivingLegendsTestCiv(t, 4242)

	// 1. Verify Tribes get evocative cultural/ecological Clan names instead of "T 29".
	if len(c.Tribes.Objects) == 0 {
		t.Fatalf("expected initial tribes to be placed")
	}
	for _, tr := range c.Tribes.Objects {
		name := tr.Name()
		if strings.HasPrefix(name, "T ") {
			t.Fatalf("expected evocative clan name, got legacy prefix %q", name)
		}
	}

	// 2. Verify Pre-History Ruins & Creation Myths exist immediately after GenerateCivilization.
	if len(c.Ruins) == 0 {
		t.Fatalf("expected Pre-History Ruins to be seeded at worldgen")
	}
	if len(c.CreationMyths) == 0 {
		t.Fatalf("expected Creation Myths to be generated for cultures")
	}

	// 3. Simulate years to let dynasties, feuds, ballads, prophecies, expeditions, plagues, and festivals unfold.
	years := 100
	if testing.Short() {
		years = 75
	}
	for y := 0; y < years; y++ {
		c.Tick()
		c.Geo.Calendar.TickYear()
	}

	if len(c.Houses) == 0 {
		t.Fatalf("expected Dynastic Houses to emerge over 120 years")
	}
	svg := c.Houses[0].RenderCrestSVG()
	if !strings.Contains(svg, "<svg") || !strings.Contains(svg, `clipPath id="shield"`) {
		t.Fatalf("expected valid heraldic SVG crest, got: %s", svg)
	}

	if len(c.Expeditions) == 0 {
		t.Fatalf("expected at least one Ruin Expedition over 120 years")
	}
	if len(c.Festivals) == 0 {
		t.Fatalf("expected at least one Grand Festival over 120 years")
	}
	if len(c.Ballads) == 0 {
		t.Fatalf("expected at least one Folk Ballad composed over 120 years")
	}
	if len(c.Prophecies) == 0 {
		t.Fatalf("expected at least one Prophecy uttered over 120 years")
	}

	// 4. Verify Chronicle export (JSON & Markdown) contains the new Living Legends sections.
	bundle := c.BuildStoryBundle(25)
	if len(bundle.Houses) == 0 || len(bundle.CreationMyths) == 0 || len(bundle.Ruins) == 0 {
		t.Fatalf("expected StoryBundle to include Houses, CreationMyths, and Ruins")
	}
	md := c.ExportChronicleMarkdown(25)
	if !strings.Contains(md, "## Great Dynastic Houses") || !strings.Contains(md, "## Creation Myths") {
		t.Fatalf("expected Markdown chronicle to include Houses and Creation Myths sections")
	}

	// 5. Verify Fallen City Ruin recording helper works cleanly.
	beforeRuins := len(c.Ruins)
	ru := c.recordFallenCityRuin("Testfall", c.Cities.Objects[0].ID, "catastrophic eruption", "timber halls")
	if ru == nil || len(c.Ruins) != beforeRuins+1 || ru.AgeKind != "Fallen City" {
		t.Fatalf("expected fallen city ruin to be recorded")
	}

	// 6. Verify full Archive JSON round-trip persistence for all Living Legends registries.
	c.Archive.SyncWorldState(c)
	outPath := filepath.Join(t.TempDir(), "living_legends_archive.json")
	if err := c.Archive.SaveJSON(outPath); err != nil {
		t.Fatalf("SaveJSON failed: %v", err)
	}
	loaded, err := LoadJSON(outPath)
	if err != nil {
		t.Fatalf("LoadJSON failed: %v", err)
	}
	if len(loaded.Houses) != len(c.Houses) {
		t.Fatalf("House count mismatch after JSON round-trip: got %d want %d", len(loaded.Houses), len(c.Houses))
	}
	if len(loaded.CreationMyths) != len(c.CreationMyths) {
		t.Fatalf("CreationMyth count mismatch after JSON round-trip: got %d want %d", len(loaded.CreationMyths), len(c.CreationMyths))
	}
	if len(loaded.Ruins) != len(c.Ruins) {
		t.Fatalf("Ruin count mismatch after JSON round-trip: got %d want %d", len(loaded.Ruins), len(c.Ruins))
	}
	if len(loaded.Expeditions) != len(c.Expeditions) {
		t.Fatalf("Expedition count mismatch after JSON round-trip: got %d want %d", len(loaded.Expeditions), len(c.Expeditions))
	}
	if len(loaded.Festivals) != len(c.Festivals) {
		t.Fatalf("Festival count mismatch after JSON round-trip: got %d want %d", len(loaded.Festivals), len(c.Festivals))
	}
	if len(loaded.Ballads) != len(c.Ballads) {
		t.Fatalf("Ballad count mismatch after JSON round-trip: got %d want %d", len(loaded.Ballads), len(c.Ballads))
	}
	if len(loaded.Prophecies) != len(c.Prophecies) {
		t.Fatalf("Prophecy count mismatch after JSON round-trip: got %d want %d", len(loaded.Prophecies), len(c.Prophecies))
	}

	t.Logf("Living Legends 120yr summary: Houses=%d, Feuds=%d, Myths=%d, Ballads=%d, Prophecies=%d, Ruins=%d, Expeditions=%d, Plagues=%d, Festivals=%d",
		len(c.Houses), len(c.HouseFeuds), len(c.CreationMyths), len(c.Ballads), len(c.Prophecies),
		len(c.Ruins), len(c.Expeditions), len(c.Plagues), len(c.Festivals))
}
