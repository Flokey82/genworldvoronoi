package civ2

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/contentpacks"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestGOAPPlanningReplanningAndCrossSchemeCollisions(t *testing.T) {
	// Create a deterministic test pack with:
	// - A guaranteed-failing primary gold step + guaranteed-succeeding fallback step (to verify dynamic replanning!)
	// - A co-conspirator recruiting step + lethal finale step (to verify cross-scheme collisions when one assassin kills another!)
	tmpPacks := t.TempDir()
	plugDir := filepath.Join(tmpPacks, "goap_test_pack")
	for _, sub := range []string{"goals", "actions"} {
		if err := os.MkdirAll(filepath.Join(plugDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(plugDir, "pack.yaml"), []byte(`
id: goap_test_pack
name: GOAP Collision Test Pack
version: 1.0.0
load_order: 70
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugDir, "goals", "test_goals.yaml"), []byte(`
goals:
  - id: gtest.replan_goal
    title: Replan Test Scheme
    priority: 10
    desired: [gtest_done]
    target_role: none
  - id: gtest.goat_revenge
    title: Stolen Goat Vendetta
    priority: 10
    desired: [gtest_goat_avenged]
    target_role: rival
    motive_templates:
      - "sworn vengeance because {target.name} stole their prized goat"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugDir, "actions", "test_actions.yaml"), []byte(`
actions:
  - id: gtest.cheap_failing_step
    title: Risky Shortcut
    requires: [in_city]
    provides: [gtest_token]
    base_cost: 2
    outcomes:
      - id: always_fails
        result: failure
        weight: 100
        text: ["{actor.name}'s risky shortcut in {city.name} went sideways!"]

  - id: gtest.reliable_backup_step
    title: Reliable Backup
    requires: [in_city]
    provides: [gtest_token]
    base_cost: 5
    outcomes:
      - id: always_works
        result: success
        weight: 100
        text: ["{actor.name} pivoted to a reliable backup in {city.name}."]

  - id: gtest.finish_replan
    title: Complete Replanned Arc
    requires: [gtest_token]
    provides: [gtest_done]
    consumes: [gtest_token]
    base_cost: 3
    outcomes:
      - id: finished
        result: success
        weight: 100
        text: ["{actor.name} finished the replanned arc in {city.name}!"]

  - id: gtest.recruit_goat_ally
    title: Recruit Goat Accomplice
    requires: [in_city]
    provides: [gtest_has_ally]
    base_cost: 2
    recruits_co_conspirator: true
    outcomes:
      - id: recruited
        result: success
        weight: 100
        text: ["{actor.name} recruited {co.name} in {city.name} over {motive}."]

  - id: gtest.strike_goat_thief
    title: Strike the Goat Thief
    requires: [gtest_has_ally, has_target]
    provides: [gtest_goat_avenged]
    consumes: [gtest_has_ally]
    base_cost: 3
    outcomes:
      - id: struck
        result: success
        weight: 100
        effects:
          - { op: kill_person, who: target, cause: "slain over a stolen goat by {actor.name}" }
        text: ["{actor.name} avenged the stolen goat against {target.name}!"]
`), 0o644); err != nil {
		t.Fatal(err)
	}

	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 1200
	gCfg.NumPlates = 6
	gCfg.NumVolcanoes = 3
	g, err := geo.NewGeo(7331, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()
	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	cCfg := NewCivConfig()
	cCfg.SeedEntities = true
	cCfg.NumCultures = 3
	cCfg.NumCities = 6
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

	// Pick a city and 4 living adult notables!
	var city *City
	for _, ct := range c.Cities.Objects {
		if ct != nil {
			city = ct
			break
		}
	}
	if city == nil {
		t.Fatalf("expected at least one city")
	}
	var cast []*Person
	for _, p := range c.People {
		if p != nil && !p.Dead() && p.Age >= ageOfAdulthood {
			p.City = city
			cast = append(cast, p)
			if len(cast) == 5 {
				break
			}
		}
	}
	if len(cast) < 4 {
		t.Fatalf("expected at least 4 living adult people, got %d", len(cast))
	}
	planner, assassinA, assassinB, victimD := cast[0], cast[1], cast[2], cast[3]
	bundle := c.Packs.Bundle()

	// 1. Dynamic Replanning test: starts with cheap_failing_step -> fails -> replans to reliable_backup_step -> succeeds!
	replanArc := c.StartGOAPArc(planner, nil, city, bundle.GoalsByID["gtest.replan_goal"])
	if replanArc == nil || len(replanArc.PlannedQueue) != 2 || replanArc.PlannedQueue[0] != "gtest.cheap_failing_step" {
		t.Fatalf("expected initial plan to start with gtest.cheap_failing_step, got %+v", replanArc)
	}
	// Step 1 fails & triggers live A* replanning!
	c.advanceGOAPArc(replanArc, bundle)
	if replanArc.Replans != 1 || len(replanArc.PlannedQueue) != 2 || replanArc.PlannedQueue[0] != "gtest.reliable_backup_step" {
		t.Fatalf("expected replan to pivot to gtest.reliable_backup_step, replans=%d queue=%v", replanArc.Replans, replanArc.PlannedQueue)
	}
	// Step 2 (backup) succeeds, Step 3 (finish) succeeds!
	c.advanceGOAPArc(replanArc, bundle)
	c.advanceGOAPArc(replanArc, bundle)
	if replanArc.Status != "Succeeded" || len(replanArc.Steps) != 3 {
		t.Fatalf("expected replanned arc to succeed in 3 recorded steps, status=%s steps=%d", replanArc.Status, len(replanArc.Steps))
	}

	// 2. Cross-Scheme Collision test ("Assassin A kills Assassin B over a stolen goat while B is plotting against Victim D!"):
	assassinB.AddGrudge(victimD, "insulted their lineage", c.Geo.Calendar.GetYear(), 0.9)
	arcB := c.StartGOAPArc(assassinB, victimD, city, bundle.GoalsByID["gtest.goat_revenge"])
	if arcB == nil {
		t.Fatalf("expected assassinB to start scheme against victimD")
	}
	// Advance B by 1 step so B recruits a real co-conspirator!
	c.advanceGOAPArc(arcB, bundle)
	if len(arcB.CoConspiratorIDs) == 0 {
		t.Fatalf("expected assassinB to have recruited a co-conspirator before collision")
	}

	// Meanwhile, Assassin A holds a grudge against Assassin B over a STOLEN GOAT!
	assassinA.AddGrudge(assassinB, "stole their prized goat", c.Geo.Calendar.GetYear(), 0.95)
	arcA := c.StartGOAPArc(assassinA, assassinB, city, bundle.GoalsByID["gtest.goat_revenge"])
	if arcA == nil {
		t.Fatalf("expected assassinA to start stolen-goat scheme against assassinB")
	}

	// Advance A through recruit -> strike! When A kills B, B's independent scheme MUST be disrupted automatically!
	c.advanceGOAPArc(arcA, bundle)
	c.advanceGOAPArc(arcA, bundle)

	if arcA.Status != "Succeeded" {
		t.Fatalf("expected assassinA's goat-revenge scheme to succeed, got %s", arcA.Status)
	}
	if !assassinB.Dead() {
		t.Fatalf("expected assassinB to be killed by assassinA")
	}
	if arcB.Status != "Disrupted" {
		t.Fatalf("expected assassinB's independent scheme to be Disrupted upon death, got %s", arcB.Status)
	}
	if len(arcB.Steps) < 2 || arcB.Steps[len(arcB.Steps)-1].Status != "disrupted" {
		t.Fatalf("expected disruption aftermath step recorded on arcB, got %+v", arcB.Steps)
	}
	t.Logf("Cross-scheme collision verified! A=%s (%s) killed B=%s -> B's scheme status=%s exposed=%v note=%q",
		assassinA.Name(), arcA.Motive, assassinB.Name(), arcB.Status, arcB.PubliclyExposed, arcB.ExposureNote)

	// 2b. Verify Target Pre-emption ("Someone else kills the target before the plotter finishes!"):
	if len(cast) >= 5 {
		plotterE := cast[4]
		arcE := c.StartGOAPArc(plotterE, victimD, city, bundle.GoalsByID["gtest.goat_revenge"])
		if arcE == nil {
			t.Fatalf("expected plotterE to start scheme against victimD")
		}
		// assassinA beats plotterE to victimD!
		c.killPersonWithKiller(victimD, "ambushed in a tavern brawl", assassinA)
		if arcE.Status != "Disrupted" {
			t.Fatalf("expected plotterE's scheme to be Disrupted when victimD was pre-emptively killed, got %s", arcE.Status)
		}
		if len(arcE.Steps) == 0 || arcE.Steps[len(arcE.Steps)-1].ActionID != "collision.target_gone" {
			t.Fatalf("expected collision.target_gone step on arcE, got %+v", arcE.Steps)
		}
		t.Logf("Stolen-kill pre-emption verified! %s", arcE.Steps[len(arcE.Steps)-1].Message)
	}

	// 3. Cross-Pack Action Discovery: check that coastal city includes maritime_tales smuggling action for core goals!
	var coastalCity *City
	for _, ct := range c.Cities.Objects {
		if ct != nil && c.isRegionCoastal(ct.ID) {
			coastalCity = ct
			break
		}
	}
	if coastalCity != nil && bundle.ActionsByID["maritime.action.smuggle_contraband"] != nil {
		facts := contentpacks.FactSet{"in_city": true, "in_coastal_city": true}
		res := contentpacks.PlanGOAP(facts, []string{"has_gold"}, bundle.Actions, contentpacks.PlanOptions{})
		if !res.Found || len(res.Actions) == 0 || res.Actions[0].ID != "maritime.action.smuggle_contraband" {
			t.Fatalf("expected coastal planner to discover drop-in maritime.action.smuggle_contraband (cost 4), got %+v", res)
		}
		t.Logf("Cross-pack GOAP discovery verified: coastal actor organically picked %s!", res.Actions[0].ID)
	}

	// 4. Verify Love -> Obsession -> Marriage/Hatred & Kids' Prank item theft + Grudge!
	suitor, beloved := planner, cast[4]
	suitor.Spouse, beloved.Spouse = nil, nil
	ctxLove := c.makeGOAPContext(suitor, beloved, nil, city, map[string]string{}, nil)
	c.applyStoryletEffect(contentpacks.EffectDef{
		Op:     "set_obsession",
		Params: map[string]any{"who": "actor", "target": "target", "kind": "Obsession", "reason": "moonlit infatuation"},
	}, ctxLove, bundle, 0)
	if !suitor.HasStatus("lovesick_obsessed", c.Geo.Calendar.GetYear()) || suitor.TopObsession() == nil {
		t.Fatalf("expected suitor to gain lovesick_obsessed status & Obsession record")
	}
	c.applyStoryletEffect(contentpacks.EffectDef{
		Op:     "flip_obsession_to_hate",
		Params: map[string]any{"who": "actor", "target": "target", "reason": "mocked at court"},
	}, ctxLove, bundle, 0)
	if suitor.HasStatus("lovesick_obsessed", c.Geo.Calendar.GetYear()) || suitor.TopGrudge() == nil {
		t.Fatalf("expected flip_obsession_to_hate to clear lovesick status and create a real Grudge")
	}
	c.applyStoryletEffect(contentpacks.EffectDef{
		Op:     "marry_person",
		Params: map[string]any{"who": "actor", "target": "target"},
	}, ctxLove, bundle, 0)
	if suitor.Spouse != beloved || beloved.Spouse != suitor {
		t.Fatalf("expected marry_person to wed suitor and beloved")
	}

	// Kids' Prank storylet spawns a stolen keepsake item into the kid's Artifacts!
	prankSt := bundle.StoryletsByID["core.kids_ridiculous_prank"]
	if prankSt == nil {
		t.Fatalf("expected core.kids_ridiculous_prank in core bundle")
	}
	prevArts := len(suitor.Artifacts)
	prankCtx := c.makeGOAPContext(suitor, beloved, nil, city, map[string]string{}, nil)
	prankCtx.Storylet = prankSt
	c.executeStorylet(prankSt, prankCtx, bundle)
	if len(suitor.Artifacts) <= prevArts {
		t.Fatalf("expected kids prank storylet to place a stolen keepsake into actor's Artifacts")
	}
}
