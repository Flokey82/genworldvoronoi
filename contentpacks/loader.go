package contentpacks

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

//go:embed core
var embeddedCoreFS embed.FS

// Manager discovers, validates, merges, and hot-reloads content packs from both
// the embedded core pack and external drop-in pack directories.
type Manager struct {
	mu              sync.RWMutex
	dirs            []string
	packs           []*LoadedPack
	enabled         map[string]bool
	bundle          *CompiledBundle
	lintIssues      []LintIssue
	extraPredicates []string
	extraEffects    []string
}

// Load initializes a Manager from the embedded core pack plus all drop-in pack
// folders found under dirs. Pack IDs in disabled start turned off.
func Load(dirs []string, disabled []string) (*Manager, error) {
	m := &Manager{
		dirs:    append([]string(nil), dirs...),
		enabled: make(map[string]bool),
	}
	for _, id := range disabled {
		id = strings.TrimSpace(id)
		if id != "" {
			m.enabled[id] = false
		}
	}
	if err := m.Reload(); err != nil {
		return nil, err
	}
	return m, nil
}

// RegisterKnownHooks informs the validator of custom Go plugin predicates and effects
// so pack linting recognizes them without warnings.
func (m *Manager) RegisterKnownHooks(predicates, effects []string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.extraPredicates = append(m.extraPredicates, predicates...)
	m.extraEffects = append(m.extraEffects, effects...)
	m.lintIssues = Validate(m.packs, m.bundle, m.extraPredicates, m.extraEffects)
}

// Reload re-reads the embedded core pack and all configured filesystem pack directories,
// recompiling the merged bundle and re-running the pack validator atomically.
func (m *Manager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var loaded []*LoadedPack
	seenIDs := make(map[string]bool)

	// 1. Always load embedded core pack first.
	coreSub, err := fs.Sub(embeddedCoreFS, "core")
	if err == nil {
		if p, err := loadPackFromFS(coreSub, "embedded://core", true); err == nil && p != nil {
			loaded = append(loaded, p)
			seenIDs[p.Manifest.ID] = true
		} else if err != nil {
			return fmt.Errorf("load embedded core pack: %w", err)
		}
	}

	// 2. Auto-discover drop-in packs from configured directories (deduplicating real paths).
	seenDirs := make(map[string]bool)
	for _, dir := range m.dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			abs = dir
		}
		if seenDirs[abs] {
			continue
		}
		seenDirs[abs] = true

		entries, err := os.ReadDir(abs)
		if err != nil {
			continue // Missing drop-in directory is completely optional.
		}
		for _, ent := range entries {
			if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
				continue
			}
			packDir := filepath.Join(abs, ent.Name())
			if !hasManifest(packDir) {
				continue
			}
			p, err := loadPackFromFS(os.DirFS(packDir), packDir, false)
			if err != nil {
				// Surface malformed pack cleanly as a lint error instead of crashing startup!
				m.lintIssues = append(m.lintIssues, LintIssue{
					Severity: "error",
					PackID:   ent.Name(),
					File:     packDir,
					Message:  err.Error(),
				})
				continue
			}
			if seenIDs[p.Manifest.ID] {
				// External pack with same ID overrides earlier copy (e.g. overriding core).
				for i, existing := range loaded {
					if existing.Manifest.ID == p.Manifest.ID {
						loaded[i] = p
						break
					}
				}
			} else {
				loaded = append(loaded, p)
				seenIDs[p.Manifest.ID] = true
			}
		}
	}

	// Sort deterministically by (LoadOrder, ID).
	sort.Slice(loaded, func(i, j int) bool {
		if loaded[i].Manifest.LoadOrder != loaded[j].Manifest.LoadOrder {
			return loaded[i].Manifest.LoadOrder < loaded[j].Manifest.LoadOrder
		}
		return loaded[i].Manifest.ID < loaded[j].Manifest.ID
	})

	// Preserve existing user toggles; initialize new packs from manifest default (true unless false).
	for _, p := range loaded {
		if _, exists := m.enabled[p.Manifest.ID]; !exists {
			def := true
			if p.Manifest.DefaultEnabled != nil {
				def = *p.Manifest.DefaultEnabled
			}
			m.enabled[p.Manifest.ID] = def
		}
	}

	m.packs = loaded
	m.recompileLocked()
	return nil
}

// SetPackEnabled enables or disables a loaded pack by ID and recompiles immediately.
func (m *Manager) SetPackEnabled(packID string, enabled bool) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	for _, p := range m.packs {
		if p.Manifest.ID == packID {
			found = true
			break
		}
	}
	if !found {
		return false
	}
	m.enabled[packID] = enabled
	m.recompileLocked()
	return true
}

// Bundle returns the active compiled bundle (safe for concurrent reads).
func (m *Manager) Bundle() *CompiledBundle {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.bundle
}

// LintIssues returns a copy of all validation issues across loaded packs.
func (m *Manager) LintIssues() []LintIssue {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]LintIssue(nil), m.lintIssues...)
}

// Summaries returns JSON-friendly metadata and counts for every loaded pack.
func (m *Manager) Summaries() []PackSummary {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	errByPack := make(map[string]int)
	warnByPack := make(map[string]int)
	for _, li := range m.lintIssues {
		if li.Severity == "error" {
			errByPack[li.PackID]++
		} else {
			warnByPack[li.PackID]++
		}
	}

	out := make([]PackSummary, 0, len(m.packs))
	for _, p := range m.packs {
		out = append(out, PackSummary{
			ID:            p.Manifest.ID,
			Name:          p.Manifest.Name,
			Version:       p.Manifest.Version,
			Author:        p.Manifest.Author,
			Description:   p.Manifest.Description,
			LoadOrder:     p.Manifest.LoadOrder,
			MinMagic:      p.Manifest.MinMagic,
			Themes:        append([]string(nil), p.Manifest.Themes...),
			Embedded:       p.Manifest.Embedded,
			SourcePath:     p.Manifest.SourcePath,
			Enabled:        m.enabled[p.Manifest.ID],
			PhraseKeys:     len(p.Phrases),
			GeneratorCount: len(p.Generators),
			StoryletCount:  len(p.Storylets),
			GoalCount:      len(p.Goals),
			ActionCount:    len(p.Actions),
			RuinCount:      len(p.Ruins),
			PlagueCount:    len(p.Plagues),
			BalladCount:    len(p.Ballads),
			ErrorCount:     errByPack[p.Manifest.ID],
			WarningCount:   warnByPack[p.Manifest.ID],
		})
	}
	return out
}

func (m *Manager) recompileLocked() {
	b := &CompiledBundle{
		Phrases:       NewPhraseBank(),
		StoryletsByID: make(map[string]*StoryletDef),
		GoalsByID:     make(map[string]*GoalDef),
		ActionsByID:   make(map[string]*ActionDef),
	}

	storyletIndex := make(map[string]int)
	goalIndex := make(map[string]int)
	actionIndex := make(map[string]int)
	for _, p := range m.packs {
		if !m.enabled[p.Manifest.ID] {
			continue
		}
		b.EnabledPackIDs = append(b.EnabledPackIDs, p.Manifest.ID)

		// Merge phrase pools.
		keys := make([]string, 0, len(p.Phrases))
		for k := range p.Phrases {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			pool := p.Phrases[k]
			b.Phrases.Set(k, pool.Entries, pool.Replace)
		}

		// Merge declarative nested generators (e.g. shop_name, relic_desc).
		gKeys := make([]string, 0, len(p.Generators))
		for k := range p.Generators {
			gKeys = append(gKeys, k)
		}
		sort.Strings(gKeys)
		for _, k := range gKeys {
			b.Phrases.SetGenerator(k, p.Generators[k])
		}

		// Merge registries.
		if p.RuinsReplace {
			b.Ruins = append([]RuinDef(nil), p.Ruins...)
		} else {
			b.Ruins = append(b.Ruins, p.Ruins...)
		}
		if p.PlaguesReplace {
			b.Plagues = append([]PlagueDef(nil), p.Plagues...)
		} else {
			b.Plagues = append(b.Plagues, p.Plagues...)
		}
		if p.BalladsReplace {
			b.Ballads = append([]BalladDef(nil), p.Ballads...)
		} else {
			b.Ballads = append(b.Ballads, p.Ballads...)
		}

		// Merge storylets (later packs with the same storylet ID replace earlier ones).
		for _, st := range p.Storylets {
			cp := st
			if idx, exists := storyletIndex[cp.ID]; exists {
				b.Storylets[idx] = cp
			} else {
				storyletIndex[cp.ID] = len(b.Storylets)
				b.Storylets = append(b.Storylets, cp)
			}
		}

		// Merge GOAP goals (later packs with the same ID override earlier ones).
		for _, g := range p.Goals {
			cp := g
			if idx, exists := goalIndex[cp.ID]; exists {
				b.Goals[idx] = cp
			} else {
				goalIndex[cp.ID] = len(b.Goals)
				b.Goals = append(b.Goals, cp)
			}
		}

		// Merge GOAP action blocks (drop-in packs add new building blocks usable by ALL goals!).
		for _, act := range p.Actions {
			cp := act
			if idx, exists := actionIndex[cp.ID]; exists {
				b.Actions[idx] = cp
			} else {
				actionIndex[cp.ID] = len(b.Actions)
				b.Actions = append(b.Actions, cp)
			}
		}
	}

	for i := range b.Storylets {
		b.StoryletsByID[b.Storylets[i].ID] = &b.Storylets[i]
	}
	for i := range b.Goals {
		b.GoalsByID[b.Goals[i].ID] = &b.Goals[i]
	}
	for i := range b.Actions {
		b.ActionsByID[b.Actions[i].ID] = &b.Actions[i]
	}

	m.bundle = b
	m.lintIssues = Validate(m.packs, m.bundle, m.extraPredicates, m.extraEffects)
}

func hasManifest(dir string) bool {
	for _, name := range []string{"pack.yaml", "pack.yml", "pack.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

func loadPackFromFS(fsys fs.FS, sourcePath string, embedded bool) (*LoadedPack, error) {
	var manifest PackManifest
	manifestLoaded := false
	for _, name := range []string{"pack.yaml", "pack.yml", "pack.json"} {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			continue
		}
		if err := unmarshalDoc(name, raw, &manifest); err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		manifestLoaded = true
		break
	}
	if !manifestLoaded {
		return nil, fmt.Errorf("missing pack.yaml / pack.json manifest")
	}
	if manifest.ID == "" {
		manifest.ID = filepath.Base(sourcePath)
	}
	if manifest.Name == "" {
		manifest.Name = manifest.ID
	}
	manifest.SourcePath = sourcePath
	manifest.Embedded = embedded

	lp := &LoadedPack{
		Manifest:       manifest,
		Phrases:        make(map[string]PhrasePoolDef),
		PhraseFiles:    make(map[string]string),
		Generators:     make(map[string]GeneratorDef),
		GeneratorFiles: make(map[string]string),
	}

	// Load phrases/*.{yaml,yml,json}
	if files, err := listDataFiles(fsys, "phrases"); err == nil {
		for _, path := range files {
			raw, err := fs.ReadFile(fsys, path)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			var doc map[string]PhrasePoolDef
			if err := unmarshalDoc(path, raw, &doc); err != nil {
				return nil, fmt.Errorf("parse %s: %w", path, err)
			}
			for k, pool := range doc {
				if existing, ok := lp.Phrases[k]; ok && !pool.Replace {
					existing.Entries = append(existing.Entries, pool.Entries...)
					lp.Phrases[k] = existing
				} else {
					lp.Phrases[k] = pool
				}
				lp.PhraseFiles[k] = path
			}
		}
	}

	// Load generators/*.{yaml,yml,json} (nested genstory-style text generators!)
	if files, err := listDataFiles(fsys, "generators"); err == nil {
		for _, path := range files {
			raw, err := fs.ReadFile(fsys, path)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			var gf GeneratorFile
			if err := unmarshalDoc(path, raw, &gf); err != nil {
				return nil, fmt.Errorf("parse %s: %w", path, err)
			}
			for k, def := range gf.Generators {
				lp.Generators[k] = def
				lp.GeneratorFiles[k] = path
			}
		}
	}

	// Load registries/*.{yaml,yml,json}
	if files, err := listDataFiles(fsys, "registries"); err == nil {
		for _, path := range files {
			raw, err := fs.ReadFile(fsys, path)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			var reg RegistryFile
			if err := unmarshalDoc(path, raw, &reg); err != nil {
				return nil, fmt.Errorf("parse %s: %w", path, err)
			}
			if len(reg.Ruins) > 0 {
				if reg.Replace {
					lp.RuinsReplace = true
					lp.Ruins = reg.Ruins
				} else {
					lp.Ruins = append(lp.Ruins, reg.Ruins...)
				}
			}
			if len(reg.Plagues) > 0 {
				if reg.Replace {
					lp.PlaguesReplace = true
					lp.Plagues = reg.Plagues
				} else {
					lp.Plagues = append(lp.Plagues, reg.Plagues...)
				}
			}
			if len(reg.Ballads) > 0 {
				if reg.Replace {
					lp.BalladsReplace = true
					lp.Ballads = reg.Ballads
				} else {
					lp.Ballads = append(lp.Ballads, reg.Ballads...)
				}
			}
		}
	}

	// Load events/*.{yaml,yml,json}
	if files, err := listDataFiles(fsys, "events"); err == nil {
		for _, path := range files {
			raw, err := fs.ReadFile(fsys, path)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			var sf StoryletFile
			if err := unmarshalDoc(path, raw, &sf); err != nil {
				return nil, fmt.Errorf("parse %s: %w", path, err)
			}
			for _, ev := range sf.Events {
				ev.PackID = manifest.ID
				ev.SourceFile = path
				if ev.Weight <= 0 {
					ev.Weight = 10
				}
				if ev.DramaWeight <= 0 {
					ev.DramaWeight = 7.4
				}
				lp.Storylets = append(lp.Storylets, ev)
			}
		}
	}

	// Load goals/*.{yaml,yml,json} (GOAP character goals)
	if files, err := listDataFiles(fsys, "goals"); err == nil {
		for _, path := range files {
			raw, err := fs.ReadFile(fsys, path)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			var gf GoalFile
			if err := unmarshalDoc(path, raw, &gf); err != nil {
				return nil, fmt.Errorf("parse %s: %w", path, err)
			}
			for _, g := range gf.Goals {
				g.PackID = manifest.ID
				g.SourceFile = path
				if g.Priority <= 0 {
					g.Priority = 10
				}
				if g.DramaWeight <= 0 {
					g.DramaWeight = 8.0
				}
				lp.Goals = append(lp.Goals, g)
			}
		}
	}

	// Load actions/*.{yaml,yml,json} (GOAP reusable action building blocks)
	if files, err := listDataFiles(fsys, "actions"); err == nil {
		for _, path := range files {
			raw, err := fs.ReadFile(fsys, path)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			var af ActionFile
			if err := unmarshalDoc(path, raw, &af); err != nil {
				return nil, fmt.Errorf("parse %s: %w", path, err)
			}
			for _, act := range af.Actions {
				act.PackID = manifest.ID
				act.SourceFile = path
				if act.BaseCost <= 0 {
					act.BaseCost = 5
				}
				if act.DramaWeight <= 0 {
					act.DramaWeight = 7.6
				}
				lp.Actions = append(lp.Actions, act)
			}
		}
	}

	return lp, nil
}

func listDataFiles(fsys fs.FS, subdir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, subdir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		low := strings.ToLower(ent.Name())
		if strings.HasSuffix(low, ".yaml") || strings.HasSuffix(low, ".yml") || strings.HasSuffix(low, ".json") {
			out = append(out, subdir+"/"+ent.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

func unmarshalDoc(filename string, raw []byte, dst any) error {
	if strings.HasSuffix(strings.ToLower(filename), ".json") {
		return json.Unmarshal(raw, dst)
	}
	return yaml.Unmarshal(raw, dst)
}
