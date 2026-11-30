package civ2

import (
	"fmt"
	"math/rand"
	"strings"

	"github.com/Flokey82/genetics/geneticshuman"
)

// Ruin represents either an ancient pre-history monument seeded at worldgen
// or the lingering remains of a fallen city/settlement.
type Ruin struct {
	ID               int     `json:"id"`
	Name             string  `json:"name"`
	RegionID         int     `json:"region_id"`
	Lat              float64 `json:"lat"`
	Lon              float64 `json:"lon"`
	AgeKind          string  `json:"age_kind"` // "Pre-History" or "Fallen City"
	FormerCityName   string  `json:"former_city_name,omitempty"`
	FallYear         int64   `json:"fall_year,omitempty"`
	CauseOfFall      string  `json:"cause_of_fall,omitempty"`
	ArchStyle        string  `json:"arch_style"`
	Lore             string  `json:"lore"`
	BuriedRelicName  string  `json:"buried_relic_name,omitempty"`
	Explored         bool    `json:"explored"`
	ExploredYear     int64   `json:"explored_year,omitempty"`
	ExplorerName     string  `json:"explorer_name,omitempty"`
	DiscoverySummary string  `json:"discovery_summary,omitempty"`
}

// Expedition records a daring journey led by a notable into an Ancient Ruin
// or perilous wilderness frontier.
type Expedition struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	LeaderID       int    `json:"leader_id"`
	LeaderName     string `json:"leader_name"`
	SponsorCity    string `json:"sponsor_city"`
	CultureName    string `json:"culture_name"`
	TargetRuinID   int    `json:"target_ruin_id"`
	TargetRuinName string `json:"target_ruin_name"`
	RegionID       int    `json:"region_id"`
	StartYear      int64  `json:"start_year"`
	EndYear        int64  `json:"end_year"`
	Outcome        string `json:"outcome"` // "Relic Unearthed", "Lost Lore", "Cursed Awakening", "Tragic Loss"
	Summary        string `json:"summary"`
	ArtifactName   string `json:"artifact_name,omitempty"`
	EventID        int    `json:"event_id,omitempty"`
}

// seedPreHistoryRuins scatters 5-7 evocative pre-history ruins across dramatic
// terrain (volcanic ridges, high peaks, deserts, and ley nexuses) at worldgen.
func (m *Civ) seedPreHistoryRuins() {
	if len(m.Ruins) > 0 || m.Geo == nil || m.Geo.SphereMesh == nil {
		return
	}
	rng := rand.New(rand.NewSource(m.Seed ^ 0x5255494e))
	numRegions := m.Geo.SphereMesh.NumRegions
	if numRegions == 0 {
		return
	}

	// Collect dramatic land candidates (high peaks, deserts, volcanoes, ley hotspots).
	var candidates []int
	for r := 0; r < numRegions; r++ {
		if m.Geo.Elevation.Values[r] <= 0.05 {
			continue
		}
		if m.Cities.GetAt(r) != nil || m.Settlements.GetAt(r) != nil {
			continue
		}
		clim := m.ClassifyRegionClimate(r)
		elev := m.Geo.Elevation.Values[r]
		ley := 0.0
		if r < len(m.LeyIntensity) {
			ley = m.LeyIntensity[r]
		}
		if elev > 0.45 || clim == ClimateHotArid || clim == ClimateColdSubpolar || ley > 0.55 {
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 0 {
		for r := 0; r < numRegions; r++ {
			if m.Geo.Elevation.Values[r] > 0.05 {
				candidates = append(candidates, r)
			}
		}
	}
	if len(candidates) == 0 {
		return
	}

	targetCount := 6
	if targetCount > len(candidates) {
		targetCount = len(candidates)
	}

	type ruinTemplate struct {
		Name  string
		Style string
		Lore  string
		Relic string
	}
	templates := []ruinTemplate{
		{
			Name:  "The Sunken Basalt Observatory",
			Style: "Cyclopean obsidian domes and brass star-rings",
			Lore:  "Built by nameless sky-watchers before the first tribes lit fires, its lenses still align with forgotten constellations.",
			Relic: "Astrolabe of the First Dawn",
		},
		{
			Name:  "The Glass-Dune Vaults",
			Style: "Vitrified sand-brick colonnades",
			Lore:  "Carved into lightning-fused dunes, its wind-whistling corridors preserve frescoes of a vanished inland sea.",
			Relic: "Sun-Mirror Diadem",
		},
		{
			Name:  "Frost-Spire Ossuary",
			Style: "Glacier-cut slate arches and mammoth-rib trusses",
			Lore:  "An ice-locked sanctuary where ancient hearth-keepers sealed away their winter chronicles in copper cylinders.",
			Relic: "Horn of the Glacial Watch",
		},
		{
			Name:  "Moss-Swallowed Star Sanctum",
			Style: "Stepped jade terraces overgrown with glowing lichen",
			Lore:  "Vines pry apart carved ley-channels that hum faintly whenever monsoon thunder rolls overhead.",
			Relic: "Resonant Jade Scepter",
		},
		{
			Name:  "The Ember-Crypt of Ash",
			Style: "Terraced pumice vaults braced with bronze",
			Lore:  "Buried by an age-old eruption, its workshops still hold half-cast blades and maps of sunken coasts.",
			Relic: "Cinder-Forged Signet",
		},
		{
			Name:  "The Whispering Monolith Ring",
			Style: "Cantilevered granite megaliths etched with tidal glyphs",
			Lore:  "Travelers swear the stones still repeat fragments of oaths sworn ten centuries before any living tongue.",
			Relic: "Tide-Warden's Compass",
		},
		{
			Name:  "The Amber-Vault Cisterns",
			Style: "Subterranean limestone arches lined with fossil resin",
			Lore:  "Engineered to catch desert dew for a lost caravan metropolis whose name survives in no ledger.",
			Relic: "Chalice of Petrified Honey",
		},
	}

	usedRegions := make(map[int]bool)
	for i := 0; i < targetCount; i++ {
		var r int
		found := false
		for tries := 0; tries < 25; tries++ {
			cand := candidates[rng.Intn(len(candidates))]
			if usedRegions[cand] {
				continue
			}
			tooClose := false
			for ur := range usedRegions {
				if m.Geo.GetDistance(cand, ur) < 0.25 {
					tooClose = true
					break
				}
			}
			if !tooClose {
				r = cand
				found = true
				break
			}
		}
		if !found {
			r = candidates[rng.Intn(len(candidates))]
		}
		usedRegions[r] = true
		tpl := templates[i%len(templates)]
		lat, lon := m.regionLatLon(r)
		m.Ruins = append(m.Ruins, &Ruin{
			ID:              len(m.Ruins) + 1,
			Name:            tpl.Name,
			RegionID:        r,
			Lat:             lat,
			Lon:             lon,
			AgeKind:         "Pre-History",
			ArchStyle:       tpl.Style,
			Lore:            tpl.Lore,
			BuriedRelicName: tpl.Relic,
		})
	}
}

// recordFallenCityRuin preserves a fallen or abandoned city as an explorable Ruin.
func (m *Civ) recordFallenCityRuin(cityName string, regionID int, cause, archStyle string) *Ruin {
	for _, ru := range m.Ruins {
		if ru.RegionID == regionID && ru.FormerCityName == cityName {
			return ru
		}
	}
	if archStyle == "" {
		archStyle = "crumbling timber and stone halls"
	}
	lat, lon := m.regionLatLon(regionID)
	ru := &Ruin{
		ID:              len(m.Ruins) + 1,
		Name:            fmt.Sprintf("Ruins of %s", cityName),
		RegionID:        regionID,
		Lat:             lat,
		Lon:             lon,
		AgeKind:         "Fallen City",
		FormerCityName:  cityName,
		FallYear:        m.Geo.Calendar.GetYear(),
		CauseOfFall:     cause,
		ArchStyle:       archStyle,
		Lore:            fmt.Sprintf("Once a proud city of %s, %s fell in Year %d (%s), leaving silent streets and sealed cellars.", archStyle, cityName, m.Geo.Calendar.GetYear(), cause),
		BuriedRelicName: fmt.Sprintf("Lost Seal of %s", cityName),
	}
	m.Ruins = append(m.Ruins, ru)
	return ru
}

// tickRuinsAndExpeditions ensures Pre-History ruins exist and periodically launches
// daring expeditions by brave/scholarly notables into unexplored ruins.
func (m *Civ) tickRuinsAndExpeditions() {
	if len(m.Ruins) == 0 {
		m.seedPreHistoryRuins()
	}
	if len(m.People) < 4 || len(m.Ruins) == 0 || len(m.Expeditions) >= 18 {
		return
	}
	if m.Rand.Float64() > 0.065 {
		return
	}

	// Pick an unexplored ruin.
	var target *Ruin
	for _, ru := range m.Ruins {
		if !ru.Explored {
			target = ru
			break
		}
	}
	if target == nil {
		return
	}

	// Pick an adventurous, ambitious, or scholarly leader.
	var leader *Person
	for _, p := range m.People {
		if p.Dead() || p.Age < ageOfAdulthood || p.Age > 62 {
			continue
		}
		if p.Traits.HasTrait(geneticshuman.TraitBrave) || p.Education == "Learning" || p.Education == "Arcane" || p.Traits.HasTrait(geneticshuman.TraitAmbitious) {
			leader = p
			break
		}
	}
	if leader == nil {
		for _, p := range m.People {
			if !p.Dead() && p.Age >= ageOfAdulthood {
				leader = p
				break
			}
		}
	}
	if leader == nil {
		return
	}

	curYear := m.Geo.Calendar.GetYear()
	sponsor := "the frontier"
	if leader.City != nil {
		sponsor = leader.City.Name
	}
	cultName := "the borderlands"
	if leader.Culture != nil {
		cultName = leader.Culture.Name
	}
	expName := fmt.Sprintf("The %s Expedition to %s", leader.LastName, target.Name)
	if leader.LastName == "" {
		expName = fmt.Sprintf("%s's Expedition to %s", leader.Name(), target.Name)
	}

	roll := m.Rand.Float64()
	var outcome, summary, artName string
	var tags []string
	drama := 8.1

	switch {
	case roll < 0.48:
		// RELIC UNEARTHED!
		outcome = "Relic Unearthed"
		relicName := target.BuriedRelicName
		if relicName == "" {
			relicName = fmt.Sprintf("Relic of %s", target.Name)
		}
		artName = relicName
		kind := ArtifactKindRelic
		if strings.Contains(strings.ToLower(relicName), "horn") || strings.Contains(strings.ToLower(relicName), "astrolabe") || strings.Contains(strings.ToLower(relicName), "compass") {
			kind = ArtifactKindGrimoire
		}
		art := &Artifact{
			ID:            m.getNextArtifactID(),
			Name:          relicName,
			Kind:          kind,
			Material:      "ancient bronze and carved stone",
			CreatorName:   "The Ancients of " + target.Name,
			YearCreated:   curYear - 350,
			EngravingText: target.Lore,
			OwnerHistory: []ArtifactOwnership{
				{Year: curYear, OwnerID: leader.ID, OwnerName: leader.Name(), How: "excavated from " + target.Name},
			},
		}
		m.Artifacts = append(m.Artifacts, art)
		leader.Artifacts = append(leader.Artifacts, art)
		leader.Popularity.Add(0.28)
		leader.Gold += 90
		if leader.NickName == "" {
			leader.NickName = "the Delver"
		}
		summary = fmt.Sprintf("Leading lanterns deep into %s (%s), %s of %s unearthed the ancient %s and returned in triumph!",
			target.Name, target.ArchStyle, leader.Name(), sponsor, relicName)
		tags = []string{"ruin", "expedition", "artifact", "triumph"}
		drama = 8.6

	case roll < 0.78:
		// LOST LORE & ARCHITECTURAL INSIGHT!
		outcome = "Lost Lore"
		leader.Popularity.Add(0.20)
		leader.Stress = max(0, leader.Stress-18)
		if leader.Culture != nil {
			leader.Culture.AddTradition(CultureTradition{
				ID:          "ancient_vault_masonry",
				Name:        "Ancient Vault-Masonry",
				Description: "Architectural insights recovered from pre-history ruins.",
				OriginYear:  curYear,
			})
		}
		summary = fmt.Sprintf("%s surveyed the crumbling vaults of %s, copying ancient masonry treatises and star-charts that enriched %s's scholars.",
			leader.Name(), target.Name, cultName)
		tags = []string{"ruin", "expedition", "lore", "culture"}
		drama = 7.7

	default:
		// CURSED AWAKENING / TRAGIC EXPEDITION!
		outcome = "Cursed Awakening"
		relicName := target.BuriedRelicName
		if relicName == "" {
			relicName = "Whispering Idol of " + target.Name
		}
		artName = relicName
		art := &Artifact{
			ID:            m.getNextArtifactID(),
			Name:          relicName,
			Kind:          ArtifactKindRing,
			Material:      "obsidian veined with pale iron",
			CreatorName:   "The Forgotten Builders",
			YearCreated:   curYear - 400,
			CurseLevel:    2,
			EngravingText: "A grim warning carved into the lintel of " + target.Name,
			OwnerHistory: []ArtifactOwnership{
				{Year: curYear, OwnerID: leader.ID, OwnerName: leader.Name(), How: "excavated (cursed) from " + target.Name},
			},
		}
		m.Artifacts = append(m.Artifacts, art)
		leader.Artifacts = append(leader.Artifacts, art)
		m.addStress(leader, 32.0, "disturbing the sealed crypts of "+target.Name)
		summary = fmt.Sprintf("%s breached the sealed chambers of %s and carried back the cursed %s — though survivors whispered of weeping shadows following them home.",
			leader.Name(), target.Name, relicName)
		tags = []string{"ruin", "expedition", "cursed", "tragic"}
		drama = 8.5
	}

	target.Explored = true
	target.ExploredYear = curYear
	target.ExplorerName = leader.Name()
	target.DiscoverySummary = summary

	ev := m.History.AddCausalEvent("expedition", summary, leader.Ref(), EventMeta{
		Participants: []ObjectReference{leader.Ref()},
		RegionID:     target.RegionID,
		Tags:         tags,
		DramaWeight:  drama,
	})

	m.Expeditions = append(m.Expeditions, &Expedition{
		ID:             len(m.Expeditions) + 1,
		Name:           expName,
		LeaderID:       leader.ID,
		LeaderName:     leader.Name(),
		SponsorCity:    sponsor,
		CultureName:    cultName,
		TargetRuinID:   target.ID,
		TargetRuinName: target.Name,
		RegionID:       target.RegionID,
		StartYear:      curYear,
		EndYear:        curYear,
		Outcome:        outcome,
		Summary:        summary,
		ArtifactName:   artName,
		EventID:        ev.EventID,
	})
	m.Archive.RecordPerson(leader)
}
