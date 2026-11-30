package civ2

import (
	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/go_gens/genlanguage"
)

// CultureTradition represents an emergent ethos or historical identity trait
// earned through geography, economy, survived disasters, or great deeds.
type CultureTradition struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	OriginYear  int64  `json:"origin_year,omitempty"`
}

// RegionalGood is a named appellation craft, textile, spice, wine, or arcane export.
type RegionalGood struct {
	Name        string  `json:"name"`
	Category    string  `json:"category"` // "Textile", "Dye", "Food & Drink", "Craft", "Maritime", "Arcane"
	BaseValue   float64 `json:"base_value"`
	Description string  `json:"description"`
}

// Culture represents a culture with its language, skills, vernacular material
// culture (architecture, clothing, cuisine), traditions, specialties, and arcane school.
type Culture struct {
	ID             int                     // Region where the culture originates
	Name           string                  // Name of the culture
	Type           CultureType             // Type of the culture
	Language       *genlanguage.Language   // Language of the culture
	Religion       *Religion               // Religion of the culture
	Skills         []*Skill                // Skills developed by the culture
	Architecture   *VernacularArchitecture // Climate- and hazard-adapted architecture
	Attire         *CulturalAttire         // Climate- and ecology-adapted clothing & natural dyes
	Cuisine        *CulturalCuisine        // Foodstuffs, drinks, and traditional dishes
	Ethos          []CultureTradition      // Emergent cultural traditions & ethos
	Specialties    []*RegionalGood         // Appellation luxury exports
	ArcaneSchool   string                  // Dominant arcane school (when magic enabled)
	Prestige       float64                 // Cultural prestige & renown
	GoldenAgeYears int                     // Remaining years of cultural golden age
	materialInit   bool
}

// GetID returns the ID of the culture.
func (c Culture) GetID() int {
	return c.ID
}

func (c *Culture) Ref() ObjectReference {
	return ObjectReference{ID: c.ID, Type: ObjectTypeCulture}
}

// AddTradition adds an emergent tradition if the culture does not already hold it.
func (c *Culture) AddTradition(tr CultureTradition) bool {
	if c == nil || tr.ID == "" {
		return false
	}
	for _, existing := range c.Ethos {
		if existing.ID == tr.ID {
			return false
		}
	}
	c.Ethos = append(c.Ethos, tr)
	c.Prestige += 6.0
	return true
}

// HasTradition reports whether the culture holds a tradition by ID.
func (c *Culture) HasTradition(id string) bool {
	if c == nil {
		return false
	}
	for _, tr := range c.Ethos {
		if tr.ID == id {
			return true
		}
	}
	return false
}

func (m *Civ) newCulture(id int, lang *genlanguage.Language, t CultureType) *Culture {
	c := &Culture{
		ID:       id,
		Name:     lang.MakeName(),
		Type:     t,
		Language: lang,
		Skills:   cultureTypeToStartingSkills(t),
	}
	m.Cultures.PlaceObjectAt(c, id)
	m.initCultureMaterial(c, []int{id})
	return c
}

// initCultureMaterial builds vernacular architecture, clothing, and cuisine for c
// using the actual regional ecology around regions (or c.ID if regions is empty).
func (m *Civ) initCultureMaterial(c *Culture, regions []int) {
	if c == nil {
		return
	}
	if len(regions) == 0 {
		regions = []int{c.ID}
	}
	var eco *bio.RegionalEcology
	if m.Bio != nil {
		eco = m.Bio.GetRegionalEcology(regions)
	}
	c.Architecture = m.GenerateVernacularArchitecture(c, regions, eco)
	c.Attire = m.GenerateCulturalAttire(c, regions, eco)
	c.Cuisine = m.GenerateCulturalCuisine(c, regions, eco)
	c.materialInit = len(regions) > 1
}

// refreshAllCultureMaterials rebuilds material culture once cultures have expanded
// across their multi-region homelands so they draw from their full local ecology.
func (m *Civ) refreshAllCultureMaterials() {
	regByCult := make(map[int][]int, len(m.Cultures.Objects))
	for r, cid := range m.Cultures.Regions {
		if cid >= 0 {
			regByCult[cid] = append(regByCult[cid], r)
		}
	}
	for _, c := range m.Cultures.Objects {
		regs := regByCult[c.ID]
		if len(regs) == 0 {
			regs = []int{c.ID}
		}
		if !c.materialInit || c.Architecture == nil || c.Attire == nil || c.Cuisine == nil {
			m.initCultureMaterial(c, regs)
		} else if c.Architecture != nil {
			c.Architecture.UpgradeEraForSkills(c)
		}
	}
}

func (m *Civ) GetCulture(id int) *Culture {
	return m.Cultures.Get(id)
}

func (c *Culture) Fork(newID int) *Culture {
	if c == nil {
		return nil
	}
	lang := c.Language.Fork(int64(newID))

	cNew := &Culture{
		ID:           newID,
		Name:         lang.MakeName(),
		Language:     lang,
		Religion:     c.Religion,
		Type:         c.Type,
		Skills:       make([]*Skill, len(c.Skills)),
		Ethos:        append([]CultureTradition(nil), c.Ethos...),
		ArcaneSchool: c.ArcaneSchool,
	}
	copy(cNew.Skills, c.Skills)
	// Architecture/Attire/Cuisine will adapt to the new homeland on next refresh!
	return cNew
}

func (c *Culture) compare(other *Culture) float64 {
	if c == nil || other == nil {
		return -1.0
	}
	if c == other {
		return 1.0
	}

	value := 0.0
	if c.Type == other.Type {
		value += 0.5
	}
	// TODO: Weight by skills compatibility
	return value
}
