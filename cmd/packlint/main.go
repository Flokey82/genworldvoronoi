package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Flokey82/genworldvoronoi/contentpacks"
)

func main() {
	dirs := os.Args[1:]
	if len(dirs) == 0 {
		dirs = []string{"packs"}
	}

	mgr, err := contentpacks.Load(dirs, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "packlint fatal: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("=== GenWorldVoronoi Content Pack Linter ===")
	for _, s := range mgr.Summaries() {
		src := s.SourcePath
		if s.Embedded {
			src = "embedded"
		}
		magic := s.MinMagic
		if magic == "" {
			magic = "None"
		}
		fmt.Printf("  [%s] %s v%s (order=%d, magic>=%s, phrases=%d, generators=%d, storylets=%d, goals=%d, actions=%d, ruins=%d, plagues=%d, ballads=%d) — %s\n",
			s.ID, s.Name, s.Version, s.LoadOrder, magic,
			s.PhraseKeys, s.GeneratorCount, s.StoryletCount, s.GoalCount, s.ActionCount, s.RuinCount, s.PlagueCount, s.BalladCount, src)
	}

	issues := mgr.LintIssues()
	errCount, warnCount := 0, 0
	for _, li := range issues {
		if li.Severity == "error" {
			errCount++
		} else {
			warnCount++
		}
		fmt.Printf("  %s\n", li.String())
	}

	fmt.Printf("\nSummary: %d packs loaded (%d phrase keys total) | %d errors, %d warnings\n",
		len(mgr.Summaries()), len(mgr.Bundle().Phrases.Keys()), errCount, warnCount)
	if len(dirs) > 0 {
		fmt.Printf("Scanned directories: %s\n", strings.Join(dirs, ", "))
	}
	if errCount > 0 {
		os.Exit(1)
	}
}
