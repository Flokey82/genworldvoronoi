package civ2

import (
	"fmt"
)

// Plague tracks a named epidemic or fungal blight spreading along trade routes
// until Court Physicians or Tribal Shamans synthesize a cure from local medicinals.
type Plague struct {
	ID                int      `json:"id"`
	Name              string   `json:"name"`
	Strain            string   `json:"strain"`
	OriginCityID      int      `json:"origin_city_id"`
	OriginCityName    string   `json:"origin_city_name"`
	OriginRegionID    int      `json:"origin_region_id"`
	StartYear         int64    `json:"start_year"`
	EndYear           int64    `json:"end_year,omitempty"`
	Active            bool     `json:"active"`
	InfectedCityIDs   []int    `json:"infected_city_ids"`
	InfectedCityNames []string `json:"infected_city_names"`
	TotalDeaths       int      `json:"total_deaths"`
	NotablesLost      []string `json:"notables_lost,omitempty"`
	Cured             bool     `json:"cured"`
	CuredByID         int      `json:"cured_by_id,omitempty"`
	CuredByName       string   `json:"cured_by_name,omitempty"`
	RemedyUsed        string   `json:"remedy_used,omitempty"`
	CauseEventID      int      `json:"cause_event_id,omitempty"`
}

func (pl *Plague) hasInfectedCity(cityID int) bool {
	for _, id := range pl.InfectedCityIDs {
		if id == cityID {
			return true
		}
	}
	return false
}

// tickPlagues spawns rare trade-borne epidemics, spreads active plagues across
// connected TradeRoutes, and lets Court Physicians / Shamans fight back using
// local medicinal flora and fungi.
func (m *Civ) tickPlagues() {
	if len(m.Cities.Objects) == 0 {
		return
	}
	curYear := m.Geo.Calendar.GetYear()

	// 1. Advance any active plague.
	hasActive := false
	for _, pl := range m.Plagues {
		if !pl.Active {
			continue
		}
		hasActive = true
		m.advancePlague(pl, curYear)
	}

	// 2. Possibly ignite a new plague if none is active (max 4 per world history).
	if hasActive || len(m.Plagues) >= 4 || curYear < 12 {
		return
	}
	if m.Rand.Float64() > 0.032 {
		return
	}

	// Prefer a densely populated trade hub.
	var origin *City
	for _, c := range m.Cities.Objects {
		if c.Population >= 600 && (origin == nil || c.Population > origin.Population) {
			origin = c
		}
	}
	if origin == nil {
		origin = m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
	}

	strain := "Crimson Fever"
	name := "The Crimson Sweating Sickness"
	hasFungi := false
	if m.Bio != nil {
		eco := m.Bio.GetRegionalEcology([]int{origin.ID})
		if len(eco.EdibleFungi) > 0 && m.Rand.Float64() < 0.5 {
			hasFungi = true
			strain = "Fungal Spore-Blight"
			name = fmt.Sprintf("The Pale %s Cough", eco.EdibleFungi[0].Name)
		}
	}
	if !hasFungi {
		if b := m.PackBundle(); b != nil && len(b.Plagues) > 0 {
			coastal := m.isRegionCoastal(origin.ID)
			var cands [][2]string
			for _, pd := range b.Plagues {
				if !m.magicAtLeast(pd.MinMagic) || (pd.Coastal && !coastal) || pd.Fungal {
					continue
				}
				cands = append(cands, [2]string{pd.Strain, pd.Name})
			}
			if len(cands) > 0 {
				pick := cands[m.Rand.Intn(len(cands))]
				strain, name = pick[0], pick[1]
			}
		}
	}
	if strain == "Crimson Fever" && name == "The Crimson Sweating Sickness" {
		choices := [][2]string{
			{"Crimson Fever", "The Crimson Fever"},
			{"Salt-Lung", "The Harbor Salt-Lung"},
			{"Glass-Ague", "The Silver-Veil Ague"},
			{"Ashen Pox", "The Ashen Pox"},
		}
		pick := choices[m.Rand.Intn(len(choices))]
		strain, name = pick[0], pick[1]
	}

	ev := m.History.AddCausalEvent("plague_outbreak",
		fmt.Sprintf("Dread gripped %s as %s (%s) broke out in the crowded market lanes!", origin.Name, name, strain),
		origin.Ref(), EventMeta{
			Participants: []ObjectReference{origin.Ref()},
			RegionID:     origin.ID,
			Tags:         []string{"plague", "calamity", "tragic"},
			DramaWeight:  8.5,
		})

	pl := &Plague{
		ID:                len(m.Plagues) + 1,
		Name:              name,
		Strain:            strain,
		OriginCityID:      origin.ID,
		OriginCityName:    origin.Name,
		OriginRegionID:    origin.ID,
		StartYear:         curYear,
		Active:            true,
		InfectedCityIDs:   []int{origin.ID},
		InfectedCityNames: []string{origin.Name},
		CauseEventID:      ev.EventID,
	}
	m.Plagues = append(m.Plagues, pl)
}

func (m *Civ) advancePlague(pl *Plague, curYear int64) {
	// A. Spread along active TradeRoutes!
	newInfections := 0
	for _, tr := range m.TradeRoutes {
		if newInfections >= 2 || tr == nil || !tr.Active || tr.Source == nil || tr.Destination == nil {
			continue
		}
		fromID := tr.Source.GetID()
		toID := tr.Destination.GetID()
		fromInf := pl.hasInfectedCity(fromID)
		toInf := pl.hasInfectedCity(toID)
		if fromInf == toInf {
			continue
		}
		if m.Rand.Float64() > 0.45 {
			continue
		}
		srcID := fromID
		nextID := toID
		if toInf {
			srcID = toID
			nextID = fromID
		}
		if dstCity := m.Cities.Get(nextID); dstCity != nil {
			srcName := pl.OriginCityName
			if srcCity := m.Cities.Get(srcID); srcCity != nil {
				srcName = srcCity.Name
			}
			dstName := dstCity.Name
			pl.InfectedCityIDs = append(pl.InfectedCityIDs, dstCity.ID)
			pl.InfectedCityNames = append(pl.InfectedCityNames, dstCity.Name)
			newInfections++
			mode := "caravans"
			if tr.IsMaritime {
				mode = "merchant vessels"
			}
			m.History.AddCausalEvent("plague_spread",
				fmt.Sprintf("%s rode %s along the trade lane from %s into %s!", pl.Name, mode, srcName, dstName),
				dstCity.Ref(), EventMeta{
					Participants: []ObjectReference{dstCity.Ref()},
					RegionID:     dstCity.ID,
					CauseEventID: pl.CauseEventID,
					Tags:         []string{"plague", "trade", "tragic"},
					DramaWeight:  7.4,
				})
		}
	}

	// B. Inflict population toll & peril on notables in infected cities.
	for _, cid := range pl.InfectedCityIDs {
		c := m.Cities.Get(cid)
		if c == nil || c.Population <= 60 {
			continue
		}
		loss := int(float64(c.Population) * (0.06 + m.Rand.Float64()*0.07))
		if loss < 10 {
			loss = 10
		}
		if c.Population-loss < 50 {
			loss = c.Population - 50
		}
		c.Population -= loss
		pl.TotalDeaths += loss
	}

	// Small chance an unlucky notable in an infected city succumbs.
	if m.Rand.Float64() < 0.28 {
		for _, p := range m.People {
			if p.Dead() || p.City == nil || !pl.hasInfectedCity(p.City.ID) {
				continue
			}
			if p.Age >= 35 || m.Rand.Float64() < 0.25 {
				m.killPerson(p, fmt.Sprintf("succumbed to %s", pl.Name))
				pl.NotablesLost = append(pl.NotablesLost, p.Name())
				m.History.AddCausalEvent("plague_death",
					fmt.Sprintf("%s succumbed to %s in %s, leaving the city in mourning.", p.Name(), pl.Name, p.City.Name),
					p.Ref(), EventMeta{
						Participants: []ObjectReference{p.Ref()},
						RegionID:     p.City.ID,
						CauseEventID: pl.CauseEventID,
						Tags:         []string{"plague", "death", "tragic"},
						DramaWeight:  7.8,
					})
				break
			}
		}
	}

	// C. Court Physicians & Tribal Shamans attempt to synthesize a cure!
	duration := curYear - pl.StartYear
	var healer *Person
	for _, p := range m.People {
		if p.Dead() || p.Age < ageOfAdulthood {
			continue
		}
		if p.CourtRole == RolePhysician || p.Education == "Learning" {
			healer = p
			if p.City != nil && pl.hasInfectedCity(p.City.ID) {
				break // Prefer a healer on the front lines!
			}
		}
	}

	cureChance := 0.22 + float64(duration)*0.16
	if healer != nil {
		cureChance += 0.20
	}
	if m.Rand.Float64() < cureChance || duration >= 6 {
		pl.Active = false
		pl.EndYear = curYear

		if healer != nil {
			pl.Cured = true
			pl.CuredByID = healer.ID
			pl.CuredByName = healer.Name()
			remedy := "boiled willow-bark and wild honey tincture"
			if healer.Culture != nil && healer.Culture.Cuisine != nil && len(healer.Culture.Cuisine.KnownMedicinals) > 0 {
				remedy = fmt.Sprintf("a distilled tincture of %s", healer.Culture.Cuisine.KnownMedicinals[0])
			} else if m.Bio != nil {
				eco := m.Bio.GetRegionalEcology([]int{healer.Region})
				if len(eco.Medicinals) > 0 {
					remedy = fmt.Sprintf("a distilled tincture of %s", eco.Medicinals[0].Name)
				} else if len(eco.EdibleFungi) > 0 {
					remedy = fmt.Sprintf("a fermented poultice of %s", eco.EdibleFungi[0].Name)
				}
			}
			pl.RemedyUsed = remedy
			healer.Popularity.Add(0.38)
			healer.NickName = "the Plague-Breaker"
			healer.Stress = max(0, healer.Stress-25)
			m.Archive.RecordPerson(healer)

			m.History.AddCausalEvent("plague_cured",
				fmt.Sprintf("Breakthrough! %s halted %s across %d cities using %s, earning undying gratitude!",
					healer.Name(), pl.Name, len(pl.InfectedCityIDs), remedy),
				healer.Ref(), EventMeta{
					Participants: []ObjectReference{healer.Ref()},
					RegionID:     healer.Region,
					CauseEventID: pl.CauseEventID,
					Tags:         []string{"plague", "cure", "triumph", "heartwarming"},
					DramaWeight:  9.0,
				})
		} else {
			m.History.AddCausalEvent("plague_ended",
				fmt.Sprintf("After %d grim years and %d lives lost, %s finally burned itself out across the realm.",
					max(int64(1), duration), pl.TotalDeaths, pl.Name),
				ObjectReference{Type: ObjectTypeCity, ID: pl.OriginCityID}, EventMeta{
					RegionID:     pl.OriginRegionID,
					CauseEventID: pl.CauseEventID,
					Tags:         []string{"plague", "calamity"},
					DramaWeight:  7.5,
				})
		}
	}
}
