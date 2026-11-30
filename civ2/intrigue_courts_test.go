package civ2

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Flokey82/genetics/geneticshuman"
	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestCourtsAndFormativeUpbringing(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2000
	gCfg.NumPlates = 10
	gCfg.NumVolcanoes = 4
	g, err := geo.NewGeo(606, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	cCfg := NewCivConfig()
	cCfg.NumCultures = 6
	cCfg.NumCities = 8
	cCfg.NumCityStates = 4
	cCfg.NumEmpires = 2
	cCfg.NumTribes = 4
	cCfg.NumMiningTowns = 1
	cCfg.NumMiningGemsTowns = 0
	cCfg.NumQuarryTowns = 0
	cCfg.NumFarmingTowns = 1
	cCfg.NumTradingTowns = 0
	cCfg.NumDesertOasis = 0

	c := NewCiv(g, cCfg)
	c.SetBio(b)
	c.GenerateCivilization()

	// 1. Verify Royal Courts & Tribal Councils staff tier-appropriate roles.
	c.tickCourts()
	summaries := c.GetCourtSummaries(20)
	if len(summaries) == 0 {
		t.Fatalf("expected populated courts & councils, got 0")
	}
	t.Logf("Staffed %d courts/councils; sample: %s (%s, ruler=%s, %d advisors)",
		len(summaries), summaries[0].EntityName, summaries[0].Kind, summaries[0].RulerName, len(summaries[0].Members))

	// 2. Verify Formative Childhood: Cruel parent -> Mirror vs. Rejection + Tutoring -> Education!
	cult := c.Cultures.Objects[0]
	cruelParent := c.newRandomPersonAt(cult.ID, cult, GenderMale, nil)
	cruelParent.Traits |= geneticshuman.TraitCruel
	cruelParent.Traits &^= geneticshuman.TraitKind

	tutor := c.newRandomPersonAt(cult.ID, cult, GenderFemale, nil)
	tutor.Traits |= geneticshuman.TraitKind | geneticshuman.TraitHonest
	tutor.Traits &^= geneticshuman.TraitCruel

	child := c.newRandomPersonAt(cult.ID, cult, GenderFemale, cruelParent)
	child.Age = 7
	child.Birth.Year = int(g.Calendar.GetYear()) - 7
	child.Personality.Agreeableness = 95 // Strongly predisposed to reject cruelty!
	child.TutorID = tutor.ID
	child.TutorName = tutor.Name()

	c.tickUpbringing(child) // Stage 1 (age 7): parental influence
	child.Age = 12
	c.tickUpbringing(child) // Stage 2 (age 12): tutoring
	child.Age = 18
	c.tickUpbringing(child) // Stage 3 (age 18): coming of age

	if len(child.UpbringingNotes) < 2 {
		t.Fatalf("expected >=2 formative upbringing notes, got %v", child.UpbringingNotes)
	}
	if child.Education == "" {
		t.Fatalf("expected finalized Education focus at age 18")
	}
	t.Logf("Upbringing sample for %s (Education=%s): %s", child.Name(), child.Education, strings.Join(child.UpbringingNotes, " | "))
}

func TestIntrigueMentalBreaksAndSchemes(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2000
	gCfg.NumPlates = 10
	gCfg.NumVolcanoes = 4
	g, err := geo.NewGeo(707, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	cCfg := NewCivConfig()
	cCfg.NumCultures = 6
	cCfg.NumCities = 10
	cCfg.NumCityStates = 4
	cCfg.NumEmpires = 2
	cCfg.NumTribes = 3
	cCfg.NumMiningTowns = 1
	cCfg.NumMiningGemsTowns = 0
	cCfg.NumQuarryTowns = 0
	cCfg.NumFarmingTowns = 1
	cCfg.NumTradingTowns = 1
	cCfg.NumDesertOasis = 0

	c := NewCiv(g, cCfg)
	c.SetBio(b)
	c.GenerateCivilization()

	// 1. Verify Stress >= 100 triggers a Fit of Rage on an Aggressive person!
	cult := c.Cultures.Objects[0]
	hothead := c.newRandomPersonAt(cult.ID, cult, GenderMale, nil)
	hothead.Traits |= geneticshuman.TraitAggressive
	hothead.Traits &^= geneticshuman.TraitCalm | geneticshuman.TraitContent
	c.addStress(hothead, 120.0, "a stinging court insult")
	if hothead.Stress >= 100.0 {
		t.Fatalf("expected Stress to reset after Mental Break, got %.1f", hothead.Stress)
	}
	var sawBreak bool
	for _, ev := range c.History.Events {
		if ev.Type == "mental_break" {
			sawBreak = true
			break
		}
	}
	if !sawBreak {
		t.Fatalf("expected a mental_break historical event after stress >= 100")
	}

	// 2. Tick 55 years (or 30 under -short) and verify Secrets, Rumors, Schemes & Archive persistence!
	years := 55
	if testing.Short() {
		years = 30
	}
	for yr := 0; yr < years; yr++ {
		c.Tick()
		g.Calendar.TickYear()
	}

	if len(c.Secrets) == 0 && len(c.Rumors) == 0 && len(c.Schemes) == 0 {
		t.Fatalf("expected intrigue activity (secrets/rumors/schemes) across %d years", years)
	}

	// Verify lossless Archive Save/Load round-trip of intrigue state!
	c.Archive.SyncWorldState(c)
	tmp := filepath.Join(t.TempDir(), "intrigue_archive.json")
	if err := c.Archive.SaveJSON(tmp); err != nil {
		t.Fatalf("SaveJSON: %v", err)
	}
	loaded, err := LoadJSON(tmp)
	if err != nil {
		t.Fatalf("LoadJSON: %v", err)
	}
	if len(loaded.Secrets) != len(c.Archive.Secrets) || len(loaded.Schemes) != len(c.Archive.Schemes) || len(loaded.Rumors) != len(c.Archive.Rumors) {
		t.Fatalf("intrigue archive round-trip mismatch")
	}

	t.Logf("%d-yr Intrigue summary: secrets=%d hooks=%d rumors=%d schemes=%d courts=%d",
		years, len(c.Secrets), len(c.Hooks), len(c.Rumors), len(c.Schemes), len(c.GetCourtSummaries(30)))
}
