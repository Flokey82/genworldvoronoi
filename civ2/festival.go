package civ2

import (
	"fmt"

	"github.com/Flokey82/genetics/geneticshuman"
)

// Festival represents a celebrated Tournament, Culinary Feast, or Solstice Fair
// hosted by a prosperous city, showcasing local cuisine, attire, and champions.
type Festival struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"` // "Grand Tournament", "Culinary Feast", "Bardic Eisteddfod"
	HostCityID    int    `json:"host_city_id"`
	HostCityName  string `json:"host_city_name"`
	CultureName   string `json:"culture_name"`
	RegionID      int    `json:"region_id"`
	Year          int64  `json:"year"`
	ChampionID    int    `json:"champion_id,omitempty"`
	ChampionName  string `json:"champion_name,omitempty"`
	FeaturedDish  string `json:"featured_dish"`
	FeaturedDrink string `json:"featured_drink"`
	Highlight     string `json:"highlight"`
	EventID       int    `json:"event_id,omitempty"`
}

func (m *Civ) isCityPlagueStricken(cityID int) bool {
	for _, pl := range m.Plagues {
		if pl.Active && pl.hasInfectedCity(cityID) {
			return true
		}
	}
	return false
}

// tickFestivals periodically hosts Grand Tournaments, Culinary Feasts, and
// Bardic Contests in prosperous cities — lowering Stress, crowning Champions,
// celebrating local dishes/dyes, and sparking courtly friendships or rivalries.
func (m *Civ) tickFestivals() {
	if len(m.Cities.Objects) == 0 || len(m.People) < 4 || len(m.Festivals) >= 24 {
		return
	}
	if m.Rand.Float64() > 0.11 {
		return
	}

	// Pick a healthy, populous host city.
	var host *City
	for tries := 0; tries < 8; tries++ {
		cand := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
		if cand.Population >= 400 && !m.isCityPlagueStricken(cand.ID) {
			host = cand
			break
		}
	}
	if host == nil {
		return
	}

	curYear := m.Geo.Calendar.GetYear()
	cultName := "the realm"
	dish := "spiced hearth-roast"
	drink := "amber honey-ale"
	dye := "crimson"
	if host.Culture != nil {
		cultName = host.Culture.Name
		if host.Culture.Cuisine != nil {
			dish = host.Culture.Cuisine.FeastDish()
			drink = host.Culture.Cuisine.SignatureDrinkName()
		}
		if host.Culture.Attire != nil && host.Culture.Attire.PrimaryDye.Name != "" {
			dye = host.Culture.Attire.PrimaryDye.Name
		}
	}

	// Gather up to 2 living participants.
	var contenders []*Person
	for _, p := range m.People {
		if p.Dead() || p.Age < ageOfAdulthood {
			continue
		}
		if p.City == host || (host.Culture != nil && p.Culture == host.Culture) {
			contenders = append(contenders, p)
		}
	}
	if len(contenders) == 0 {
		for _, p := range m.People {
			if !p.Dead() && p.Age >= ageOfAdulthood {
				contenders = append(contenders, p)
				if len(contenders) >= 4 {
					break
				}
			}
		}
	}
	if len(contenders) == 0 {
		return
	}

	champ := contenders[m.Rand.Intn(len(contenders))]
	var runnerUp *Person
	for _, p := range contenders {
		if p != champ {
			runnerUp = p
			break
		}
	}

	roll := m.Rand.Float64()
	var kind, festName, highlight string
	var tags []string

	switch {
	case roll < 0.45:
		// GRAND TOURNAMENT / MELEE
		kind = "Grand Tournament"
		festName = fmt.Sprintf("The %s %s Melee", host.Name, titleCase(dye))
		// Favor brave/martial contender as champion.
		if runnerUp != nil && runnerUp.Traits.HasTrait(geneticshuman.TraitBrave) && !champ.Traits.HasTrait(geneticshuman.TraitBrave) {
			champ, runnerUp = runnerUp, champ
		}
		champ.Popularity.Add(0.22)
		champ.Gold += 60
		champ.Stress = max(0, champ.Stress-20)
		if runnerUp != nil {
			highlight = fmt.Sprintf("Before banners dyed in %s, %s bested %s in the final lists to win the laurel wreath, while spectators toasted with %s.",
				dye, champ.Name(), runnerUp.Name(), drink)
			if champ.Opinions != nil && runnerUp.Opinions != nil {
				if runnerUp.Traits.HasTrait(geneticshuman.TraitAmbitious) {
					runnerUp.Opinions.AddOpinion(champ, -0.25, nil)
				} else {
					runnerUp.Opinions.AddOpinion(champ, 0.25, nil)
					champ.Opinions.AddOpinion(runnerUp, 0.25, nil)
				}
			}
		} else {
			highlight = fmt.Sprintf("Beneath %s pavilions in %s, %s swept the melee and raised the victor's cup of %s.",
				dye, host.Name, champ.Name(), drink)
		}
		tags = []string{"festival", "tournament", "culture", "triumph"}

	case roll < 0.78:
		// CULINARY FEAST & TRADE FAIR
		kind = "Culinary Feast"
		festName = fmt.Sprintf("The Great %s Harvest Banquet", host.Name)
		champ.Popularity.Add(0.15)
		champ.Stress = max(0, champ.Stress-24)
		highlight = fmt.Sprintf("Long tables groaned under platters of %s and pitchers of %s as %s presided over days of laughter and trade.",
			dish, drink, champ.Name())
		tags = []string{"festival", "feast", "culture", "heartwarming"}

	default:
		// BARDIC SONG & MYTH CONTEST
		kind = "Bardic Eisteddfod"
		festName = fmt.Sprintf("The %s Lantern-Song Gathering", host.Name)
		champ.Popularity.Add(0.18)
		champ.Stress = max(0, champ.Stress-22)
		songRef := "ancient creation lays"
		if len(m.Ballads) > 0 {
			songRef = fmt.Sprintf("'%s'", m.Ballads[len(m.Ballads)-1].Title)
		}
		highlight = fmt.Sprintf("Harpers from across %s competed by lantern-light singing %s over %s; %s carried home the silver harp.",
			cultName, songRef, drink, champ.Name())
		tags = []string{"festival", "ballad", "culture", "heartwarming"}
	}

	// Relieve stress across the host city's notables!
	for _, p := range contenders {
		p.Stress = max(0, p.Stress-12)
	}

	ev := m.History.AddCausalEvent("festival",
		fmt.Sprintf("%s opened in %s! %s", festName, host.Name, highlight),
		host.Ref(), EventMeta{
			Participants: []ObjectReference{host.Ref(), champ.Ref()},
			RegionID:     host.ID,
			Tags:         tags,
			DramaWeight:  7.2,
		})

	m.Festivals = append(m.Festivals, &Festival{
		ID:            len(m.Festivals) + 1,
		Name:          festName,
		Kind:          kind,
		HostCityID:    host.ID,
		HostCityName:  host.Name,
		CultureName:   cultName,
		RegionID:      host.ID,
		Year:          curYear,
		ChampionID:    champ.ID,
		ChampionName:  champ.Name(),
		FeaturedDish:  dish,
		FeaturedDrink: drink,
		Highlight:     highlight,
		EventID:       ev.EventID,
	})
	m.Archive.RecordPerson(champ)
}

func titleCase(s string) string {
	if s == "" {
		return ""
	}
	if s[0] >= 'a' && s[0] <= 'z' {
		return string(s[0]-32) + s[1:]
	}
	return s
}
