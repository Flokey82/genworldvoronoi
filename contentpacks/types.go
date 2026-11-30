package contentpacks

import (
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

// PackManifest describes a content pack's metadata and activation rules.
type PackManifest struct {
	ID             string   `yaml:"id" json:"id"`
	Name           string   `yaml:"name" json:"name"`
	Version        string   `yaml:"version" json:"version"`
	Author         string   `yaml:"author" json:"author,omitempty"`
	Description    string   `yaml:"description" json:"description,omitempty"`
	LoadOrder      int      `yaml:"load_order" json:"load_order"`
	MinMagic       string   `yaml:"magic_min" json:"magic_min,omitempty"` // "", "None", "Subtle", "Mythic"
	Themes         []string `yaml:"themes" json:"themes,omitempty"`
	DefaultEnabled *bool    `yaml:"default_enabled" json:"default_enabled,omitempty"`

	// Runtime-populated provenance fields.
	SourcePath string `yaml:"-" json:"source_path"`
	Embedded   bool   `yaml:"-" json:"embedded"`
}

// PhraseEntry represents a single weighted, optionally context-tagged text variant.
// Authors can write either a bare string or an object { text, weight, when }.
type PhraseEntry struct {
	Text   string              `yaml:"text" json:"text"`
	Weight float64             `yaml:"weight,omitempty" json:"weight,omitempty"`
	When   map[string][]string `yaml:"when,omitempty" json:"when,omitempty"`
}

func (p *PhraseEntry) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		var s string
		if err := value.Decode(&s); err != nil {
			return err
		}
		p.Text = s
		p.Weight = 1.0
		return nil
	}
	type rawEntry PhraseEntry
	var r rawEntry
	if err := value.Decode(&r); err != nil {
		return err
	}
	if r.Weight <= 0 {
		r.Weight = 1.0
	}
	*p = PhraseEntry(r)
	return nil
}

func (p *PhraseEntry) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		p.Text = s
		p.Weight = 1.0
		return nil
	}
	type rawEntry PhraseEntry
	var r rawEntry
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	if r.Weight <= 0 {
		r.Weight = 1.0
	}
	*p = PhraseEntry(r)
	return nil
}

// PhrasePoolDef holds a set of phrase entries for one key, with optional replace semantics.
// Authors can write either a YAML/JSON list directly or { replace: true, entries: [...] }.
type PhrasePoolDef struct {
	Replace bool          `yaml:"replace,omitempty" json:"replace,omitempty"`
	Entries []PhraseEntry `yaml:"entries" json:"entries"`
}

func (p *PhrasePoolDef) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.SequenceNode {
		var entries []PhraseEntry
		if err := value.Decode(&entries); err != nil {
			return err
		}
		p.Entries = entries
		return nil
	}
	type rawPool PhrasePoolDef
	var r rawPool
	if err := value.Decode(&r); err != nil {
		return err
	}
	*p = PhrasePoolDef(r)
	return nil
}

func (p *PhrasePoolDef) UnmarshalJSON(data []byte) error {
	var entries []PhraseEntry
	if err := json.Unmarshal(data, &entries); err == nil {
		p.Entries = entries
		return nil
	}
	type rawPool PhrasePoolDef
	var r rawPool
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	*p = PhrasePoolDef(r)
	return nil
}

// RuinDef defines a seedable Pre-History Ruin catalog entry.
type RuinDef struct {
	ID       string   `yaml:"id,omitempty" json:"id,omitempty"`
	Name     string   `yaml:"name" json:"name"`
	Style    string   `yaml:"style" json:"style"`
	Lore     string   `yaml:"lore" json:"lore"`
	Relic    string   `yaml:"relic" json:"relic"`
	Climates []string `yaml:"climates,omitempty" json:"climates,omitempty"`
	Coastal  bool     `yaml:"coastal,omitempty" json:"coastal,omitempty"`
	MinMagic string   `yaml:"magic_min,omitempty" json:"magic_min,omitempty"`
}

// PlagueDef defines an epidemic or blight strain catalog entry.
type PlagueDef struct {
	ID       string `yaml:"id,omitempty" json:"id,omitempty"`
	Strain   string `yaml:"strain" json:"strain"`
	Name     string `yaml:"name" json:"name"`
	Fungal   bool   `yaml:"fungal,omitempty" json:"fungal,omitempty"`
	Coastal  bool   `yaml:"coastal,omitempty" json:"coastal,omitempty"`
	MinMagic string `yaml:"magic_min,omitempty" json:"magic_min,omitempty"`
}

// BalladDef defines a thematic 4-line ballad template.
type BalladDef struct {
	ID     string   `yaml:"id,omitempty" json:"id,omitempty"`
	Tag    string   `yaml:"tag" json:"tag"` // "mythic", "romance", "plague", "plague_cure", "intrigue", "wonder", "prophecy", "feud", "default"
	Title  string   `yaml:"title" json:"title"`
	Tone   string   `yaml:"tone" json:"tone"`
	Verses []string `yaml:"verses" json:"verses"`
}

// RegistryFile is the flexible container for files inside registries/.
type RegistryFile struct {
	Replace bool        `yaml:"replace,omitempty" json:"replace,omitempty"`
	Ruins   []RuinDef   `yaml:"ruins,omitempty" json:"ruins,omitempty"`
	Plagues []PlagueDef `yaml:"plagues,omitempty" json:"plagues,omitempty"`
	Ballads []BalladDef `yaml:"ballads,omitempty" json:"ballads,omitempty"`
}

// ConditionDef expresses a declarative trigger predicate evaluated against live world state.
type ConditionDef struct {
	Check string         `yaml:"check" json:"check"` // e.g. "has_active_war", "city_coastal", "magic_at_least", or custom plugin predicate
	Args  map[string]any `yaml:"args,omitempty" json:"args,omitempty"`
	Not   bool           `yaml:"not,omitempty" json:"not,omitempty"`
}

// RoleFilter restricts which living person, city, or culture can bind to a Storylet role.
type RoleFilter struct {
	Alive        *bool    `yaml:"alive,omitempty" json:"alive,omitempty"`
	MinAge       int      `yaml:"min_age,omitempty" json:"min_age,omitempty"`
	MaxAge       int      `yaml:"max_age,omitempty" json:"max_age,omitempty"`
	TraitsAny     []string `yaml:"traits_any,omitempty" json:"traits_any,omitempty"`
	TraitsNone    []string `yaml:"traits_none,omitempty" json:"traits_none,omitempty"`
	HasStatusAny  []string `yaml:"has_status_any,omitempty" json:"has_status_any,omitempty"`
	HasStatusNone []string `yaml:"has_status_none,omitempty" json:"has_status_none,omitempty"`
	EducationAny  []string `yaml:"education_any,omitempty" json:"education_any,omitempty"`
	CourtRoleAny  []string `yaml:"court_role_any,omitempty" json:"court_role_any,omitempty"`
	IsRuler       *bool    `yaml:"is_ruler,omitempty" json:"is_ruler,omitempty"`
	MinStress    float64  `yaml:"min_stress,omitempty" json:"min_stress,omitempty"`
	MinPop       int      `yaml:"min_pop,omitempty" json:"min_pop,omitempty"`
	Coastal      bool     `yaml:"coastal,omitempty" json:"coastal,omitempty"`
	ClimatesAny  []string `yaml:"climates_any,omitempty" json:"climates_any,omitempty"`
	MinLey       float64  `yaml:"min_ley,omitempty" json:"min_ley,omitempty"`
}

// RoleDef binds a named storylet participant ("actor", "target", "city", "culture").
type RoleDef struct {
	Kind   string     `yaml:"kind" json:"kind"`                     // "person", "city", "culture"
	From   string     `yaml:"from,omitempty" json:"from,omitempty"` // "", "random", "actor.city", "actor.culture", "actor.rival", "actor.spouse", "actor.ruler", "city.ruler"
	Filter RoleFilter `yaml:"filter,omitempty" json:"filter,omitempty"`
}

// WeightModDef adjusts an outcome's probability weight based on actor/city/world predicates.
type WeightModDef struct {
	If   string  `yaml:"if" json:"if"`     // e.g. "actor.trait:Brave", "actor.education:Intrigue", "city.has_role:Spymaster", "world.magic:Mythic"
	Mult float64 `yaml:"mult" json:"mult"` // multiplier > 0
}

// EffectDef describes one sandboxed world mutation performed by a Storylet outcome.
type EffectDef struct {
	Op     string         `yaml:"op" json:"op"`
	Params map[string]any `yaml:",inline" json:"params,omitempty"`
}

func (e *EffectDef) UnmarshalYAML(value *yaml.Node) error {
	var raw map[string]any
	if err := value.Decode(&raw); err != nil {
		return err
	}
	opVal, _ := raw["op"].(string)
	delete(raw, "op")
	// Also support nested "params:" map if authored explicitly.
	if nested, ok := raw["params"].(map[string]any); ok {
		for k, v := range nested {
			raw[k] = v
		}
		delete(raw, "params")
	}
	e.Op = opVal
	e.Params = raw
	return nil
}

func (e *EffectDef) UnmarshalJSON(data []byte) error {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	opVal, _ := raw["op"].(string)
	delete(raw, "op")
	if nested, ok := raw["params"].(map[string]any); ok {
		for k, v := range nested {
			raw[k] = v
		}
		delete(raw, "params")
	}
	e.Op = opVal
	e.Params = raw
	return nil
}

// OutcomeDef represents one conditional branch of a declarative Storylet or GOAP Action.
// Authors can gate specific branches with `when:` (e.g. only if weather is a storm,
// actor is careless, or actor has a tagged status) and mark a `fallback: true` branch!
type OutcomeDef struct {
	ID          string         `yaml:"id" json:"id"`
	Weight      float64        `yaml:"weight" json:"weight"`
	Result      string         `yaml:"result,omitempty" json:"result,omitempty"`             // GOAP actions: "success" (default), "messy", "failure", "abort"
	Fallback    bool           `yaml:"fallback,omitempty" json:"fallback,omitempty"`         // Used only if no conditional/normal outcome is eligible
	EventType   string         `yaml:"event_type,omitempty" json:"event_type,omitempty"`
	Tone        string         `yaml:"tone,omitempty" json:"tone,omitempty"`
	Tags        []string       `yaml:"tags,omitempty" json:"tags,omitempty"`
	When        []ConditionDef `yaml:"when,omitempty" json:"when,omitempty"`
	Modifiers   []WeightModDef `yaml:"modifiers,omitempty" json:"modifiers,omitempty"`
	Effects     []EffectDef    `yaml:"effects,omitempty" json:"effects,omitempty"`
	AddFacts    []string       `yaml:"add_facts,omitempty" json:"add_facts,omitempty"`       // Extra GOAP symbolic facts added by this outcome
	RemoveFacts []string       `yaml:"remove_facts,omitempty" json:"remove_facts,omitempty"` // Extra GOAP symbolic facts removed by this outcome
	Text        []string       `yaml:"text" json:"text"`
}

// GoalDef defines a declarative GOAP character goal (loaded from goals/*.yaml).
// Characters adopt goals driven by their vows, grudges, statuses, and traits,
// then use the A* GOAP planner to assemble a personalized multi-step Action graph!
type GoalDef struct {
	ID                string            `yaml:"id" json:"id"`
	PackID            string            `yaml:"-" json:"pack_id"`
	SourceFile        string            `yaml:"-" json:"source_file,omitempty"`
	Title             string            `yaml:"title" json:"title"`
	Description       string            `yaml:"description,omitempty" json:"description,omitempty"`
	MinMagic          string            `yaml:"magic_min,omitempty" json:"magic_min,omitempty"`
	Priority          float64           `yaml:"priority" json:"priority"`
	DramaWeight       float64           `yaml:"drama_weight,omitempty" json:"drama_weight,omitempty"`
	Tags              []string          `yaml:"tags,omitempty" json:"tags,omitempty"`
	Desired           []string          `yaml:"desired" json:"desired"`
	TargetRole        string            `yaml:"target_role,omitempty" json:"target_role,omitempty"` // "", "none", "rival", "ruler", "thief"
	ActorFilter       RoleFilter        `yaml:"actor_filter,omitempty" json:"actor_filter,omitempty"`
	When              []ConditionDef    `yaml:"when,omitempty" json:"when,omitempty"`
	PriorityModifiers []WeightModDef    `yaml:"priority_modifiers,omitempty" json:"priority_modifiers,omitempty"`
	Assign            map[string]string `yaml:"assign,omitempty" json:"assign,omitempty"`
	MotiveTemplates   []string          `yaml:"motive_templates,omitempty" json:"motive_templates,omitempty"`
}

// GoalFile allows authoring either a bare YAML list or `{ goals: [...] }`.
type GoalFile struct {
	Goals []GoalDef `yaml:"goals" json:"goals"`
}

func (gf *GoalFile) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.SequenceNode {
		var list []GoalDef
		if err := value.Decode(&list); err != nil {
			return err
		}
		gf.Goals = list
		return nil
	}
	type rawGF GoalFile
	var r rawGF
	if err := value.Decode(&r); err != nil {
		return err
	}
	*gf = GoalFile(r)
	return nil
}

func (gf *GoalFile) UnmarshalJSON(data []byte) error {
	var list []GoalDef
	if err := json.Unmarshal(data, &list); err == nil {
		gf.Goals = list
		return nil
	}
	type rawGF GoalFile
	var r rawGF
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	*gf = GoalFile(r)
	return nil
}

// ActionDef defines a reusable GOAP building block (loaded from actions/*.yaml).
// Any drop-in pack can contribute new actions that existing goals automatically discover!
type ActionDef struct {
	ID                   string            `yaml:"id" json:"id"`
	PackID               string            `yaml:"-" json:"pack_id"`
	SourceFile           string            `yaml:"-" json:"source_file,omitempty"`
	Title                string            `yaml:"title" json:"title"`
	MinMagic             string            `yaml:"magic_min,omitempty" json:"magic_min,omitempty"`
	DramaWeight          float64           `yaml:"drama_weight,omitempty" json:"drama_weight,omitempty"`
	Tags                 []string          `yaml:"tags,omitempty" json:"tags,omitempty"`
	Requires             []string          `yaml:"requires,omitempty" json:"requires,omitempty"`   // Symbolic preconditions (supports !fact)
	Provides             []string          `yaml:"provides,omitempty" json:"provides,omitempty"`   // Symbolic facts expected upon success
	Consumes             []string          `yaml:"consumes,omitempty" json:"consumes,omitempty"`   // Symbolic facts spent upon success
	BaseCost             float64           `yaml:"base_cost" json:"base_cost"`                     // Base A* cost (>= 1)
	CostModifiers        []WeightModDef    `yaml:"cost_modifiers,omitempty" json:"cost_modifiers,omitempty"`
	When                 []ConditionDef    `yaml:"when,omitempty" json:"when,omitempty"`
	WaitUntil            []ConditionDef    `yaml:"wait_until,omitempty" json:"wait_until,omitempty"`
	MaxWaitYears         int               `yaml:"max_wait_years,omitempty" json:"max_wait_years,omitempty"`
	RecruitsCoConspirator bool             `yaml:"recruits_co_conspirator,omitempty" json:"recruits_co_conspirator,omitempty"`
	Assign               map[string]string `yaml:"assign,omitempty" json:"assign,omitempty"`
	Outcomes             []OutcomeDef      `yaml:"outcomes" json:"outcomes"`
}

// ActionFile allows authoring either a bare YAML list or `{ actions: [...] }`.
type ActionFile struct {
	Actions []ActionDef `yaml:"actions" json:"actions"`
}

func (af *ActionFile) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.SequenceNode {
		var list []ActionDef
		if err := value.Decode(&list); err != nil {
			return err
		}
		af.Actions = list
		return nil
	}
	type rawAF ActionFile
	var r rawAF
	if err := value.Decode(&r); err != nil {
		return err
	}
	*af = ActionFile(r)
	return nil
}

func (af *ActionFile) UnmarshalJSON(data []byte) error {
	var list []ActionDef
	if err := json.Unmarshal(data, &list); err == nil {
		af.Actions = list
		return nil
	}
	type rawAF ActionFile
	var r rawAF
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	*af = ActionFile(r)
	return nil
}

// GeneratorDef defines a declarative nested genstory-style text generator
// (e.g., shop names, book titles, relic descriptions, tavern signs) that can be
// invoked as [var/generator_name:mod] from any phrase or storylet.
type GeneratorDef struct {
	Title        bool                `yaml:"title,omitempty" json:"title,omitempty"`
	Alliteration bool                `yaml:"alliteration,omitempty" json:"alliteration,omitempty"`
	Replace      bool                `yaml:"replace,omitempty" json:"replace,omitempty"`
	Mandatory    []string            `yaml:"mandatory,omitempty" json:"mandatory,omitempty"`
	Templates    []PhraseEntry       `yaml:"templates" json:"templates"`
	Pools        map[string][]string `yaml:"pools,omitempty" json:"pools,omitempty"`
}

// GeneratorFile allows authoring either `{ generators: { name: ... } }` or top-level map.
type GeneratorFile struct {
	Generators map[string]GeneratorDef `yaml:"generators" json:"generators"`
}

func (gf *GeneratorFile) UnmarshalYAML(value *yaml.Node) error {
	var raw map[string]yaml.Node
	if err := value.Decode(&raw); err != nil {
		return err
	}
	if genNode, ok := raw["generators"]; ok && len(raw) == 1 {
		var m map[string]GeneratorDef
		if err := genNode.Decode(&m); err != nil {
			return err
		}
		gf.Generators = m
		return nil
	}
	var m map[string]GeneratorDef
	if err := value.Decode(&m); err != nil {
		return err
	}
	gf.Generators = m
	return nil
}

func (gf *GeneratorFile) UnmarshalJSON(data []byte) error {
	var wrapped struct {
		Generators map[string]GeneratorDef `json:"generators"`
	}
	if err := json.Unmarshal(data, &wrapped); err == nil && len(wrapped.Generators) > 0 {
		gf.Generators = wrapped.Generators
		return nil
	}
	var m map[string]GeneratorDef
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	gf.Generators = m
	return nil
}

// StoryletDef defines a self-contained declarative world event with triggers,
// role bindings, trait-weighted outcomes, effects, and optional follow-up chains.
type StoryletDef struct {
	ID             string             `yaml:"id" json:"id"`
	PackID         string             `yaml:"-" json:"pack_id"`
	SourceFile     string             `yaml:"-" json:"source_file,omitempty"`
	Title          string             `yaml:"title" json:"title"`
	Weight         float64            `yaml:"weight" json:"weight"`
	CooldownYears  int64              `yaml:"cooldown_years,omitempty" json:"cooldown_years,omitempty"`
	MaxOccurrences int                `yaml:"max_occurrences,omitempty" json:"max_occurrences,omitempty"`
	MinMagic       string             `yaml:"magic_min,omitempty" json:"magic_min,omitempty"`
	FollowupOnly   bool               `yaml:"followup_only,omitempty" json:"followup_only,omitempty"`
	DramaWeight    float64            `yaml:"drama_weight,omitempty" json:"drama_weight,omitempty"`
	Tags           []string           `yaml:"tags,omitempty" json:"tags,omitempty"`
	Assign         map[string]string  `yaml:"assign,omitempty" json:"assign,omitempty"` // Fixed or generated [tokens] stored across outcomes & follow-ups!
	When           []ConditionDef     `yaml:"when,omitempty" json:"when,omitempty"`
	Roles          map[string]RoleDef `yaml:"roles,omitempty" json:"roles,omitempty"`
	Outcomes       []OutcomeDef       `yaml:"outcomes" json:"outcomes"`
}

// StoryletFile allows authoring either a bare YAML list or `{ events: [...] }`.
type StoryletFile struct {
	Events []StoryletDef `yaml:"events" json:"events"`
}

func (sf *StoryletFile) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.SequenceNode {
		var list []StoryletDef
		if err := value.Decode(&list); err != nil {
			return err
		}
		sf.Events = list
		return nil
	}
	type rawSF StoryletFile
	var r rawSF
	if err := value.Decode(&r); err != nil {
		return err
	}
	*sf = StoryletFile(r)
	return nil
}

func (sf *StoryletFile) UnmarshalJSON(data []byte) error {
	var list []StoryletDef
	if err := json.Unmarshal(data, &list); err == nil {
		sf.Events = list
		return nil
	}
	type rawSF StoryletFile
	var r rawSF
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	*sf = StoryletFile(r)
	return nil
}

// LintIssue records a static validation error or warning inside a content pack.
type LintIssue struct {
	Severity string `json:"severity"` // "error" or "warning"
	PackID   string `json:"pack_id"`
	File     string `json:"file"`
	Message  string `json:"message"`
}

func (li LintIssue) String() string {
	return fmt.Sprintf("[%s] pack=%s file=%s: %s", li.Severity, li.PackID, li.File, li.Message)
}

// LoadedPack holds the parsed raw content of one discovered pack prior to merging.
type LoadedPack struct {
	Manifest       PackManifest
	Phrases        map[string]PhrasePoolDef
	PhraseFiles    map[string]string // phrase key -> source file
	Generators     map[string]GeneratorDef
	GeneratorFiles map[string]string // generator name -> source file
	Ruins          []RuinDef
	RuinsReplace   bool
	Plagues        []PlagueDef
	PlaguesReplace bool
	Ballads        []BalladDef
	BalladsReplace bool
	Storylets      []StoryletDef
	Goals          []GoalDef
	Actions        []ActionDef
}

// CompiledBundle is the merged, ready-to-query runtime snapshot of all enabled packs.
type CompiledBundle struct {
	Phrases        *PhraseBank
	Ruins          []RuinDef
	Plagues        []PlagueDef
	Ballads        []BalladDef
	Storylets      []StoryletDef
	StoryletsByID  map[string]*StoryletDef
	Goals          []GoalDef
	GoalsByID      map[string]*GoalDef
	Actions        []ActionDef
	ActionsByID    map[string]*ActionDef
	EnabledPackIDs []string
}

// PackSummary is the JSON-friendly summary exposed via /api/packs and CLI tools.
type PackSummary struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Version        string   `json:"version"`
	Author         string   `json:"author,omitempty"`
	Description    string   `json:"description,omitempty"`
	LoadOrder      int      `json:"load_order"`
	MinMagic       string   `json:"magic_min,omitempty"`
	Themes         []string `json:"themes,omitempty"`
	Embedded       bool     `json:"embedded"`
	SourcePath     string   `json:"source_path"`
	Enabled        bool     `json:"enabled"`
	PhraseKeys     int      `json:"phrase_keys"`
	GeneratorCount int      `json:"generator_count"`
	StoryletCount  int      `json:"storylet_count"`
	GoalCount      int      `json:"goal_count"`
	ActionCount    int      `json:"action_count"`
	RuinCount      int      `json:"ruin_count"`
	PlagueCount    int      `json:"plague_count"`
	BalladCount    int      `json:"ballad_count"`
	ErrorCount     int      `json:"error_count"`
	WarningCount   int      `json:"warning_count"`
}
