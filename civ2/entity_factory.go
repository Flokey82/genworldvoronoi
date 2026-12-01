package civ2

import (
	"fmt"

	"github.com/Flokey82/go_gens/genlanguage"
)

func (m *Civ) NewTribe(region, population int) *Tribe {
	lang := genlanguage.GenLanguage(int64(m.getNextFactionID()))
	culture := m.newCulture(region, lang, m.cultureFunc(region))
	return m.NewTribeWithCulture(region, population, culture)
}

func (m *Civ) NewTribeWithCulture(region, population int, culture *Culture) *Tribe {
	if culture == nil {
		lang := genlanguage.GenLanguage(int64(m.getNextFactionID()))
		culture = m.newCulture(region, lang, m.cultureFunc(region))
	}
	clanName := m.GenerateTribeClanName(region, culture)
	t := &Tribe{
		BaseEntity: BaseEntity{
			ID:                nextTribeID(),
			Name:              clanName,
			Population:        population,
			Culture:           culture,
			Type:              ObjectTypeTribe,
			Storage:           NewStorage(),
			GoverningPeople:   newGoverningPeople(),
			Infrastructure:    NewInfrastructure(),
			ConstructionQueue: NewConstructionQueue(),
			Military:          NewMilitary(),
		},
		ClanName:   clanName,
		RegionID:   region,
		Aggressive: m.Rand.Float64() < 0.5,
	}
	m.Tribes.PlaceObjectAt(t, region)
	t.AddRegion(region)
	t.Leadership = m.genLeadership(t)
	return t
}

func (m *Civ) NewSettlement(region int, population int, culture *Culture) *Settlement {
	s := &Settlement{
		BaseEntity: BaseEntity{
			ID:                region,
			Name:              culture.Language.MakeCityName(),
			Population:        population,
			Culture:           culture,
			Type:              ObjectTypeSettlement,
			Storage:           NewStorage(),
			GoverningPeople:   newGoverningPeople(),
			Infrastructure:    NewInfrastructure(),
			ConstructionQueue: NewConstructionQueue(),
			Military:          NewMilitary(),
		},
		Founded: m.Geo.Calendar.GetYear(),
	}
	m.Settlements.PlaceObjectAt(s, region)
	s.AddRegion(region)
	s.Leadership = m.genLeadership(s)
	m.History.AddCausalEvent(HistoryEventFounding, fmt.Sprintf("The settlement of %s was founded.", s.Name), s.Ref(), EventMeta{
		RegionID:     region,
		Participants: []ObjectReference{s.Ref()},
		Tags:         []string{"founding"},
		DramaWeight:  2.0,
	})
	return s
}

func (m *Civ) NewCity(region int, population int, culture *Culture) *City {
	c := &City{
		BaseEntity: BaseEntity{
			ID:                region,
			Name:              culture.Language.MakeCityName(),
			Population:        population,
			Culture:           culture,
			Type:              ObjectTypeCity,
			Storage:           NewStorage(),
			GoverningPeople:   newGoverningPeople(),
			Infrastructure:    NewInfrastructure(),
			ConstructionQueue: NewConstructionQueue(),
			Military:          NewMilitary(),
		},
		Founded: m.Geo.Calendar.GetYear(),
		Type:    CityTypeDefault,
	}
	m.Cities.PlaceObjectAt(c, region)
	c.AddRegion(region)
	c.Leadership = m.genLeadership(c)
	m.History.AddEvent(HistoryEventFounding, fmt.Sprintf("The city of %s was founded.", c.Name), c.Ref())
	return c
}

func (m *Civ) NewSpecializedCity(region int, population int, culture *Culture, cType CityType) *City {
	c := m.NewCity(region, population, culture)
	c.Type = cType
	return c
}

func (m *Civ) NewEmpire(c *City) *Empire {
	e := &Empire{
		BaseEntity: BaseEntity{
			ID:                c.ID,
			Name:              "Empire of " + c.Name,
			Culture:           c.Culture,
			Type:              ObjectTypeEmpire,
			Storage:           NewStorage(),
			GoverningPeople:   newGoverningPeople(),
			Infrastructure:    NewInfrastructure(),
			ConstructionQueue: NewConstructionQueue(),
			Military:          NewMilitary(),
		},
		Capital: c,
		Founded: m.Geo.Calendar.GetYear(),
	}
	m.Empires.PlaceObjectAt(e, e.ID)
	e.AddRegion(e.ID)
	e.Leadership = m.genLeadership(e)
	m.History.AddEvent(HistoryEventFounding, fmt.Sprintf("The Empire of %s was founded with %s as its capital.", c.Name, c.Name), e.Ref())
	return e
}

func (m *Civ) NewCityState(c *City) *CityState {
	cs := &CityState{
		BaseEntity: BaseEntity{
			ID:                c.ID,
			Name:              "City State of " + c.Name,
			Culture:           c.Culture,
			Type:              ObjectTypeCityState,
			Storage:           NewStorage(),
			GoverningPeople:   newGoverningPeople(),
			Infrastructure:    NewInfrastructure(),
			ConstructionQueue: NewConstructionQueue(),
			Military:          NewMilitary(),
		},
		Capital: c,
		Founded: m.Geo.Calendar.GetYear(),
	}
	m.CityStates.PlaceObjectAt(cs, cs.ID)
	cs.AddRegion(cs.ID)
	cs.Leadership = m.genLeadership(cs)
	m.History.AddEvent(HistoryEventFounding, fmt.Sprintf("The City State of %s was founded.", c.Name), cs.Ref())
	return cs
}
