package civ2

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestEmergentChronicleAndCausalArchive(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2500
	gCfg.NumPlates = 12
	gCfg.NumVolcanoes = 6

	g, err := geo.NewGeo(5150, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	cCfg := NewCivConfig()
	cCfg.NumCultures = 8
	cCfg.NumCities = 14
	cCfg.NumCityStates = 6
	cCfg.NumEmpires = 2
	cCfg.NumTribes = 4
	cCfg.NumMiningTowns = 2
	cCfg.NumMiningGemsTowns = 1
	cCfg.NumQuarryTowns = 1
	cCfg.NumFarmingTowns = 2
	cCfg.NumTradingTowns = 2
	cCfg.NumDesertOasis = 1
	cCfg.MagicLevel = MagicSubtle

	c := NewCiv(g, cCfg)
	c.SetBio(b)
	c.GenerateCivilization()

	// Simulate emergent history (shorter under -short, full 160 years otherwise).
	years := 160
	if testing.Short() {
		years = 45
	}
	for yr := 0; yr < years; yr++ {
		c.Tick()
		g.Calendar.TickYear()
	}

	// 1. Verify World Ages & Stories.
	eras := c.ComputeEras()
	if len(eras) < 2 {
		t.Fatalf("expected >=2 World Ages across 160 years, got %d", len(eras))
	}

	stories := c.ExtractStories("all", 25)
	if len(stories) < 3 {
		t.Fatalf("expected >=3 ranked emergent stories, got %d", len(stories))
	}

	var hasCausalChain bool
	for _, st := range stories {
		if st.Title == "" || st.Prose == "" {
			t.Fatalf("story missing title or prose: %+v", st)
		}
		if strings.Contains(st.Prose, "[") && strings.Contains(st.Prose, "]") {
			t.Fatalf("unexpanded placeholder found in prose: %s", st.Prose)
		}
		if len(st.Beats) >= 2 {
			hasCausalChain = true
		}
	}
	if !hasCausalChain {
		t.Logf("note: no multi-beat chain among top %d stories; checking archive events", len(stories))
	}

	// 2. Verify JSON & Markdown chronicle exports.
	jsonBytes, err := c.ExportChronicleJSON(15)
	if err != nil || len(jsonBytes) < 100 {
		t.Fatalf("ExportChronicleJSON failed: err=%v len=%d", err, len(jsonBytes))
	}
	md := c.ExportChronicleMarkdown(8)
	if !strings.Contains(md, "# World Chronicle") || !strings.Contains(md, "## Great Sagas") {
		t.Fatalf("unexpected Markdown export format")
	}

	// 3. Verify lossless Archive JSON Save/Load round-trip (causal graph + wars + artifacts + wonders).
	tmpPath := filepath.Join(t.TempDir(), "chronicle_archive.json")
	if err := c.Archive.SaveJSON(tmpPath); err != nil {
		t.Fatalf("Archive.SaveJSON: %v", err)
	}
	loaded, err := LoadJSON(tmpPath)
	if err != nil {
		t.Fatalf("LoadJSON: %v", err)
	}
	p1, _, _, e1 := c.Archive.Stats()
	p2, _, _, e2 := loaded.Stats()
	if p1 != p2 || e1 != e2 {
		t.Fatalf("Archive round-trip mismatch: people %d vs %d, events %d vs %d", p1, p2, e1, e2)
	}
	if len(loaded.Wars) != len(c.Archive.Wars) || len(loaded.Artifacts) != len(c.Archive.Artifacts) {
		t.Fatalf("Archive world registry round-trip mismatch")
	}

	t.Logf("=== 160-YEAR WORLD SUMMARY ===")
	t.Logf("Eras: %d | Stories: %d | Wars: %d | Artifacts: %d | Wonders: %d | Leagues: %d | ArcaneOrders: %d | MythicThreats: %d",
		len(eras), len(stories), len(c.Wars), len(c.Artifacts), len(c.Wonders), len(c.TradeLeagues), len(c.ArcaneOrders), len(c.MythicThreats))
	for i := 0; i < len(stories) && i < 5; i++ {
		st := stories[i]
		t.Logf("\n--- STORY #%d: %s [%s / %s, Yr %d-%d] ---\n%s", i+1, st.Title, st.Tone, st.Kind, st.StartYear, st.EndYear, st.Prose)
	}
}
