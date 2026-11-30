package civ2

import (
	"fmt"
	"math/rand"
)

// CreationMyth is a culture's founding oral tradition, grounded in its actual
// local geography, climate, and procedural flora, fauna, and fungi.
type CreationMyth struct {
	ID            int    `json:"id"`
	CultureID     int    `json:"culture_id"`
	CultureName   string `json:"culture_name"`
	RegionID      int    `json:"region_id"`
	Title         string `json:"title"`
	TotemCreature string `json:"totem_creature"`
	OriginElement string `json:"origin_element"`
	Text          string `json:"text"`
}

// FolkBallad is a four-line song composed by bards to remember a landmark event,
// steeped in local drink, attire, and regional imagery.
type FolkBallad struct {
	ID           int      `json:"id"`
	Title        string   `json:"title"`
	Year         int64    `json:"year"`
	CultureID    int      `json:"culture_id"`
	CultureName  string   `json:"culture_name"`
	BardName     string   `json:"bard_name"`
	RegionID     int      `json:"region_id"`
	CauseEventID int      `json:"cause_event_id,omitempty"`
	Tone         string   `json:"tone"`
	SungOver     string   `json:"sung_over"`
	Verses       []string `json:"verses"`
}

// Prophecy is a solemn prediction spoken by a seer, shaman, or archmage whose
// fulfillment condition is actively checked against emergent world events.
type Prophecy struct {
	ID               int    `json:"id"`
	Title            string `json:"title"`
	Text             string `json:"text"`
	ProphetID        int    `json:"prophet_id"`
	ProphetName      string `json:"prophet_name"`
	CultureName      string `json:"culture_name"`
	RegionID         int    `json:"region_id"`
	SpokenYear       int64  `json:"spoken_year"`
	SpokenEventID    int    `json:"spoken_event_id,omitempty"`
	ConditionKind    string `json:"condition_kind"` // "MythicSlain", "TyrantFallen", "WonderBuilt", "BloodFeudEnded", "PlagueCured", "RuinExcavated"
	TargetID         int    `json:"target_id,omitempty"`
	TargetName       string `json:"target_name,omitempty"`
	Fulfilled        bool   `json:"fulfilled"`
	FulfilledYear    int64  `json:"fulfilled_year,omitempty"`
	FulfilledEventID int    `json:"fulfilled_event_id,omitempty"`
	FulfillmentText  string `json:"fulfillment_text,omitempty"`
}

func (m *Civ) hasCreationMyth(cultureID int) bool {
	for _, cm := range m.CreationMyths {
		if cm.CultureID == cultureID {
			return true
		}
	}
	return false
}

func (m *Civ) hasBalladForEvent(eventID int) bool {
	for _, b := range m.Ballads {
		if b.CauseEventID == eventID {
			return true
		}
	}
	return false
}

// tickFolklore ensures every culture develops a Creation Myth, composes Folk Ballads
// for landmark events, utters rare Prophecies, and checks whether emergent history
// has fulfilled any standing Prophecy.
func (m *Civ) tickFolklore() {
	m.ensureCreationMyths()
	m.composeFolkBallads()
	m.tickProphecies()
}

func (m *Civ) ensureCreationMyths() {
	for _, c := range m.Cultures.Objects {
		if c == nil || m.hasCreationMyth(c.ID) {
			continue
		}
		cm := m.generateCreationMyth(c)
		m.CreationMyths = append(m.CreationMyths, cm)
	}
}

func (m *Civ) generateCreationMyth(c *Culture) *CreationMyth {
	rng := rand.New(rand.NewSource(m.Seed ^ int64(c.ID*104729+77)))
	regionID := c.ID
	var regs []int
	for r, cid := range m.Cultures.Regions {
		if cid == c.ID {
			regs = append(regs, r)
		}
	}
	if len(regs) == 0 {
		regs = []int{regionID}
	}

	totem := "Great Stag"
	plant := "first hearth-tree"
	if m.Bio != nil {
		eco := m.Bio.GetRegionalEcology(regs)
		if len(eco.Meats) > 0 {
			totem = eco.Meats[rng.Intn(len(eco.Meats))].Name
		} else if len(eco.Furs) > 0 {
			totem = eco.Furs[rng.Intn(len(eco.Furs))].Name
		} else if len(eco.EdibleFungi) > 0 {
			totem = "Giant " + eco.EdibleFungi[rng.Intn(len(eco.EdibleFungi))].Name
		}
		if len(eco.Timbers) > 0 {
			plant = eco.Timbers[0].Name
		} else if len(eco.EdibleFungi) > 0 {
			plant = eco.EdibleFungi[0].Name
		} else if len(eco.Grains) > 0 {
			plant = eco.Grains[0].Name
		}
	}

	climate := m.ClassifyRegionClimate(regionID)
	elev := 0.0
	if regionID >= 0 && regionID < len(m.Geo.Elevation.Values) {
		elev = m.Geo.Elevation.Values[regionID]
	}
	ley := 0.0
	if regionID >= 0 && regionID < len(m.LeyIntensity) {
		ley = m.LeyIntensity[regionID]
	}
	hasVolcano := false
	for vr := range m.RegionIsVolcano {
		if m.Geo.GetDistance(regionID, vr) < 0.25 {
			hasVolcano = true
			break
		}
	}

	origin := "the First Dawn"
	var title, text string
	switch {
	case hasVolcano:
		origin = "Volcanic Fire"
		title = fmt.Sprintf("How the %s Stole the Mountain Flame", totem)
		text = fmt.Sprintf("The elders of %s sing that the world began in cold ash until the First %s tore an ember from the smoking peaks and hid it inside the bark of the %s. From that spark came both hearth-fire and the restless temper of their people.",
			c.Name, totem, plant)
	case climate == ClimateColdSubpolar:
		origin = "Glacial Ice"
		title = fmt.Sprintf("The Antler That Cracked the Winter Sky")
		text = fmt.Sprintf("According to %s myth, an endless glacier once held the sun prisoner until the Pale %s shattered the sky-ice and planted %s along the thaw. Every winter solstice, storytellers warn that the frost still remembers its defeat.",
			c.Name, totem, plant)
	case climate == ClimateHotArid:
		origin = "Starlit Dunes"
		title = fmt.Sprintf("The Seven Wells of the %s", totem)
		text = fmt.Sprintf("In %s lore, the desert was spun from fallen starlight, and only the %s knew where the buried rivers slept beneath the sand. Where its footprints lingered, %s took root and taught mortals how to endure the sun.",
			c.Name, totem, plant)
	case elev > 0.55:
		origin = "High Peaks"
		title = fmt.Sprintf("The Cloud-Carvers of %s", c.Name)
		text = fmt.Sprintf("The %s people hold that their ancestors climbed down from the thunderheads on the back of the %s, bearing seeds of %s in hollow bone. To this day they build high and swear their most solemn oaths beneath the open wind.",
			c.Name, totem, plant)
	case climate == ClimateHotHumid:
		origin = "Monsoon Canopy"
		title = fmt.Sprintf("The Rain-Weavers and the %s", totem)
		text = fmt.Sprintf("The bards of %s chant that the First Monsoon drowned the bare clay until the %s wove a floating raft of %s. Out of that green cradle rose the clans, forever bound to the turning of the rains.",
			c.Name, totem, plant)
	default:
		origin = "Living Earth"
		title = fmt.Sprintf("The Covenant of the %s", totem)
		text = fmt.Sprintf("In the oldest %s songs, the First %s struck a bargain with the river-winds beneath a canopy of %s, trading half of eternity for laughter, harvest, and song. That covenant is renewed whenever a new hall is raised.",
			c.Name, totem, plant)
	}

	if ley > 0.55 && m.MagicLevel != MagicNone {
		text += " Their mystics add that glowing ley-veins still pulse beneath the soil where that first wonder occurred."
	}

	return &CreationMyth{
		ID:            len(m.CreationMyths) + 1,
		CultureID:     c.ID,
		CultureName:   c.Name,
		RegionID:      regionID,
		Title:         title,
		TotemCreature: totem,
		OriginElement: origin,
		Text:          text,
	}
}

func (m *Civ) composeFolkBallads() {
	if m.Archive == nil || len(m.Ballads) >= 36 {
		return
	}
	curYear := m.Geo.Calendar.GetYear()
	m.Archive.mu.RLock()
	events := append([]*EventRecord(nil), m.Archive.events...)
	m.Archive.mu.RUnlock()

	composedThisYear := 0
	for i := len(events) - 1; i >= 0 && composedThisYear < 1; i-- {
		ev := events[i]
		if ev.Year < curYear-2 || ev.DramaWeight < 8.0 || m.hasBalladForEvent(ev.ID) {
			continue
		}
		if m.Rand.Float64() > 0.55 {
			continue
		}
		ballad := m.buildBalladFromEvent(ev)
		if ballad != nil {
			m.Ballads = append(m.Ballads, ballad)
			composedThisYear++
		}
	}
}

func (m *Civ) buildBalladFromEvent(ev *EventRecord) *FolkBallad {
	cult := m.GetCulture(ev.RegionID)
	cultName := "the borderlands"
	cultID := -1
	bardName := "an unnamed wanderer"
	drink := "spiced hearth-ale"
	attire := "dyed wool"

	if cult != nil {
		cultName = cult.Name
		cultID = cult.ID
		if cult.Language != nil {
			bardName = cult.Language.MakeFirstName() + " the Harper"
		}
		if cult.Cuisine != nil {
			drink = cult.Cuisine.SignatureDrinkName()
		}
		if cult.Attire != nil && cult.Attire.PrimaryDye.Name != "" {
			attire = cult.Attire.PrimaryDye.Name + "-dyed cloaks"
		}
	}

	tagSet := make(map[string]bool)
	for _, t := range ev.Tags {
		tagSet[t] = true
	}

	place := cultName
	if c := m.Cities.GetAt(ev.RegionID); c != nil {
		place = c.Name
	} else if s := m.Settlements.GetAt(ev.RegionID); s != nil {
		place = s.Name
	}

	// Determine ballad theme tag and check Content Packs ballad registry first!
	balladTag := "default"
	switch {
	case tagSet["mythic"] || tagSet["triumph"]:
		balladTag = "mythic"
	case tagSet["romance"] || tagSet["forbidden_love"]:
		balladTag = "romance"
	case tagSet["plague"] && tagSet["cure"]:
		balladTag = "plague_cure"
	case tagSet["plague"]:
		balladTag = "plague"
	case tagSet["poison"] || tagSet["betrayal"] || tagSet["conspiracy"] || tagSet["scandal"]:
		balladTag = "intrigue"
	case tagSet["wonder"]:
		balladTag = "wonder"
	case tagSet["prophecy"]:
		balladTag = "prophecy"
	case tagSet["feud"]:
		balladTag = "feud"
	}

	if b := m.PackBundle(); b != nil && len(b.Ballads) > 0 {
		var matching []int
		for i, bd := range b.Ballads {
			if bd.Tag == balladTag {
				matching = append(matching, i)
			}
		}
		if len(matching) == 0 {
			for i, bd := range b.Ballads {
				if bd.Tag == "default" {
					matching = append(matching, i)
				}
			}
		}
		if len(matching) > 0 {
			bd := b.Ballads[matching[m.Rand.Intn(len(matching))]]
			bVars := map[string]string{
				"drink":        drink,
				"attire":       attire,
				"place":        place,
				"culture.name": cultName,
				"year":         fmt.Sprintf("%d", ev.Year),
			}
			bTags := m.buildTemplateTags(ev.RegionID, bd.Tone)
			verses := make([]string, len(bd.Verses))
			for i, v := range bd.Verses {
				verses[i] = b.Phrases.ExpandText(v, bVars, bTags, m.Rand)
			}
			title := b.Phrases.ExpandText(bd.Title, bVars, bTags, m.Rand)
			tone := bd.Tone
			if tone == "" {
				tone = string(ToneEpic)
			}
			return &FolkBallad{
				ID:           len(m.Ballads) + 1,
				Title:        title,
				Year:         ev.Year,
				CultureID:    cultID,
				CultureName:  cultName,
				BardName:     bardName,
				RegionID:     ev.RegionID,
				CauseEventID: ev.ID,
				Tone:         tone,
				SungOver:     fmt.Sprintf("cups of %s in %s halls", drink, cultName),
				Verses:       verses,
			}
		}
	}

	title := fmt.Sprintf("The Song of Year %d", ev.Year)
	tone := string(ToneEpic)
	var verses []string

	switch {
	case tagSet["mythic"] || tagSet["triumph"]:
		title = fmt.Sprintf("The Lay of the Fallen Terror")
		tone = string(ToneTriumphant)
		verses = []string{
			fmt.Sprintf("Pour high the %s and silence the hall,", drink),
			fmt.Sprintf("Remember the year that the shadow did fall;"),
			fmt.Sprintf("Where banners in %s stood firm on the stone,", attire),
			fmt.Sprintf("And steel broke the monster near %s alone.", place),
		}
	case tagSet["romance"] || tagSet["forbidden_love"]:
		title = fmt.Sprintf("Two Lanterns Across the Border")
		tone = string(ToneHeartwarming)
		verses = []string{
			fmt.Sprintf("Though elders spoke bitter and borders ran red,"),
			fmt.Sprintf("Two hearts met in secret where quiet roads led;"),
			fmt.Sprintf("In %s they whispered beneath the night rain,", attire),
			fmt.Sprintf("A vow no cold council could sever in twain."),
		}
	case tagSet["plague"] && tagSet["cure"]:
		title = fmt.Sprintf("The Ballad of the White Herb")
		tone = string(ToneTriumphant)
		verses = []string{
			fmt.Sprintf("The pale bell was tolling from harbor to lane,"),
			fmt.Sprintf("And merchants fled weeping through fever and pain;"),
			fmt.Sprintf("Then out of the wilds came a healer of %s,", cultName),
			fmt.Sprintf("Who crushed the dark fever and kindled the hearth."),
		}
	case tagSet["plague"]:
		title = fmt.Sprintf("Lament of the Silent Quay")
		tone = string(ToneTragic)
		verses = []string{
			fmt.Sprintf("No sail left the jetty, no cart crossed the gate,"),
			fmt.Sprintf("Where %s stood empty and bowed to its fate;", place),
			fmt.Sprintf("We lift up our %s to the names we still keep,", drink),
			fmt.Sprintf("And sing for the neighbors laid early to sleep."),
		}
	case tagSet["poison"] || tagSet["betrayal"] || tagSet["conspiracy"] || tagSet["scandal"]:
		title = fmt.Sprintf("The Cup of Bitter Silver")
		tone = string(ToneTragic)
		verses = []string{
			fmt.Sprintf("Beware the sweet chalice when rivals smile bright,"),
			fmt.Sprintf("And footsteps grow quiet in halls of the night;"),
			fmt.Sprintf("For oaths swore in %s turned ash in the dawn,", cultName),
			fmt.Sprintf("And blood marked the floor when the guests had all gone."),
		}
	case tagSet["wonder"]:
		title = fmt.Sprintf("Hymn of the Rising Spire")
		tone = string(ToneTriumphant)
		verses = []string{
			fmt.Sprintf("Stone upon timber and chisel on gold,"),
			fmt.Sprintf("The builders of %s grew fearless and bold;", cultName),
			fmt.Sprintf("Now travelers gazing from valley and bay,"),
			fmt.Sprintf("Raise %s and marvel at what cannot decay.", drink),
		}
	case tagSet["prophecy"]:
		title = fmt.Sprintf("The Seer's Turning Wheel")
		tone = string(ToneEpic)
		verses = []string{
			fmt.Sprintf("They laughed when the oracle spoke in the gale,"),
			fmt.Sprintf("And called every omen a wanderer's tale;"),
			fmt.Sprintf("Yet time kept its ledger in iron and flame,"),
			fmt.Sprintf("And %s remembers the word as it came.", cultName),
		}
	case tagSet["feud"]:
		title = fmt.Sprintf("Ash Between Two Shields")
		tone = string(ToneTragic)
		verses = []string{
			fmt.Sprintf("Two banners once neighborly tore at the seam,"),
			fmt.Sprintf("And children inherited bitterness' dream;"),
			fmt.Sprintf("Now %s hangs heavy in rafters of pine,", attire),
			fmt.Sprintf("While mothers pray peace will outlast the bloodline."),
		}
	default:
		title = fmt.Sprintf("Chronicle Song of %s", cultName)
		verses = []string{
			fmt.Sprintf("Gather round warm by the ember-lit beam,"),
			fmt.Sprintf("With %s poured while the rafters still gleam;", drink),
			fmt.Sprintf("For Year %d shook the roads near %s,", ev.Year, place),
			fmt.Sprintf("And carved a new legend in memory's stone."),
		}
	}

	return &FolkBallad{
		ID:           len(m.Ballads) + 1,
		Title:        title,
		Year:         ev.Year,
		CultureID:    cultID,
		CultureName:  cultName,
		BardName:     bardName,
		RegionID:     ev.RegionID,
		CauseEventID: ev.ID,
		Tone:         tone,
		SungOver:     fmt.Sprintf("cups of %s in %s halls", drink, cultName),
		Verses:       verses,
	}
}

func (m *Civ) tickProphecies() {
	curYear := m.Geo.Calendar.GetYear()

	// 1. Check all unfulfilled prophecies against live emergent world state!
	for _, prop := range m.Prophecies {
		if prop.Fulfilled {
			continue
		}
		var fulfilledMsg string
		var regionID = prop.RegionID

		switch prop.ConditionKind {
		case "MythicSlain":
			for _, mt := range m.MythicThreats {
				if (prop.TargetID == 0 || mt.ID == prop.TargetID) && !mt.Active && mt.SlainYear >= prop.SpokenYear {
					fulfilledMsg = fmt.Sprintf("The ancient prophecy '%s' came to pass when %s slew %s!",
						prop.Title, mt.SlayerName, mt.Name)
					regionID = mt.RegionID
					break
				}
			}
		case "WonderBuilt":
			for _, w := range m.Wonders {
				if w.BuiltYear >= prop.SpokenYear {
					fulfilledMsg = fmt.Sprintf("The prophecy '%s' was fulfilled as %s rose in splendor at %s!",
						prop.Title, w.Name, w.CityName)
					regionID = w.RegionID
					break
				}
			}
		case "BloodFeudEnded":
			for _, f := range m.HouseFeuds {
				if (prop.TargetID == 0 || f.ID == prop.TargetID) && !f.Active && f.EndYear >= prop.SpokenYear {
					fulfilledMsg = fmt.Sprintf("The prophecy '%s' was fulfilled when %s finally ended (%s)!",
						prop.Title, f.Name, f.Resolution)
					regionID = f.RegionID
					break
				}
			}
		case "PlagueCured":
			for _, pl := range m.Plagues {
				if (prop.TargetID == 0 || pl.ID == prop.TargetID) && pl.Cured && pl.EndYear >= prop.SpokenYear {
					fulfilledMsg = fmt.Sprintf("The prophecy '%s' came true when %s broke %s with local remedies!",
						prop.Title, pl.CuredByName, pl.Name)
					regionID = pl.OriginRegionID
					break
				}
			}
		case "RuinExcavated":
			for _, ru := range m.Ruins {
				if (prop.TargetID == 0 || ru.ID == prop.TargetID) && ru.Explored && ru.ExploredYear >= prop.SpokenYear {
					fulfilledMsg = fmt.Sprintf("The prophecy '%s' was fulfilled when explorers unlocked the vaults of %s!",
						prop.Title, ru.Name)
					regionID = ru.RegionID
					break
				}
			}
		case "TyrantFallen":
			if prop.TargetID > 0 {
				if rec, ok := m.Archive.GetPerson(prop.TargetID); ok && int64(rec.DeathYear) >= prop.SpokenYear && rec.DeathYear > 0 {
					fulfilledMsg = fmt.Sprintf("The prophecy '%s' was fulfilled as the feared %s met their end (%s)!",
						prop.Title, rec.FullName, rec.CauseOfDeath)
					regionID = rec.Region
				}
			}
		}

		if fulfilledMsg != "" {
			prop.Fulfilled = true
			prop.FulfilledYear = curYear
			prop.FulfillmentText = fulfilledMsg
			ev := m.History.AddCausalEvent("prophecy_fulfilled", fulfilledMsg,
				ObjectReference{Type: ObjectTypePerson, ID: prop.ProphetID}, EventMeta{
					RegionID:     regionID,
					CauseEventID: prop.SpokenEventID,
					Tags:         []string{"prophecy", "triumph", "mythic"},
					DramaWeight:  9.3,
				})
			prop.FulfilledEventID = ev.EventID
		}
	}

	// 2. Utter a rare new Prophecy (capped at 7 per world so each feels monumental).
	if len(m.Prophecies) >= 7 || len(m.People) < 4 {
		return
	}
	if m.Rand.Float64() > 0.045 {
		return
	}

	// Prefer Shamans/Physicians, Arcane adepts, or wise elders as prophets.
	var prophet *Person
	for _, p := range m.People {
		if p.Dead() || p.Age < 22 {
			continue
		}
		if p.CourtRole == RolePhysician || p.Education == "Arcane" || p.Education == "Learning" || p.ArcaneTalent >= 0.45 || p.Age >= 45 {
			prophet = p
			break
		}
	}
	if prophet == nil {
		return
	}

	cultName := "the frontier"
	if prophet.Culture != nil {
		cultName = prophet.Culture.Name
	}

	// Pick a live condition that actually exists in the world so it can genuinely be fulfilled!
	var kind, title, text, targetName string
	var targetID int

	// Priority 1: Active Mythic Threat
	for _, mt := range m.MythicThreats {
		if mt.Active {
			kind = "MythicSlain"
			targetID = mt.ID
			targetName = mt.Name
			title = fmt.Sprintf("The Doom of %s", mt.Name)
			text = fmt.Sprintf("Before the shadow of %s swallows seven harvests, a mortal blade forged of resolve shall strike it down.", mt.Name)
			break
		}
	}
	// Priority 2: Active Plague
	if kind == "" {
		for _, pl := range m.Plagues {
			if pl.Active {
				kind = "PlagueCured"
				targetID = pl.ID
				targetName = pl.Name
				title = fmt.Sprintf("The Leaf Against %s", pl.Name)
				text = fmt.Sprintf("Though %s darkens the trade roads, one healer with wild roots shall break its fever before all lamps go out.", pl.Name)
				break
			}
		}
	}
	// Priority 3: Active House Blood Feud
	if kind == "" {
		for _, f := range m.HouseFeuds {
			if f.Active {
				kind = "BloodFeudEnded"
				targetID = f.ID
				targetName = f.Name
				title = fmt.Sprintf("The Mending of Two Shields")
				text = fmt.Sprintf("The bitter blades of %s shall be laid down when grief teaches both bloodlines the price of ash.", f.Name)
				break
			}
		}
	}
	// Priority 4: Unexplored Ancient Ruin
	if kind == "" {
		for _, ru := range m.Ruins {
			if !ru.Explored {
				kind = "RuinExcavated"
				targetID = ru.ID
				targetName = ru.Name
				title = fmt.Sprintf("The Sealed Vault of %s", ru.Name)
				text = fmt.Sprintf("What slept beneath %s shall wake when brave lanterns cross its broken lintel.", ru.Name)
				break
			}
		}
	}
	// Priority 5: Cruel / Low-Karma Notable
	if kind == "" {
		for _, p := range m.People {
			if !p.Dead() && p.ID != prophet.ID && float64(p.Karma) < 0.35 && p.Title != "" {
				kind = "TyrantFallen"
				targetID = p.ID
				targetName = p.Name()
				title = fmt.Sprintf("The Uncrowning of %s", p.Name())
				text = fmt.Sprintf("No hall built on fear endures; the shadow cast by %s shall break before their crown grows cold.", p.Name())
				break
			}
		}
	}
	// Fallback: A Monumental Wonder will rise
	if kind == "" {
		kind = "WonderBuilt"
		title = fmt.Sprintf("The Monument of %s", cultName)
		text = fmt.Sprintf("Stone and timber shall be lifted skyward into a wonder that outlives every living king of %s.", cultName)
	}

	ev := m.History.AddCausalEvent("prophecy",
		fmt.Sprintf("Seer %s of %s uttered '%s': \"%s\"", prophet.Name(), cultName, title, text),
		prophet.Ref(), EventMeta{
			Participants: []ObjectReference{prophet.Ref()},
			RegionID:     prophet.Region,
			Tags:         []string{"prophecy", "mythic"},
			DramaWeight:  7.8,
		})

	m.Prophecies = append(m.Prophecies, &Prophecy{
		ID:            len(m.Prophecies) + 1,
		Title:         title,
		Text:          text,
		ProphetID:     prophet.ID,
		ProphetName:   prophet.Name(),
		CultureName:   cultName,
		RegionID:      prophet.Region,
		SpokenYear:    curYear,
		SpokenEventID: ev.EventID,
		ConditionKind: kind,
		TargetID:      targetID,
		TargetName:    targetName,
	})
}
