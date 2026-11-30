package civ2

import (
	"github.com/Flokey82/go_gens/genlanguage"
)

// Culture represents a culture.
type Culture struct {
	ID       int                   // Region where the culture originates
	Name     string                // Name of the culture
	Type     CultureType       // Type of the culture
	Language *genlanguage.Language // Language of the culture
	Religion *Religion             // Religion of the culture
	Skills   []*Skill              // Skills developed by the culture
}

// GetID returns the ID of the culture.
func (c Culture) GetID() int {
	return c.ID
}

func (c *Culture) Ref() ObjectReference {
	return ObjectReference{ID: c.ID, Type: ObjectTypeCulture}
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
	return c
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
		ID:       newID,
		Name:     lang.MakeName(),
		Language: lang,
		Religion: c.Religion,
		Type:     c.Type,
		Skills:   make([]*Skill, len(c.Skills)),
	}
	copy(cNew.Skills, c.Skills)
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
