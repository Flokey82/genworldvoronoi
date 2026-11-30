package civ2

import (
	"fmt"
	"strings"

	"github.com/Flokey82/genetics/geneticshuman"
	"github.com/Flokey82/genworldvoronoi/contentpacks"
)

// StoryletContext holds the bound entities and variables during declarative
// storylet evaluation and execution (also passed to Go plugin hooks).
type StoryletContext struct {
	Storylet     *contentpacks.StoryletDef
	People       map[string]*Person
	Cities       map[string]*City
	Cultures     map[string]*Culture
	RegionID     int
	CauseEventID int
	Vars         map[string]string
	Tags         map[string]string
	Assigned     map[string]string // Persistent genstory [var] assignments carried across outcomes & follow-ups!
}

// PredicateFunc is a Go plugin hook that evaluates a custom storylet condition.
type PredicateFunc func(m *Civ, ctx *StoryletContext, args map[string]any) bool

// EffectFunc is a Go plugin hook that executes a custom storylet effect verb.
type EffectFunc func(m *Civ, ctx *StoryletContext, params map[string]any) error

// RegisterPredicate registers a custom Go condition predicate callable from YAML/JSON packs.
func (m *Civ) RegisterPredicate(name string, fn PredicateFunc) {
	if m == nil || name == "" || fn == nil {
		return
	}
	if m.customPredicates == nil {
		m.customPredicates = make(map[string]PredicateFunc)
	}
	m.customPredicates[name] = fn
	if m.Packs != nil {
		m.Packs.RegisterKnownHooks([]string{name}, nil)
	}
}

// RegisterEffect registers a custom Go effect verb callable from YAML/JSON packs.
func (m *Civ) RegisterEffect(name string, fn EffectFunc) {
	if m == nil || name == "" || fn == nil {
		return
	}
	if m.customEffects == nil {
		m.customEffects = make(map[string]EffectFunc)
	}
	m.customEffects[name] = fn
	if m.Packs != nil {
		m.Packs.RegisterKnownHooks(nil, []string{name})
	}
}

// PackBundle returns the currently active compiled content pack bundle (nil-safe).
func (m *Civ) PackBundle() *contentpacks.CompiledBundle {
	if m == nil || m.Packs == nil {
		return nil
	}
	return m.Packs.Bundle()
}

// magicAtLeast reports whether the world's MagicLevel meets or exceeds minMagic.
func (m *Civ) magicAtLeast(minMagic string) bool {
	switch strings.ToLower(strings.TrimSpace(minMagic)) {
	case "", "none":
		return true
	case "subtle":
		return m.MagicLevel >= MagicSubtle
	case "mythic":
		return m.MagicLevel >= MagicMythic
	default:
		return true
	}
}

func (m *Civ) isRegionCoastal(regionID int) bool {
	if m == nil || m.Geo == nil || m.Geo.SphereMesh == nil || regionID < 0 || regionID >= m.Geo.SphereMesh.NumRegions {
		return false
	}
	if m.Geo.Elevation.Values[regionID] <= 0 {
		return false
	}
	out := make([]int, 0, 8)
	for _, nb := range m.Geo.SphereMesh.R_circulate_r(out, regionID) {
		if nb >= 0 && nb < len(m.Geo.Elevation.Values) && m.Geo.Elevation.Values[nb] <= 0 {
			return true
		}
	}
	return false
}

// buildTemplateVars populates rich {var} bindings from bound actors, city,
// culture, local biosphere species, and live weather.
func (m *Civ) buildTemplateVars(actor, target *Person, city *City, regionID int) map[string]string {
	vars := map[string]string{
		"year":       fmt.Sprintf("%d", m.Geo.Calendar.GetYear()),
		"world.year": fmt.Sprintf("%d", m.Geo.Calendar.GetYear()),
	}

	if actor != nil {
		vars["actor.name"] = actor.Name()
		vars["actor.first_name"] = actor.FirstName
		vars["actor.last_name"] = actor.LastName
		vars["actor.title"] = actor.Title
		vars["actor.education"] = actor.Education
		if regionID < 0 {
			regionID = actor.Region
		}
		if city == nil && actor.City != nil {
			city = actor.City
		}
	}
	if target != nil {
		vars["target.name"] = target.Name()
		vars["target.first_name"] = target.FirstName
		vars["target.last_name"] = target.LastName
		vars["target.title"] = target.Title
	}
	if city != nil {
		vars["city.name"] = city.Name
		vars["place"] = city.Name
		if regionID < 0 {
			regionID = city.ID
		}
	}
	if regionID < 0 {
		regionID = 0
	}

	cultName, archPhrase, attirePhrase, dish, drink := m.cultureContextAt(regionID)
	vars["culture.name"] = cultName
	vars["culture.arch"] = archPhrase
	vars["culture.attire"] = attirePhrase
	vars["culture.dish"] = dish
	vars["culture.drink"] = drink
	vars["dish"] = dish
	vars["drink"] = drink
	vars["attire"] = attirePhrase
	vars["city.arch_phrase"] = archPhrase
	if _, ok := vars["place"]; !ok {
		vars["place"] = cultName
	}

	if c := m.GetCulture(regionID); c != nil {
		if c.Attire != nil && c.Attire.PrimaryDye.Name != "" {
			vars["culture.primary_dye"] = c.Attire.PrimaryDye.Name
		}
		if c.Cuisine != nil && len(c.Cuisine.KnownPoisons) > 0 {
			vars["bio.local_poison"] = c.Cuisine.KnownPoisons[0]
		}
		if c.Cuisine != nil && len(c.Cuisine.KnownMedicinals) > 0 {
			vars["bio.local_medicinal"] = c.Cuisine.KnownMedicinals[0]
		}
	}

	if m.Bio != nil {
		eco := m.Bio.GetRegionalEcology([]int{regionID})
		if _, ok := vars["bio.local_poison"]; !ok && len(eco.Poisons) > 0 {
			vars["bio.local_poison"] = eco.Poisons[0].Name
		}
		if _, ok := vars["bio.local_medicinal"]; !ok && len(eco.Medicinals) > 0 {
			vars["bio.local_medicinal"] = eco.Medicinals[0].Name
		}
		if len(eco.EdibleFungi) > 0 {
			vars["bio.local_mushroom"] = eco.EdibleFungi[0].Name
		}
		if len(eco.Meats) > 0 {
			vars["bio.local_beast"] = eco.Meats[0].Name
		}
		if len(eco.Timbers) > 0 {
			vars["bio.local_timber"] = eco.Timbers[0].Name
		}
	}
	if vars["bio.local_poison"] == "" {
		vars["bio.local_poison"] = "nightshade venom"
	}
	if vars["bio.local_medicinal"] == "" {
		vars["bio.local_medicinal"] = "bitter willow-bark"
	}
	if vars["bio.local_mushroom"] == "" {
		vars["bio.local_mushroom"] = "lantern-cap mushroom"
	}
	if vars["bio.local_beast"] == "" {
		vars["bio.local_beast"] = "highland stag"
	}
	if vars["bio.local_timber"] == "" {
		vars["bio.local_timber"] = "iron-oak"
	}
	if vars["culture.primary_dye"] == "" {
		vars["culture.primary_dye"] = "ochre"
	}

	vars["weather.atmosphere"] = m.Geo.WeatherAtmospherePhrase(regionID)
	vars["weather.climate"] = string(m.ClassifyRegionClimate(regionID))
	return vars
}

func (m *Civ) buildTemplateTags(regionID int, tone string) map[string]string {
	tags := map[string]string{
		"magic": m.MagicLevel.String(),
	}
	if regionID >= 0 && m.Geo != nil && m.Geo.SphereMesh != nil && regionID < m.Geo.SphereMesh.NumRegions {
		tags["climate"] = string(m.ClassifyRegionClimate(regionID))
		if m.isRegionCoastal(regionID) {
			tags["coastal"] = "true"
		}
	}
	if tone != "" {
		tags["tone"] = tone
	}
	return tags
}

// traitByName resolves a pack trait name (or friendly alias) to a geneticshuman.Trait.
func traitByName(name string) (geneticshuman.Trait, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "aggressive", "vengeful", "wrathful":
		return geneticshuman.TraitAggressive, true
	case "ambitious", "proud", "greedy":
		return geneticshuman.TraitAmbitious, true
	case "brave", "zealous":
		return geneticshuman.TraitBrave, true
	case "calm", "patient":
		return geneticshuman.TraitCalm, true
	case "careful", "diligent":
		return geneticshuman.TraitCareful, true
	case "careless", "impatient", "lazy":
		return geneticshuman.TraitCareless, true
	case "content", "humble":
		return geneticshuman.TraitContent, true
	case "cowardly", "craven":
		return geneticshuman.TraitCowardly, true
	case "cruel", "arbitrary":
		return geneticshuman.TraitCruel, true
	case "deceptive", "cynical":
		return geneticshuman.TraitDeceptive, true
	case "gregarious":
		return geneticshuman.TraitGregarious, true
	case "honest", "just":
		return geneticshuman.TraitHonest, true
	case "kind", "generous", "forgiving":
		return geneticshuman.TraitKind, true
	case "paranoid":
		return geneticshuman.TraitParanoid, true
	case "shy":
		return geneticshuman.TraitShy, true
	case "trusting":
		return geneticshuman.TraitTrusting, true
	default:
		return 0, false
	}
}
