package civ2

import (
	"os"
	"path/filepath"
	"strings"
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
  assign:
    shop: "[shop_name]"
    mat: "[material]"
    hue: "[color]"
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
        - "{actor.name} opened [shop:quote] in {city.name} displaying [hue] [mat] amid #weather_omen#."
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
        - "Years later, [shop:quote] in {city.name} remained famed for its [hue] [mat]!"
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

	// Verify causal link AND persisted [shop] / [hue] / [mat] variables across years!
	sparkRec, ok1 := c.Archive.GetEvent(sparkEventID)
	echoRec, ok2 := c.Archive.GetEvent(echoEventID)
	if !ok1 || !ok2 || echoRec.CauseEventID != sparkEventID {
		t.Fatalf("expected delayed follow-up event %d to link CauseEventID=%d, got %+v", echoEventID, sparkEventID, echoRec)
	}
	if strings.Contains(sparkRec.Message, "[") || strings.Contains(echoRec.Message, "[") {
		t.Fatalf("expected all genstory tokens expanded in spark (%q) and echo (%q)", sparkRec.Message, echoRec.Message)
	}
	// Extract single-quoted shop name from sparkRec and confirm echoRec references the exact same shop!
	q1 := strings.IndexByte(sparkRec.Message, '\'')
	q2 := strings.IndexByte(sparkRec.Message[q1+1:], '\'')
	if q1 < 0 || q2 <= 0 {
		t.Fatalf("expected quoted shop name in spark message: %q", sparkRec.Message)
	}
	shopQuoted := sparkRec.Message[q1 : q1+q2+2]
	if !strings.Contains(echoRec.Message, shopQuoted) {
		t.Fatalf("expected follow-up event to reuse persisted shop %s; spark=%q echo=%q", shopQuoted, sparkRec.Message, echoRec.Message)
	}
	t.Logf("Cross-year genstory chain verified (%d -> %d): %s | FOLLOW-UP: %s",
		sparkEventID, echoEventID, sparkRec.Message, echoRec.Message)
}

func TestStoryletsBranchingStatusesAndPatientWait(t *testing.T) {
	tmpPacks := t.TempDir()
	plugDir := filepath.Join(tmpPacks, "branch_test_pack")
	if err := os.MkdirAll(filepath.Join(plugDir, "events"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugDir, "pack.yaml"), []byte(`
id: branch_test_pack
name: Branching & Status Test Pack
version: 1.0.0
load_order: 60
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugDir, "events", "branch.yaml"), []byte(`
events:
  - id: btest.branch_check
    title: Conditional Branching Test
    followup_only: true
    outcomes:
      - id: clumsy_path
        weight: 100
        when:
          - { check: actor_has_trait, args: { trait: Careless } }
        effects:
          - { op: add_status, who: actor, tag: lunatic_nudist, label: "Refuses to Wear Clothes" }
          - { op: set_epithet, who: actor, epithet: "the Barebutt", force: true }
          - { op: damage_reputation, who: actor, amount: severe }
          - { op: gain_archenemy, who: actor, target: target }
        text:
          - "{actor.name} fumbled spectacularly and went barebutt!"
      - id: fallback_path
        weight: 100
        fallback: true
        effects:
          - { op: usurp_throne, who: actor }
          - { op: boost_reputation, who: actor, amount: moderate }
        text:
          - "{actor.name} cleanly seized the throne of {city.name}!"

  - id: btest.cure_status
    title: Cure Status Test
    followup_only: true
    outcomes:
      - id: cured
        weight: 100
        when:
          - { check: actor_has_status, args: { tag: lunatic_nudist } }
        effects:
          - { op: remove_status, who: actor, tag: lunatic_nudist }
        text:
          - "{actor.name} put on breeches once more."

  - id: btest.patient_plotter
    title: Patient Plotter
    followup_only: true
    outcomes:
      - id: wait_for_quake
        weight: 100
        effects:
          - op: schedule_followup
            event: btest.quake_strike
            delay_min: 1
            delay_max: 1
            max_wait_years: 10
            on_timeout: btest.timed_out
            wait_until:
              - { check: recent_disaster, args: { kind: Earthquake, within_years: 2 } }
        text:
          - "{actor.name} waits patiently for the earth to shake."

  - id: btest.quake_strike
    title: Quake Strike
    followup_only: true
    outcomes:
      - id: struck
        weight: 100
        text:
          - "As the earthquake shook {city.name}, {actor.name} struck!"

  - id: btest.timed_out
    title: Plot Timed Out
    followup_only: true
    outcomes:
      - id: expired
        weight: 100
        text:
          - "{actor.name} grew tired of waiting and abandoned the scheme."
`), 0o644); err != nil {
		t.Fatal(err)
	}

	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 1200
	gCfg.NumPlates = 6
	gCfg.NumVolcanoes = 3
	g, err := geo.NewGeo(4242, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()
	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	cCfg := NewCivConfig()
	cCfg.SeedEntities = true
	cCfg.NumCultures = 3
	cCfg.NumCities = 5
	cCfg.NumCityStates = 2
	cCfg.NumEmpires = 1
	cCfg.NumTribes = 2
	cCfg.NumMiningTowns = 0
	cCfg.NumMiningGemsTowns = 0
	cCfg.NumQuarryTowns = 0
	cCfg.NumFarmingTowns = 0
	cCfg.NumTradingTowns = 0
	cCfg.NumDesertOasis = 0
	cCfg.NumOrganizedReligions = 1
	cCfg.PackDirs = []string{"../packs", tmpPacks}

	c := NewCiv(g, cCfg)
	c.SetBio(b)
	c.GenerateCivilization()

	for _, li := range c.Packs.LintIssues() {
		if li.Severity == "error" {
			t.Fatalf("unexpected pack lint error: %s", li.String())
		}
	}

	// Pick a city with a ruler and two living adult people.
	var city *City
	for _, ct := range c.Cities.Objects {
		if ct != nil && ct.GoverningPeople != nil && ct.GoverningPeople.Leadership != nil && ct.GoverningPeople.Leadership.Leader != nil {
			city = ct
			break
		}
	}
	if city == nil {
		t.Fatalf("expected a city with leadership")
	}
	origLeader := city.GoverningPeople.Leadership.Leader
	var actor, target *Person
	for _, p := range c.People {
		if p != nil && !p.Dead() && p != origLeader {
			if actor == nil {
				actor = p
			} else if target == nil {
				target = p
				break
			}
		}
	}
	if actor == nil || target == nil {
		t.Fatalf("expected at least two non-leader living people")
	}

	bundle := c.Packs.Bundle()
	findSt := func(id string) *StoryletContext {
		return &StoryletContext{
			People:   map[string]*Person{"actor": actor, "target": target},
			Cities:   map[string]*City{"city": city},
			RegionID: city.ID,
			Assigned: map[string]string{},
		}
	}
	getDef := func(id string) *StoryletContext {
		ctx := findSt(id)
		ctx.Storylet = bundle.StoryletsByID[id]
		if ctx.Storylet == nil {
			t.Fatalf("storylet %s not found in bundle", id)
		}
		return ctx
	}

	// 1. Careless actor hits conditional `clumsy_path`: sets status, forces epithet, damages rep, gains archenemy!
	carelessTr, _ := traitByName("Careless")
	actor.Traits |= carelessTr
	actor.NickName = "the Old"
	actor.Popularity = 0.80
	ctx1 := getDef("btest.branch_check")
	c.executeStorylet(ctx1.Storylet, ctx1, bundle)

	if !actor.HasStatus("lunatic_nudist", c.Geo.Calendar.GetYear()) {
		t.Fatalf("expected actor to have status lunatic_nudist")
	}
	if actor.NickName != "the Barebutt" {
		t.Fatalf("expected force set_epithet 'the Barebutt', got %q", actor.NickName)
	}
	if float64(actor.Popularity) >= 0.70 {
		t.Fatalf("expected severe damage_reputation, popularity=%.2f", actor.Popularity)
	}
	if bioRec, ok := c.Archive.GetPersonBiography(actor.ID); !ok || bioRec.Person == nil || len(bioRec.Person.Statuses) == 0 {
		t.Fatalf("expected Archive PersonRecord to persist Statuses, got %+v", bioRec)
	}

	// 2. Remove status via `btest.cure_status`!
	ctxCure := getDef("btest.cure_status")
	c.executeStorylet(ctxCure.Storylet, ctxCure, bundle)
	if actor.HasStatus("lunatic_nudist", c.Geo.Calendar.GetYear()) {
		t.Fatalf("expected lunatic_nudist status to be removed by cure storylet")
	}

	// 3. Remove Careless trait -> `clumsy_path` skipped -> `fallback_path` runs `usurp_throne`!
	actor.Traits &^= carelessTr
	ctx2 := getDef("btest.branch_check")
	c.executeStorylet(ctx2.Storylet, ctx2, bundle)
	if city.GoverningPeople.Leadership.Leader != actor {
		t.Fatalf("expected fallback outcome to usurp_throne for actor %s, leader is %v", actor.Name(), city.GoverningPeople.Leadership.Leader)
	}
	if !origLeader.HasStatus("deposed", c.Geo.Calendar.GetYear()) {
		t.Fatalf("expected former ruler %s to gain 'deposed' status", origLeader.Name())
	}

	// 4. Patient `wait_until` test: schedule wait for Earthquake; should NOT fire until an Earthquake actually happens!
	c.RecentDisasters = nil
	ctxPlot := getDef("btest.patient_plotter")
	c.executeStorylet(ctxPlot.Storylet, ctxPlot, bundle)

	// Advance 3 years without any earthquake.
	for i := 0; i < 3; i++ {
		c.Geo.Calendar.TickYear()
		c.tickStorylets()
	}
	if c.Storylets.Occurrences["btest.quake_strike"] > 0 {
		t.Fatalf("expected btest.quake_strike to wait until an Earthquake occurs")
	}
	// Now an Earthquake strikes! Next tick MUST fire btest.quake_strike immediately!
	c.RecentDisasters = append(c.RecentDisasters, DisasterRecord{
		Year:     c.Geo.Calendar.GetYear(),
		Kind:     "Earthquake",
		RegionID: city.ID,
	})
	c.Geo.Calendar.TickYear()
	c.tickStorylets()
	if c.Storylets.Occurrences["btest.quake_strike"] != 1 {
		t.Fatalf("expected btest.quake_strike to fire once after Earthquake, got %d", c.Storylets.Occurrences["btest.quake_strike"])
	}

	// 5. Timeout test: schedule again with NO earthquake for 12 years -> `btest.timed_out` must fire!
	c.RecentDisasters = nil
	ctxPlot2 := getDef("btest.patient_plotter")
	c.executeStorylet(ctxPlot2.Storylet, ctxPlot2, bundle)
	for i := 0; i < 13; i++ {
		c.Geo.Calendar.TickYear()
		c.tickStorylets()
	}
	if c.Storylets.Occurrences["btest.timed_out"] != 1 {
		t.Fatalf("expected btest.timed_out to fire when max_wait_years expired, got %d", c.Storylets.Occurrences["btest.timed_out"])
	}
}
