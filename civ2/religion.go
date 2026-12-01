package civ2

import (
	"fmt"

	"github.com/Flokey82/go_gens/genreligion"
	"github.com/Flokey82/go_gens/genstory"
)

const (
	ReligionExpCulture = "culture"
	ReligionExpState   = "state"
	ReligionExpGlobal  = "global"
)

type Religion struct {
	ID                          int
	Name                        string
	NameGen                     *genstory.Generated
	Culture                     *Culture
	Parent                      *Religion
	*genreligion.Classification
	Deity                       *genreligion.Deity
	Expansion                   string
	Expansionism                float64
	Founded                     int64
}

func (r Religion) GetID() int {
	return r.ID
}

func (r *Religion) Ref() ObjectReference {
	return ObjectReference{
		Type: ObjectTypeReligion,
		ID:   r.ID,
	}
}

func (m *Civ) GetReligion(id int) *Religion {
	return m.Religions.GetAt(id)
}

func (m *Civ) PlaceNFolkReligions(n int) []*Religion {
	var religions []*Religion
	cultures := make([]*Culture, len(m.Cultures.Objects))
	copy(cultures, m.Cultures.Objects)
	// Sort by some criteria, e.g. spirituality (if added to Culture).
	if len(cultures) > n {
		cultures = cultures[:n]
	}
	for _, c := range cultures {
		religions = append(religions, m.genFolkReligion(c))
	}
	m.ExpandReligions()
	return religions
}

func (m *Civ) genFolkReligion(c *Culture) *Religion {
	return m.placeReligionAt(c.ID, -1, genreligion.GroupFolk, c, nil)
}

func (m *Civ) placeReligionAt(r int, founded int64, group string, culture *Culture, parent *Religion) *Religion {
	if founded == -1 {
		founded = m.History.GetYear()
	}

	relg := &Religion{
		ID:      r,
		Culture: culture,
		Founded: founded,
		Parent:  parent,
	}

	rlgGen := genreligion.NewGenerator(int64(r), culture.Language)
	if parent != nil {
		relg.Classification = rlgGen.NewClassificationWithForm(group, parent.Form)
	} else {
		relg.Classification = rlgGen.NewClassification(group)
	}

	if relg.HasDeity() {
		if parent != nil && parent.HasDeity() {
			relg.Deity, _ = rlgGen.GetDeityWithApproach(parent.Deity.Meaning.Template)
		} else {
			relg.Deity, _ = rlgGen.GetDeity()
		}
	}

	// Simplified naming for now.
	relg.Name = culture.Language.MakeName() + "ism"
	relg.Expansionism = 1.0

	m.Religions.PlaceObjectAt(relg, r)
	return relg
}

func (m *Civ) tickReligions(nDays int) {
	if len(m.Religions.Objects) == 0 {
		return
	}
	for _, r := range m.Religions.Objects {
		m.tickReligion(r, nDays)
	}
	// Re-expand religions only when a new religion forms (schism) or every 10 years.
	curYear := m.Geo.Calendar.GetYear()
	if m.lastRelCount != len(m.Religions.Objects) || curYear-m.lastRelExpYr >= 10 || m.lastRelExpYr == 0 {
		m.ExpandReligions()
		m.lastRelExpYr = curYear
		m.lastRelCount = len(m.Religions.Objects)
	}
}

func (m *Civ) tickReligion(r *Religion, nDays int) bool {
	if r == nil {
		return false
	}
	// Slight natural drift in missionary zeal / expansionism.
	if m.Rand.Intn(20) == 0 {
		r.Expansionism += (m.Rand.Float64() - 0.48) * 0.1
		if r.Expansionism < 0.2 {
			r.Expansionism = 0.2
		}
		if r.Expansionism > 2.5 {
			r.Expansionism = 2.5
		}
		return true
	}
	// Rare schism in large cities of the same religion.
	if len(m.Religions.Objects) < 25 && len(m.Cities.Objects) > 0 && m.Rand.Intn(500) == 0 {
		c := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
		if c.ID != r.ID && m.Religions.GetAt(c.ID) == nil && c.Culture != nil {
			schism := m.placeReligionAt(c.ID, int64(r.ID), r.Group, c.Culture, r)
			if schism != nil {
				m.History.AddEvent(HistoryEventFounding, fmt.Sprintf("A schism in %s birthed %s at %s.", r.Name, schism.Name, c.Name), schism.Ref())
				return true
			}
		}
	}
	return false
}

func (m *Civ) ExpandReligions() {
	// The religious centers will be the seed points for the expansion.
	var seeds []int
	for _, r := range m.Religions.Objects {
		seeds = append(seeds, r.ID)
	}

	weightFunc := m.getTerritoryWeightFunc()
	m.Religions.Regions = m.regPlaceNTerritoriesCustom(m.Religions.Regions, seeds, func(o, u, v int) float64 {
		r := m.GetReligion(o)
		if r == nil {
			return -1
		}
		if r.Expansion == ReligionExpCulture && m.Cultures.Regions[v] != r.Culture.ID ||
			r.Expansion == ReligionExpState && m.CityStates.Regions[v] != m.CityStates.Regions[o] {
			return -1
		}
		return weightFunc(o, u, v) / r.Expansionism
	})
}

func (r *Religion) compare(other *Religion) float64 {
	if r == nil || other == nil {
		return -1.0
	}
	if r == other {
		return 1.0
	}
	if r.Parent == other || other.Parent == r || (r.Parent != nil && r.Parent == other.Parent) {
		return 0.5
	}
	return -0.5
}
