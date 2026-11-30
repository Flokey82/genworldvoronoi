package civ2

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestStoryletsFollowUpsAndPluginHooks(t *testing.T) {
	// Create a temporary custom drop-in pack that tests:
	// 1. A custom Go Predicate hook ("always_ready")
	// 2. A custom Go Effect hook ("award_plugin_boon")
	// 3. A delayed follow-up storylet chain (CauseEventID linkage)
	tmpPacks := t.TempDir()
	plugDir := filepath.Join(tmpPacks, "plugin_test_pack")
	if err := os.MkdirAll(filepath.Join(plugDir, "events"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugDir, "pack.yaml"), []byte(`
id: plugin_test_pack
name: Plugin Hook Test Pack
version: 1.0.0
load_order: 50
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugDir, "events", "chain.yaml"), []byte(`
- id: plug.spark
  title: The Plugin Spark
  weight: 500
  cooldown_years: 50
  drama_weight: 8.5
  tags: [mystery, triumph]
  when:
    - { check: always_ready }
  roles:
    actor:
      kind: person
      filter: { alive: true, min_age: 18 }
    city:
      kind: city
      from: actor.city
  outcomes:
    - id: sparked
      weight: 100
      effects:
        - { op: award_plugin_boon, bonus: 77 }
        - { op: schedule_followup, event: plug.echo, delay_min: 1, delay_max: 2 }
      text:
        - "{actor.name} witnessed a brilliant omen over {city.name} amid #weather_omen#."
- id: plug.echo
  title: The Plugin Echo
  followup_only: true
  drama_weight: 9.0
  tags: [mystery, triumph]
  outcomes:
    - id: fulfilled
      weight: 100
      effects:
        - { op: add_epithet, who: actor, epithet: "the Echo-Born" }
      text:
        - "The omen returned to {actor.name} in {city.name}, fulfilling the marvel!"
`), 0o644); err != nil {
		t.Fatal(err)
	}

	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 1400
	gCfg.NumPlates = 6
	gCfg.NumVolcanoes = 4
	g, err := geo.NewGeo(9090, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	cCfg := NewCivConfig()
	cCfg.SeedEntities = true
	cCfg.NumCultures = 4
	cCfg.NumCities = 6
	cCfg.NumCityStates = 3
	cCfg.NumEmpires = 1
	cCfg.NumTribes = 4
	cCfg.NumMiningTowns = 0
	cCfg.NumMiningGemsTowns = 0
	cCfg.NumQuarryTowns = 0
	cCfg.NumFarmingTowns = 0
	cCfg.NumTradingTowns = 0
	cCfg.NumDesertOasis = 0
	cCfg.NumOrganizedReligions = 2
	cCfg.MagicLevel = MagicMythic
	cCfg.PackDirs = []string{"../packs", tmpPacks}

	c := NewCiv(g, cCfg)
	c.SetBio(b)

	customEffectCalled := 0
	c.RegisterPredicate("always_ready", func(m *Civ, ctx *StoryletContext, args map[string]any) bool {
		return true
	})
	c.RegisterEffect("award_plugin_boon", func(m *Civ, ctx *StoryletContext, params map[string]any) error {
		customEffectCalled++
		if actor := ctx.People["actor"]; actor != nil {
			actor.Gold += 77
		}
		return nil
	})

	c.GenerateCivilization()

	// Ensure zero lint errors once custom hooks are registered!
	for _, li := range c.Packs.LintIssues() {
		if li.Severity == "error" {
			t.Fatalf("unexpected pack lint error: %s", li.String())
		}
	}

	// Simulate 45 years so plug.spark fires, calls our Go plugin effect, and triggers plug.echo!
	for y := 0; y < 45; y++ {
		c.Tick()
		c.Geo.Calendar.TickYear()
	}

	if customEffectCalled == 0 {
		t.Fatalf("expected custom Go plugin effect award_plugin_boon to be invoked")
	}
	var sawSpark, sawEcho bool
	var sparkEventID, echoEventID int
	for _, rec := range c.Storylets.RecentFired {
		if rec.StoryletID == "plug.spark" {
			sawSpark = true
			sparkEventID = rec.EventID
		}
		if rec.StoryletID == "plug.echo" {
			sawEcho = true
			echoEventID = rec.EventID
		}
	}
	if !sawSpark || !sawEcho {
		t.Fatalf("expected both plug.spark (%v) and delayed follow-up plug.echo (%v) to fire; recent=%+v", sawSpark, sawEcho, c.Storylets.RecentFired)
	}

	// Verify causal link between spark and delayed follow-up in Archive!
	echoRec, ok := c.Archive.GetEvent(echoEventID)
	if !ok || echoRec.CauseEventID != sparkEventID {
		t.Fatalf("expected delayed follow-up event %d to link CauseEventID=%d, got %+v", echoEventID, sparkEventID, echoRec)
	}
	t.Logf("Storylets fired across 45 yrs: %d total (custom hook calls=%d, follow-up causal link verified %d -> %d)",
		len(c.Storylets.RecentFired), customEffectCalled, sparkEventID, echoEventID)
}
