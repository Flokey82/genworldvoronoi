package contentpacks

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedCoreAndDropInPacks(t *testing.T) {
	// Load embedded core + repository drop-in packs (../packs).
	mgr, err := Load([]string{"../packs"}, nil)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	summaries := mgr.Summaries()
	if len(summaries) < 3 {
		t.Fatalf("expected core + maritime_tales + arcane_anomalies (>=3 packs), got %d", len(summaries))
	}

	// Zero lint errors across embedded core and both shipped drop-in packs!
	for _, li := range mgr.LintIssues() {
		if li.Severity == "error" {
			t.Fatalf("unexpected lint error in shipped packs: %s", li.String())
		}
	}

	b := mgr.Bundle()
	if len(b.Ruins) < 10 {
		t.Fatalf("expected merged ruins from core + maritime_tales (>=10), got %d", len(b.Ruins))
	}
	if len(b.Storylets) < 9 {
		t.Fatalf("expected merged storylets from all packs (>=9), got %d", len(b.Storylets))
	}

	// Verify toggling a pack disables its content cleanly.
	beforeCount := len(b.Storylets)
	if !mgr.SetPackEnabled("arcane_anomalies", false) {
		t.Fatalf("SetPackEnabled(arcane_anomalies, false) returned false")
	}
	afterCount := len(mgr.Bundle().Storylets)
	if afterCount >= beforeCount {
		t.Fatalf("expected disabling arcane_anomalies to reduce storylets: before=%d after=%d", beforeCount, afterCount)
	}
	mgr.SetPackEnabled("arcane_anomalies", true)
}

func TestPhraseBankGrammarModifiersAndAntiRepetition(t *testing.T) {
	pb := NewPhraseBank()
	pb.Set("mood", []PhraseEntry{
		{Text: "quiet awe", Weight: 1},
		{Text: "bitter silence", Weight: 1},
	}, true)
	pb.Set("line", []PhraseEntry{
		{Text: "{actor.name} held {item|a} in #mood# ({city.name|upper}).", Weight: 1, When: map[string][]string{"climate": {"Cold Subpolar"}}},
		{Text: "{actor.name} rested.", Weight: 1},
	}, true)

	rng := rand.New(rand.NewSource(7))
	out, ok := pb.Render("line",
		map[string]string{"actor.name": "Alden", "item": "obsidian key", "city.name": "frosthall"},
		map[string]string{"climate": "Cold Subpolar"},
		rng,
	)
	if !ok {
		t.Fatalf("expected phrase render to succeed")
	}
	if !strings.Contains(out, "an obsidian key") || !strings.Contains(out, "(FROSTHALL)") {
		t.Fatalf("expected modifiers {item|a} and {city.name|upper} to render, got %q", out)
	}
	if strings.Contains(out, "#mood#") {
		t.Fatalf("expected #mood# grammar symbol to expand, got %q", out)
	}

	// Anti-repetition LRU check across 2 distinct entries.
	pb.Set("pair", []PhraseEntry{{Text: "A", Weight: 1}, {Text: "B", Weight: 1}}, true)
	first, _ := pb.Render("pair", nil, nil, rng)
	second, _ := pb.Render("pair", nil, nil, rng)
	if first == second {
		t.Fatalf("expected LRU anti-repetition to avoid consecutive identical draws, got %q twice", first)
	}
}

func TestDropInReplaceAndValidatorCatchesErrors(t *testing.T) {
	tmp := t.TempDir()
	packDir := filepath.Join(tmp, "broken_pack")
	if err := os.MkdirAll(filepath.Join(packDir, "phrases"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(packDir, "events"), 0o755); err != nil {
		t.Fatal(err)
	}

	manifest := "id: broken_pack\nname: Broken Pack\nversion: 0.1.0\nload_order: 99\n"
	if err := os.WriteFile(filepath.Join(packDir, "pack.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	phrases := `
house.motto:
  replace: true
  entries:
    - "Only One Motto"
bad_ref:
  - "Points to #does_not_exist#"
`
	if err := os.WriteFile(filepath.Join(packDir, "phrases", "p.yaml"), []byte(phrases), 0o644); err != nil {
		t.Fatal(err)
	}
	events := `
- id: broken.ev
  title: Bad Event
  outcomes:
    - id: bad
      weight: 10
      effects:
        - { op: nonexistent_op }
        - { op: schedule_followup, event: missing.followup }
      text:
        - "Hello {actor.name}"
`
	if err := os.WriteFile(filepath.Join(packDir, "events", "e.yaml"), []byte(events), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr, err := Load([]string{tmp}, nil)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	// Verify replace: true overrode core house.motto!
	motto, ok := mgr.Bundle().Phrases.Render("house.motto", nil, nil, rand.New(rand.NewSource(1)))
	if !ok || motto != "Only One Motto" {
		t.Fatalf("expected replace:true override to produce 'Only One Motto', got %q", motto)
	}

	// Verify validator caught unresolved #symbol#, unknown effect op, and missing follow-up!
	var sawSym, sawOp, sawFollow bool
	for _, li := range mgr.LintIssues() {
		if strings.Contains(li.Message, "#does_not_exist#") {
			sawSym = true
		}
		if strings.Contains(li.Message, "nonexistent_op") {
			sawOp = true
		}
		if strings.Contains(li.Message, "missing.followup") {
			sawFollow = true
		}
	}
	if !sawSym || !sawOp || !sawFollow {
		t.Fatalf("validator missed expected issues (sym=%v, op=%v, followup=%v); got: %+v", sawSym, sawOp, sawFollow, mgr.LintIssues())
	}
}

func TestGenstoryBracketTokensAssignedReuseAndNestedGenerators(t *testing.T) {
	mgr, err := Load([]string{"../packs"}, nil)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	pb := mgr.Bundle().Phrases
	rng := rand.New(rand.NewSource(42))

	// 1. Variable assignment & reuse ([pet/animal:a] -> [pet:nounplural]), fixed override ([hero]), and go_gens pools ([mat/material], [hue/color]).
	assigned := map[string]string{
		"hero":   "Lyra",
		"[hero]": "Lyra",
		"owner":  "Lyra",
	}
	out := pb.ExpandWithState(
		"[hero:quote] opened [shop/shop_name:quote] selling [mat/material] curios and [pet/animal:a] figurine dyed [hue/color]. Everyone admired the [hue] [pet:nounplural] at [shop]!",
		map[string]string{"place": "Oakhaven"},
		map[string]string{"climate": "Temperate"},
		assigned,
		rng,
	)
	if strings.Contains(out, "[") || strings.Contains(out, "]") {
		t.Fatalf("expected all genstory tokens to expand cleanly, got %q", out)
	}
	if !strings.HasPrefix(out, "'Lyra' opened '") {
		t.Fatalf("expected fixed [hero:quote] override to render `'Lyra'`, got %q", out)
	}
	if assigned["shop"] == "" || assigned["pet"] == "" || assigned["mat"] == "" || assigned["hue"] == "" {
		t.Fatalf("expected assigned variables to be stored for reuse, got %+v", assigned)
	}
	// Ensure [shop] was reused verbatim in the second sentence!
	if strings.Count(out, assigned["shop"]) < 2 {
		t.Fatalf("expected stored [shop]=%q to appear twice in %q", assigned["shop"], out)
	}

	// 2. Test nested forbidden_tome (which nests built-in genbooks book_title + color + material) & alliterative tavern_name!
	tome, ok := pb.RenderGenerator("forbidden_tome", map[string]string{"place": "Oakhaven"}, nil, nil, rng)
	if !ok || tome == "" || strings.Contains(tome, "[") {
		t.Fatalf("expected clean forbidden_tome generation, got %q (ok=%v)", tome, ok)
	}
	tavern, ok := pb.RenderGenerator("tavern_name", nil, nil, nil, rng)
	if !ok || tavern == "" || strings.Contains(tavern, "[") {
		t.Fatalf("expected clean alliterative tavern_name generation, got %q (ok=%v)", tavern, ok)
	}

	// 3. Validator catches unknown :modifier and unresolved /pool in [var/pool:mod].
	badPack := &LoadedPack{
		Manifest: PackManifest{ID: "bad_genstory"},
		Phrases: map[string]PhrasePoolDef{
			"bad": {Entries: []PhraseEntry{{Text: "[x/no_such_pool:no_such_mod]"}}},
		},
		PhraseFiles: map[string]string{"bad": "phrases/bad.yaml"},
	}
	issues := Validate([]*LoadedPack{badPack}, mgr.Bundle(), nil, nil)
	var sawPool, sawMod bool
	for _, li := range issues {
		if strings.Contains(li.Message, "no_such_pool") {
			sawPool = true
		}
		if strings.Contains(li.Message, "no_such_mod") {
			sawMod = true
		}
	}
	if !sawPool || !sawMod {
		t.Fatalf("expected validator to flag both unresolved pool (%v) and unknown modifier (%v); got %+v", sawPool, sawMod, issues)
	}
	t.Logf("Sample genstory output: %s | Tome: %s | Tavern: %s", out, tome, tavern)
}
