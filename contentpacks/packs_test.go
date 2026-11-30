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
