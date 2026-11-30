package civ2

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// StoryTone classifies the emotional resonance of an emergent saga.
type StoryTone string

const (
	ToneTragic       StoryTone = "tragic"
	ToneTriumphant   StoryTone = "triumphant"
	ToneEpic         StoryTone = "epic"
	ToneHeartwarming StoryTone = "heartwarming"
)

// StoryBeat is a single chronological milestone in a saga with map coordinates.
type StoryBeat struct {
	EventID  int      `json:"event_id"`
	Year     int64    `json:"year"`
	RegionID int      `json:"region_id"`
	Lat      float64  `json:"lat"`
	Lon      float64  `json:"lon"`
	Text     string   `json:"text"`
	Tags     []string `json:"tags,omitempty"`
}

// Story is a cohesive, multi-paragraph emergent chronicle extracted from the causal graph.
type Story struct {
	ID             string      `json:"id"`
	Title          string      `json:"title"`
	Tone           StoryTone   `json:"tone"`
	Kind           string      `json:"kind"` // "Tragedy", "Triumph", "War Chronicle", "Heirloom Saga", "Mythic Hunt", "Forbidden Love", "Merchant Empire"
	StartYear      int64       `json:"start_year"`
	EndYear        int64       `json:"end_year"`
	Score          float64     `json:"score"`
	RegionID       int         `json:"region_id"`
	Lat            float64     `json:"lat"`
	Lon            float64     `json:"lon"`
	CultureName    string      `json:"culture_name,omitempty"`
	Protagonists   []string    `json:"protagonists,omitempty"`
	Prose          string      `json:"prose"`
	Beats          []StoryBeat `json:"beats"`
	CauseEventID   int         `json:"cause_event_id,omitempty"`
	EmotionalHooks []string    `json:"emotional_hooks,omitempty"`
}

// WorldEra represents a named historical age derived from dominant world activity.
type WorldEra struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	StartYear     int64  `json:"start_year"`
	EndYear       int64  `json:"end_year"`
	DominantTheme string `json:"dominant_theme"`
	Summary       string `json:"summary"`
	EventCount    int    `json:"event_count"`
}

// StoryBundle is a complete, LLM-ready and human-readable export of a world's legends.
type StoryBundle struct {
	CurrentYear   int64            `json:"current_year"`
	MagicLevel    string           `json:"magic_level"`
	Eras          []WorldEra       `json:"eras"`
	Stories       []*Story         `json:"stories"`
	Heroes        []*PersonRecord  `json:"heroes,omitempty"`
	Villains      []*PersonRecord  `json:"villains,omitempty"`
	Houses        []*DynasticHouse `json:"houses,omitempty"`
	CreationMyths []*CreationMyth  `json:"creation_myths,omitempty"`
	Ballads       []*FolkBallad    `json:"ballads,omitempty"`
	Prophecies    []*Prophecy      `json:"prophecies,omitempty"`
	Ruins         []*Ruin          `json:"ruins,omitempty"`
	Plagues       []*Plague        `json:"plagues,omitempty"`
	Festivals     []*Festival      `json:"festivals,omitempty"`
}

func (m *Civ) regionLatLon(r int) (float64, float64) {
	if r >= 0 && r < len(m.LatLon) {
		return m.LatLon[r][0], m.LatLon[r][1]
	}
	return 0, 0
}

func (m *Civ) cultureContextAt(r int) (name, archPhrase, attirePhrase, dish, drink string) {
	c := m.Cultures.GetAt(r)
	if c == nil && len(m.Cultures.Objects) > 0 {
		c = m.Cultures.Objects[0]
	}
	if c == nil {
		return "the realm", "weathered stone halls", "woven wool cloaks", "hearth stew", "spiced ale"
	}
	name = c.Name
	archPhrase = c.Architecture.ShortPhrase()
	attirePhrase = c.Attire.ShortPhrase()
	dish = c.Cuisine.FeastDish()
	drink = c.Cuisine.SignatureDrinkName()
	return
}

// ComputeEras segments world history into evocative named World Ages.
func (m *Civ) ComputeEras() []WorldEra {
	if m.Archive == nil {
		return nil
	}
	m.Archive.mu.RLock()
	events := append([]*EventRecord(nil), m.Archive.events...)
	m.Archive.mu.RUnlock()

	curYear := m.Geo.Calendar.GetYear()
	if len(events) == 0 {
		return []WorldEra{{
			ID:            1,
			Name:          "Age of First Hearths",
			StartYear:     0,
			EndYear:       curYear,
			DominantTheme: "founding",
			Summary:       "Early tribes and settlements first shaped their vernacular crafts and hearths.",
		}}
	}

	minY, maxY := events[0].Year, events[len(events)-1].Year
	if curYear > maxY {
		maxY = curYear
	}
	span := maxY - minY
	numEras := 1
	if span >= 160 {
		numEras = 4
	} else if span >= 90 {
		numEras = 3
	} else if span >= 35 {
		numEras = 2
	}
	bucketSize := max(int64(1), (span+int64(numEras))/int64(numEras))

	var eras []WorldEra
	usedThemes := make(map[string]int)
	for i := 0; i < numEras; i++ {
		sy := minY + int64(i)*bucketSize
		ey := sy + bucketSize - 1
		if i == numEras-1 {
			ey = maxY
		}
		scores := map[string]float64{}
		total := 0
		for _, ev := range events {
			if ev.Year >= sy && ev.Year <= ey {
				total++
				switch ev.Type {
				case "war":
					scores["war"] += 22.0
				case "battle":
					scores["war"] += 12.0
				case HistoryEventEconomy:
					scores["trade"] += 18.0
				case HistoryEventTrade:
					scores["trade"] += 2.5
				case HistoryEventMythic:
					scores["mythic"] += 32.0
				case HistoryEventMagic:
					scores["magic"] += 22.0
				case HistoryEventWonder:
					scores["wonder"] += 26.0
				case "masterwork":
					scores["wonder"] += 14.0
				case HistoryEventWeather, HistoryEventDisaster:
					scores["calamity"] += 0.20
				case "feast", "romance", HistoryEventCulture:
					scores["culture"] += 11.0
				case "vow", "vengeance", "curse", "conspiracy", "scandal", "blackmail", "rumor", "mental_break", "court":
					scores["intrigue"] += 15.0
				}
			}
		}

		theme := "founding"
		name := "Age of First Hearths"
		summary := "Cultures took root across continents, raising vernacular halls and carving local traditions."
		if i > 0 {
			best := 0.0
			for k, v := range scores {
				// Down-weight themes already used in earlier eras so ages reflect evolving epochs.
				adj := v / (1.0 + float64(usedThemes[k])*2.5)
				if adj > best {
					best = adj
					theme = k
				}
			}
			switch theme {
			case "war":
				name = "Age of Ash and Iron"
				summary = "Rival powers clashed in bitter campaigns, duels, and sieges that reshaped borders."
			case "trade":
				name = "Age of Silk and Spices"
				summary = "Maritime currents and merchant leagues bound distant ports in booming luxury trade."
			case "mythic":
				name = "Age of the Wyrm"
				summary = "Ancient mythic beasts stirred from volcano and trench, testing champions across the world."
			case "magic":
				name = "Age of the Resonant Ley"
				summary = "Arcane orders rose atop tectonic ley nexuses, bending storm, stone, and shadow."
			case "wonder":
				name = "Age of Monumental Wonders"
				summary = "Golden-age artisans and architects raised timeless citadels and engraved heirlooms."
			case "calamity":
				name = "Age of Tempests and Famine"
				summary = "Cyclones, blizzards, and droughts tested the resilience of every hearth and granary."
			case "culture":
				name = "Age of Feasts and Songs"
				summary = "Grand banquets, culinary fusion, and tangled courtly bonds defined an era of splendor."
			case "intrigue":
				name = "Age of Oaths and Shadows"
				summary = "Blood vows, cursed relics, and whispered treacheries reshaped dynasties from within."
			}
		}
		if usedThemes[theme] > 0 {
			ordinals := []string{"Second", "Third", "Fourth"}
			idx := min(usedThemes[theme]-1, len(ordinals)-1)
			name = fmt.Sprintf("%s %s", ordinals[idx], name)
		}
		usedThemes[theme]++

		eras = append(eras, WorldEra{
			ID:            i + 1,
			Name:          name,
			StartYear:     sy,
			EndYear:       ey,
			DominantTheme: theme,
			Summary:       summary,
			EventCount:    total,
		})
	}
	return eras
}

// ExtractStories walks the Causal Event Graph and world registries to produce
// ranked, emotionally resonant Dwarf-Fortress-style sagas.
func (m *Civ) ExtractStories(toneFilter string, limit int) []*Story {
	if m.Archive == nil {
		return nil
	}
	m.Archive.SyncWorldState(m)
	if limit <= 0 {
		limit = 20
	}
	tf := strings.ToLower(strings.TrimSpace(toneFilter))
	if tf == "all" {
		tf = ""
	}

	m.Archive.mu.RLock()
	allEvents := append([]*EventRecord(nil), m.Archive.events...)
	m.Archive.mu.RUnlock()

	var stories []*Story
	seenRoots := make(map[int]bool)

	// 1. Causal Personal Arcs (Poisoned Feasts, Vengeance, Forbidden Loves, Curses, Betrayals, Sacrifices).
	for _, ev := range allEvents {
		if ev.DramaWeight < 6.8 {
			continue
		}
		chain := m.Archive.GetCausalChain(ev.ID)
		if len(chain) == 0 {
			continue
		}
		rootID := chain[0].ID
		if seenRoots[rootID] {
			continue
		}
		// Skip war/mythic roots handled by dedicated composers below, unless they hold
		// high-drama personal turning points (betrayals, duels, last stands, vengeance).
		if ev.Type == HistoryEventMythic || chain[0].Type == HistoryEventMythic {
			continue
		}
		if (ev.Type == "war" || ev.Type == "battle") && !hasAnyTag(ev.Tags, "betrayal", "duel", "last_stand", "vengeance") {
			continue
		}
		seenRoots[rootID] = true

		if st := m.composeCausalStory(chain); st != nil {
			stories = append(stories, st)
		}
	}

	// 2. Epic Named War Chronicles.
	for _, w := range m.Wars {
		if len(w.Battles) == 0 && w.Active {
			continue
		}
		if st := m.composeWarStory(w); st != nil {
			stories = append(stories, st)
		}
	}

	// 3. Multi-Generational Heirloom / Masterwork Sagas.
	for _, art := range m.Artifacts {
		if art.Name == "" || (art.EngravingText == "" && len(art.OwnerHistory) < 2) {
			continue
		}
		if st := m.composeArtifactStory(art); st != nil {
			stories = append(stories, st)
		}
	}

	// 4. Mythic Beast Hunts & Heroic Martyrs.
	for _, beast := range m.MythicThreats {
		if st := m.composeMythicStory(beast); st != nil {
			stories = append(stories, st)
		}
	}

	// 5. Merchant Empires & Vernacular Wonders.
	for _, w := range m.Wonders {
		if st := m.composeWonderStory(w); st != nil {
			stories = append(stories, st)
		}
	}

	// 6. Multi-Generational Dynastic Blood Feuds.
	for _, f := range m.HouseFeuds {
		if st := m.composeHouseFeudStory(f); st != nil {
			stories = append(stories, st)
		}
	}

	// 7. Trade-Route Plagues & Healer Breakthroughs.
	for _, pl := range m.Plagues {
		if st := m.composePlagueStory(pl); st != nil {
			stories = append(stories, st)
		}
	}

	// 8. Fulfilled Prophecies.
	for _, prop := range m.Prophecies {
		if prop.Fulfilled {
			if st := m.composeProphecyStory(prop); st != nil {
				stories = append(stories, st)
			}
		}
	}

	// Filter by tone if requested.
	if tf != "" {
		filtered := make([]*Story, 0, len(stories))
		for _, s := range stories {
			if string(s.Tone) == tf {
				filtered = append(filtered, s)
			}
		}
		stories = filtered
	}

	// Sort deterministically by score desc, then newest end year desc, then ID.
	sort.Slice(stories, func(i, j int) bool {
		if math.Abs(stories[i].Score-stories[j].Score) > 1e-6 {
			return stories[i].Score > stories[j].Score
		}
		if stories[i].EndYear != stories[j].EndYear {
			return stories[i].EndYear > stories[j].EndYear
		}
		return stories[i].ID < stories[j].ID
	})

	if len(stories) > limit {
		stories = stories[:limit]
	}
	return stories
}

func (m *Civ) composeCausalStory(chain []*EventRecord) *Story {
	if len(chain) == 0 {
		return nil
	}
	first := chain[0]
	last := chain[len(chain)-1]

	// Determine emotional tone & kind from tags across the causal lineage.
	tragicPts, triumphPts := 0.0, 0.0
	var hooks []string
	hookSeen := map[string]bool{}
	addHook := func(h string) {
		if !hookSeen[h] {
			hookSeen[h] = true
			hooks = append(hooks, h)
		}
	}

	maxDrama := 0.0
	regionID := first.RegionID
	for _, ev := range chain {
		if ev.DramaWeight > maxDrama {
			maxDrama = ev.DramaWeight
		}
		if regionID < 0 && ev.RegionID >= 0 {
			regionID = ev.RegionID
		}
		for _, tag := range ev.Tags {
			switch tag {
			case "tragic", "heartbreak", "sacrifice", "betrayal", "poison", "corruption", "cataclysm", "scandal", "rage", "paranoid_purge", "assassination", "coup":
				tragicPts += 2.0
				addHook(tag)
			case "triumphant", "heroic", "slaying", "last_stand", "peace", "foiled", "exoneration", "compassion", "counsel":
				triumphPts += 2.0
				addHook(tag)
			case "vengeance", "romance", "curse", "heirloom", "magic", "feast", "conspiracy", "slander", "rumor", "upbringing", "mental_break":
				addHook(tag)
			}
		}
	}

	tone := ToneEpic
	kind := "Chronicle"
	switch {
	case tragicPts > triumphPts:
		tone = ToneTragic
		kind = "Tragedy"
	case triumphPts > tragicPts:
		tone = ToneTriumphant
		kind = "Triumph"
	case hasAnyTag(last.Tags, "tragic", "heartbreak", "death", "betrayal", "corruption"):
		tone = ToneTragic
		kind = "Tragedy"
	default:
		tone = ToneTriumphant
		kind = "Triumph"
	}

	// Collect named protagonists from archive.
	var protags []string
	seenP := map[int]bool{}
	for _, ev := range chain {
		for _, ref := range ev.Participants {
			if ref.Type == ObjectTypePerson && !seenP[ref.ID] {
				seenP[ref.ID] = true
				if pr, ok := m.Archive.GetPerson(ref.ID); ok {
					protags = append(protags, pr.FullName)
				}
			}
		}
	}

	cultName, archPhrase, attirePhrase, dish, drink := m.cultureContextAt(regionID)
	weatherAtmo := m.Geo.WeatherAtmospherePhrase(regionID)
	lat, lon := m.regionLatLon(regionID)

	// Craft evocative title!
	title := fmt.Sprintf("Chronicle of %s (Year %d)", cultName, first.Year)
	switch {
	case hookSeen["poison"] && hookSeen["feast"]:
		title = fmt.Sprintf("The Poisoned Goblet of %s", cultName)
		kind = "Tragedy"
	case hookSeen["conspiracy"] && hookSeen["foiled"]:
		title = fmt.Sprintf("The Spymaster's Vigil in %s", cultName)
		kind = "Palace Intrigue"
	case hookSeen["conspiracy"] && hookSeen["coup"]:
		title = fmt.Sprintf("The Shadow Coup of %s", cultName)
		kind = "Palace Intrigue"
	case hookSeen["conspiracy"] && hookSeen["assassination"]:
		title = fmt.Sprintf("The Whispered Dagger of %s", cultName)
		kind = "Palace Intrigue"
	case hookSeen["slander"] && hookSeen["exoneration"]:
		title = fmt.Sprintf("The Unmasking of the Slanderer")
		kind = "Palace Intrigue"
	case hookSeen["slander"]:
		title = fmt.Sprintf("The Lie That Burned %s", cultName)
		kind = "Palace Intrigue"
	case hookSeen["scandal"]:
		title = fmt.Sprintf("The Scandal of %s", firstNameOr(protags, cultName))
		kind = "Palace Intrigue"
	case hookSeen["paranoid_purge"]:
		title = fmt.Sprintf("The Mad Purge of %s", firstNameOr(protags, cultName))
		kind = "Tragedy"
	case hookSeen["rage"]:
		title = fmt.Sprintf("The Wrath of %s", firstNameOr(protags, cultName))
		kind = "Tragedy"
	case hookSeen["upbringing"] && hookSeen["compassion"]:
		title = fmt.Sprintf("The Merciful Heir of %s", cultName)
		kind = "Upbringing"
	case hookSeen["upbringing"]:
		title = fmt.Sprintf("The Shaping of %s", firstNameOr(protags, cultName))
		kind = "Upbringing"
	case hookSeen["romance"] && tone == ToneTragic:
		title = fmt.Sprintf("The Star-Crossed Lovers of Year %d", first.Year)
		kind = "Forbidden Love"
	case hookSeen["romance"] && tone == ToneTriumphant:
		title = fmt.Sprintf("Love Beyond the Wall of %s", cultName)
		kind = "Forbidden Love"
	case hookSeen["vengeance"] && tone == ToneTriumphant:
		title = fmt.Sprintf("The Reckoning of %s", firstNameOr(protags, cultName))
		kind = "Triumph"
	case hookSeen["vengeance"] && tone == ToneTragic:
		title = fmt.Sprintf("The Bitter Oath of %s", firstNameOr(protags, cultName))
		kind = "Tragedy"
	case hookSeen["curse"] && tone == ToneTriumphant:
		title = fmt.Sprintf("The Breaking of the Shadow Hex")
		kind = "Triumph"
	case hookSeen["curse"] && tone == ToneTragic:
		title = fmt.Sprintf("The Fall of %s", firstNameOr(protags, cultName))
		kind = "Tragedy"
	case hookSeen["betrayal"]:
		title = fmt.Sprintf("The Betrayal Beneath %s", strings.Title(archPhrase))
		kind = "Tragedy"
	case hookSeen["last_stand"]:
		title = fmt.Sprintf("The Unbroken Stand of %s", firstNameOr(protags, cultName))
		kind = "Triumph"
	case hookSeen["cataclysm"]:
		title = fmt.Sprintf("The Violet Shattering of %s", cultName)
		kind = "Tragedy"
	case hookSeen["sacrifice"]:
		title = fmt.Sprintf("The Martyr's Vigil of %s", firstNameOr(protags, cultName))
		kind = "Tragedy"
	}

	// Build rich sensory multi-paragraph prose grounded in local climate, weather & vernacular culture!
	// Draw varied phrasings from the active Content Pack PhraseBank (with LRU anti-repetition!).
	var para strings.Builder
	pbVars := map[string]string{
		"year":               fmt.Sprintf("%d", first.Year),
		"weather.atmosphere": weatherAtmo,
		"culture.arch":       archPhrase,
		"culture.name":       cultName,
		"culture.attire":     attirePhrase,
		"culture.dish":       dish,
		"culture.drink":      drink,
		"first_msg":          first.Message,
	}
	pbTags := m.buildTemplateTags(regionID, string(tone))
	var opening string
	if b := m.PackBundle(); b != nil && b.Phrases != nil {
		opening, _ = b.Phrases.Render("chronicle.opening", pbVars, pbTags, m.Rand)
	}
	if opening == "" {
		opening = fmt.Sprintf("In Year %d, beneath the %s skies and %s of the %s — a folk clad in %s who gathered over %s and %s — a turning point began: %s",
			first.Year, weatherAtmo, archPhrase, cultName, attirePhrase, dish, drink, first.Message)
	}
	para.WriteString(opening)

	if len(chain) > 2 {
		para.WriteString("\n\n")
		for idx := 1; idx < len(chain)-1 && idx <= 4; idx++ {
			ev := chain[idx]
			fmt.Fprintf(&para, "In Year %d, %s ", ev.Year, lowerFirst(ev.Message))
		}
	}
	if len(chain) > 1 {
		para.WriteString("\n\n")
		pbVars["year"] = fmt.Sprintf("%d", last.Year)
		pbVars["last_msg"] = last.Message
		endKey := "chronicle.ending.triumphant"
		if tone == ToneTragic {
			endKey = "chronicle.ending.tragic"
		} else if tone == ToneHeartwarming {
			endKey = "chronicle.ending.heartwarming"
		}
		var ending string
		if b := m.PackBundle(); b != nil && b.Phrases != nil {
			ending, _ = b.Phrases.Render(endKey, pbVars, pbTags, m.Rand)
		}
		if ending == "" {
			if tone == ToneTragic {
				ending = fmt.Sprintf("Yet sorrow had the final word in Year %d: %s Long afterward, singers of %s still recalled the tale in hushed voices.",
					last.Year, last.Message, cultName)
			} else {
				ending = fmt.Sprintf("At last, in Year %d, triumph rang across the land: %s To this day, the %s raise cups of %s in memory of that hour.",
					last.Year, last.Message, cultName, drink)
			}
		}
		para.WriteString(ending)
	}

	beats := make([]StoryBeat, 0, len(chain))
	for _, ev := range chain {
		bLat, bLon := m.regionLatLon(ev.RegionID)
		beats = append(beats, StoryBeat{
			EventID:  ev.ID,
			Year:     ev.Year,
			RegionID: ev.RegionID,
			Lat:      bLat,
			Lon:      bLon,
			Text:     ev.Message,
			Tags:     ev.Tags,
		})
	}

	score := maxDrama + float64(len(chain))*1.4
	if hookSeen["poison"] || hookSeen["romance"] || hookSeen["vengeance"] || hookSeen["sacrifice"] {
		score += 2.2
	}

	return &Story{
		ID:             fmt.Sprintf("causal-%d", first.ID),
		Title:          title,
		Tone:           tone,
		Kind:           kind,
		StartYear:      first.Year,
		EndYear:        last.Year,
		Score:          score,
		RegionID:       regionID,
		Lat:            lat,
		Lon:            lon,
		CultureName:    cultName,
		Protagonists:   protags,
		Prose:          para.String(),
		Beats:          beats,
		CauseEventID:   first.ID,
		EmotionalHooks: hooks,
	}
}

func (m *Civ) composeWarStory(w *War) *Story {
	cultName, archPhrase, attirePhrase, _, _ := m.cultureContextAt(w.RegionID)
	lat, lon := m.regionLatLon(w.RegionID)
	endY := w.EndYear
	if w.Active {
		endY = m.Geo.Calendar.GetYear()
	}

	var para strings.Builder
	fmt.Fprintf(&para, "%s erupted in Year %d when %s marched against %s over a %s. Warriors arrayed in %s clashed beneath the %s of the frontier.",
		w.Name, w.StartYear, w.AttackerName, w.DefenderName, strings.ToLower(string(w.CasusBelli)), attirePhrase, archPhrase)

	var beats []StoryBeat
	var protags []string
	seenP := map[string]bool{}
	addP := func(n string) {
		if n != "" && !seenP[n] {
			seenP[n] = true
			protags = append(protags, n)
		}
	}

	if len(w.Battles) > 0 {
		para.WriteString("\n\n")
		for idx, bt := range w.Battles {
			bLat, bLon := m.regionLatLon(bt.RegionID)
			addP(bt.AttackerCmdName)
			addP(bt.DefenderCmdName)
			beatText := fmt.Sprintf("%s: %s triumphed (%d fallen).", bt.Name, bt.WinnerName, bt.Casualties)
			if bt.Highlight != "" {
				beatText += " " + bt.Highlight
			}
			beats = append(beats, StoryBeat{
				EventID:  bt.EventID,
				Year:     bt.Year,
				RegionID: bt.RegionID,
				Lat:      bLat,
				Lon:      bLon,
				Text:     beatText,
				Tags:     []string{"war", "battle"},
			})
			if idx < 3 {
				proseBeat := fmt.Sprintf("%s triumphed (%d fallen).", bt.WinnerName, bt.Casualties)
				if bt.Highlight != "" {
					proseBeat += " " + bt.Highlight
				}
				fmt.Fprintf(&para, "In Year %d at %s, %s ", bt.Year, bt.Name, proseBeat)
			}
		}
	}

	para.WriteString("\n\n")
	if w.Active {
		fmt.Fprintf(&para, "The conflict still rages across %s, having already claimed %d lives across %d battles.", cultName, w.TotalCasualties, len(w.Battles))
	} else {
		fmt.Fprintf(&para, "Exhaustion finally brought the %s in Year %d (%s), leaving %d fallen to mourn across the borderlands.",
			w.TreatyName, w.EndYear, w.Outcome, w.TotalCasualties)
	}

	tone := ToneEpic
	if w.TotalCasualties > 400 {
		tone = ToneTragic
	}
	return &Story{
		ID:             fmt.Sprintf("war-%d", w.ID),
		Title:          w.Name,
		Tone:           tone,
		Kind:           "War Chronicle",
		StartYear:      w.StartYear,
		EndYear:        endY,
		Score:          6.5 + float64(len(w.Battles))*1.6 + math.Min(3.0, float64(w.TotalCasualties)/250.0),
		RegionID:       w.RegionID,
		Lat:            lat,
		Lon:            lon,
		CultureName:    cultName,
		Protagonists:   protags,
		Prose:          para.String(),
		Beats:          beats,
		CauseEventID:   w.CauseEventID,
		EmotionalHooks: []string{"war", strings.ToLower(string(w.CasusBelli))},
	}
}

func (m *Civ) composeArtifactStory(art *Artifact) *Story {
	var regionID int
	if art.CreatorID > 0 {
		if pr, ok := m.Archive.GetPerson(art.CreatorID); ok {
			regionID = pr.Region
		}
	}
	cultName, _, _, _, _ := m.cultureContextAt(regionID)
	lat, lon := m.regionLatLon(regionID)

	var para strings.Builder
	kind := string(art.Kind)
	if kind == "" {
		kind = "relic"
	}
	fmt.Fprintf(&para, "In Year %d, %s fashioned the legendary %s %s from %s",
		art.YearCreated, art.CreatorName, strings.ToLower(kind), art.Name, art.Material)
	if art.EngravingText != "" {
		fmt.Fprintf(&para, ", bearing an intricate depiction of %s", trimSentence(art.EngravingText))
	}
	para.WriteString(".")

	var beats []StoryBeat
	var protags []string
	endY := art.YearCreated
	if len(art.OwnerHistory) > 0 {
		para.WriteString("\n\n")
		for _, oh := range art.OwnerHistory {
			if oh.Year > endY {
				endY = oh.Year
			}
			protags = append(protags, oh.OwnerName)
			line := fmt.Sprintf("Year %d: %s (%s by %s).", oh.Year, art.Name, oh.How, oh.OwnerName)
			beats = append(beats, StoryBeat{
				Year:     oh.Year,
				RegionID: regionID,
				Lat:      lat,
				Lon:      lon,
				Text:     line,
				Tags:     []string{"heirloom", oh.How},
			})
		}
		fmt.Fprintf(&para, "Across %d hands — from %s to %s — the %s became a living witness to the fortunes of %s.",
			len(art.OwnerHistory), art.OwnerHistory[0].OwnerName, art.OwnerHistory[len(art.OwnerHistory)-1].OwnerName, strings.ToLower(kind), cultName)
	}
	if len(art.NotedDeeds) > 0 {
		para.WriteString(" Chronicles recall: " + strings.Join(art.NotedDeeds, "; ") + ".")
	}

	tone := ToneEpic
	if art.CurseLevel > 0 {
		tone = ToneTragic
	} else if len(art.NotedDeeds) > 0 {
		tone = ToneTriumphant
	}
	return &Story{
		ID:             fmt.Sprintf("artifact-%d", art.ID),
		Title:          fmt.Sprintf("The Saga of %s", art.Name),
		Tone:           tone,
		Kind:           "Heirloom Saga",
		StartYear:      art.YearCreated,
		EndYear:        endY,
		Score:          6.2 + float64(len(art.OwnerHistory))*1.8 + float64(len(art.NotedDeeds))*1.5,
		RegionID:       regionID,
		Lat:            lat,
		Lon:            lon,
		CultureName:    cultName,
		Protagonists:   protags,
		Prose:          para.String(),
		Beats:          beats,
		CauseEventID:   art.EngravingEventID,
		EmotionalHooks: []string{"heirloom", "masterwork"},
	}
}

func (m *Civ) composeMythicStory(beast *MythicThreat) *Story {
	cultName, archPhrase, _, _, drink := m.cultureContextAt(beast.RegionID)
	lat, lon := m.regionLatLon(beast.RegionID)
	endY := beast.SlainYear
	if beast.Active {
		endY = m.Geo.Calendar.GetYear()
	}

	var para strings.Builder
	fmt.Fprintf(&para, "In Year %d, terror descended upon the %s when the %s %s stirred near their %s, claiming %d souls in its rampage.",
		beast.AwakenedYear, cultName, beast.Kind, beast.Name, archPhrase, beast.Victims)

	tone := ToneTragic
	title := fmt.Sprintf("The Shadow of %s", beast.Name)
	var protags []string
	if !beast.Active && beast.SlayerName != "" {
		tone = ToneTriumphant
		title = fmt.Sprintf("The Slaying of %s", beast.Name)
		protags = append(protags, beast.SlayerName)
		fmt.Fprintf(&para, "\n\nIn Year %d, %s marched out to face the monster alone and struck %s down! To this day the %s carve its fall into their lintels and toast %s with %s.",
			beast.SlainYear, beast.SlayerName, beast.Name, cultName, beast.SlayerName, drink)
	} else {
		fmt.Fprintf(&para, "\n\nEven now in Year %d, %s still stalks the frontier, awaiting a champion bold enough to end its reign.",
			endY, beast.Name)
	}

	chain := m.Archive.GetCausalChain(beast.CauseEventID)
	beats := make([]StoryBeat, 0, len(chain))
	for _, ev := range chain {
		bLat, bLon := m.regionLatLon(ev.RegionID)
		beats = append(beats, StoryBeat{
			EventID:  ev.ID,
			Year:     ev.Year,
			RegionID: ev.RegionID,
			Lat:      bLat,
			Lon:      bLon,
			Text:     ev.Message,
			Tags:     ev.Tags,
		})
	}

	return &Story{
		ID:             fmt.Sprintf("mythic-%d", beast.ID),
		Title:          title,
		Tone:           tone,
		Kind:           "Mythic Hunt",
		StartYear:      beast.AwakenedYear,
		EndYear:        endY,
		Score:          8.8 + float64(len(beats))*0.8,
		RegionID:       beast.RegionID,
		Lat:            lat,
		Lon:            lon,
		CultureName:    cultName,
		Protagonists:   protags,
		Prose:          para.String(),
		Beats:          beats,
		CauseEventID:   beast.CauseEventID,
		EmotionalHooks: []string{"mythic", "magic"},
	}
}

func (m *Civ) composeWonderStory(w *Wonder) *Story {
	lat, lon := m.regionLatLon(w.RegionID)
	var protags []string
	if w.BuilderName != "" {
		protags = append(protags, w.BuilderName)
	}
	prose := fmt.Sprintf("In Year %d, artisans of the %s completed %s in %s — %s",
		w.BuiltYear, w.CultureName, w.Name, w.CityName, w.Description)
	if w.BuilderName != "" {
		prose += fmt.Sprintf("\n\nCommissioned under %s, its silhouette became the enduring pride of %s.", w.BuilderName, w.CityName)
	}
	return &Story{
		ID:             fmt.Sprintf("wonder-%d", w.ID),
		Title:          fmt.Sprintf("The Raising of %s", w.Name),
		Tone:           ToneTriumphant,
		Kind:           "Wonder",
		StartYear:      w.BuiltYear,
		EndYear:        w.BuiltYear,
		Score:          6.8,
		RegionID:       w.RegionID,
		Lat:            lat,
		Lon:            lon,
		CultureName:    w.CultureName,
		Protagonists:   protags,
		Prose:          prose,
		Beats:          []StoryBeat{{Year: w.BuiltYear, RegionID: w.RegionID, Lat: lat, Lon: lon, Text: prose, Tags: []string{"wonder", "architecture"}}},
		EmotionalHooks: []string{"wonder", "triumphant"},
	}
}

func (m *Civ) composeHouseFeudStory(f *HouseFeud) *Story {
	lat, lon := m.regionLatLon(f.RegionID)
	cultName, archPhrase, _, _, _ := m.cultureContextAt(f.RegionID)
	endY := f.EndYear
	if f.Active {
		endY = m.Geo.Calendar.GetYear()
	}
	tone := ToneTragic
	prose := fmt.Sprintf("In Year %d, %s ignited between %s and %s beneath the %s of %s (%s).",
		f.StartYear, f.Name, f.HouseAName, f.HouseBName, archPhrase, cultName, f.Cause)
	if f.Active {
		prose += fmt.Sprintf("\n\nThe vendetta still smolders after claiming %d lives between the two noble shields.", f.Casualties)
	} else {
		tone = ToneHeartwarming
		prose += fmt.Sprintf("\n\nAfter %d lives were lost across bitter years, the feud finally closed in Year %d (%s).", f.Casualties, f.EndYear, f.Resolution)
	}
	return &Story{
		ID:             fmt.Sprintf("feud-%d", f.ID),
		Title:          f.Name,
		Tone:           tone,
		Kind:           "Blood Feud",
		StartYear:      f.StartYear,
		EndYear:        endY,
		Score:          7.6 + float64(f.Casualties)*0.7,
		RegionID:       f.RegionID,
		Lat:            lat,
		Lon:            lon,
		CultureName:    cultName,
		Protagonists:   []string{f.HouseAName, f.HouseBName},
		Prose:          prose,
		Beats:          []StoryBeat{{Year: f.StartYear, RegionID: f.RegionID, Lat: lat, Lon: lon, Text: prose, Tags: []string{"feud", "dynasty"}}},
		CauseEventID:   f.CauseEventID,
		EmotionalHooks: []string{"feud", "dynasty"},
	}
}

func (m *Civ) composePlagueStory(pl *Plague) *Story {
	lat, lon := m.regionLatLon(pl.OriginRegionID)
	cultName, _, _, _, _ := m.cultureContextAt(pl.OriginRegionID)
	endY := pl.EndYear
	if pl.Active {
		endY = m.Geo.Calendar.GetYear()
	}
	tone := ToneTragic
	prose := fmt.Sprintf("In Year %d, %s (%s) broke out in %s and spread along the trade lanes across %d cities, claiming %d souls.",
		pl.StartYear, pl.Name, pl.Strain, pl.OriginCityName, len(pl.InfectedCityIDs), pl.TotalDeaths)
	var protags []string
	if pl.Cured {
		tone = ToneTriumphant
		protags = append(protags, pl.CuredByName)
		prose += fmt.Sprintf("\n\nIn Year %d, %s turned the tide by brewing %s, breaking the epidemic and earning renown as a savior of the realm.",
			pl.EndYear, pl.CuredByName, pl.RemedyUsed)
	} else if !pl.Active {
		prose += fmt.Sprintf("\n\nThe sickness finally burned itself out in Year %d, leaving quiet quays and scarred memories.", pl.EndYear)
	} else {
		prose += "\n\nPhysicians and shamans still race to discover a remedy as merchant ships carry rumors of empty streets."
	}
	return &Story{
		ID:             fmt.Sprintf("plague-%d", pl.ID),
		Title:          fmt.Sprintf("The Visitation of %s", pl.Name),
		Tone:           tone,
		Kind:           "Plague Chronicle",
		StartYear:      pl.StartYear,
		EndYear:        endY,
		Score:          8.4 + float64(len(pl.InfectedCityIDs))*0.4,
		RegionID:       pl.OriginRegionID,
		Lat:            lat,
		Lon:            lon,
		CultureName:    cultName,
		Protagonists:   protags,
		Prose:          prose,
		Beats:          []StoryBeat{{Year: pl.StartYear, RegionID: pl.OriginRegionID, Lat: lat, Lon: lon, Text: prose, Tags: []string{"plague", "trade"}}},
		CauseEventID:   pl.CauseEventID,
		EmotionalHooks: []string{"plague", "calamity"},
	}
}

func (m *Civ) composeProphecyStory(prop *Prophecy) *Story {
	lat, lon := m.regionLatLon(prop.RegionID)
	prose := fmt.Sprintf("In Year %d, seer %s of %s spoke '%s': \"%s\"\n\n%s (Year %d).",
		prop.SpokenYear, prop.ProphetName, prop.CultureName, prop.Title, prop.Text, prop.FulfillmentText, prop.FulfilledYear)
	return &Story{
		ID:             fmt.Sprintf("prophecy-%d", prop.ID),
		Title:          fmt.Sprintf("Prophecy Fulfilled: %s", prop.Title),
		Tone:           ToneEpic,
		Kind:           "Prophecy",
		StartYear:      prop.SpokenYear,
		EndYear:        prop.FulfilledYear,
		Score:          9.2,
		RegionID:       prop.RegionID,
		Lat:            lat,
		Lon:            lon,
		CultureName:    prop.CultureName,
		Protagonists:   []string{prop.ProphetName},
		Prose:          prose,
		Beats:          []StoryBeat{{Year: prop.SpokenYear, RegionID: prop.RegionID, Lat: lat, Lon: lon, Text: prop.Text, Tags: []string{"prophecy"}}, {Year: prop.FulfilledYear, RegionID: prop.RegionID, Lat: lat, Lon: lon, Text: prop.FulfillmentText, Tags: []string{"prophecy", "triumph"}}},
		CauseEventID:   prop.SpokenEventID,
		EmotionalHooks: []string{"prophecy", "mythic"},
	}
}

// BuildStoryBundle compiles the complete exportable chronicle bundle (JSON/LLM-ready).
func (m *Civ) BuildStoryBundle(limit int) *StoryBundle {
	bundle := &StoryBundle{
		CurrentYear:   m.Geo.Calendar.GetYear(),
		MagicLevel:    m.MagicLevel.String(),
		Eras:          m.ComputeEras(),
		Stories:       m.ExtractStories("all", limit),
		Houses:        m.Houses,
		CreationMyths: m.CreationMyths,
		Ballads:       m.Ballads,
		Prophecies:    m.Prophecies,
		Ruins:         m.Ruins,
		Plagues:       m.Plagues,
		Festivals:     m.Festivals,
	}
	allPeople := m.Archive.SearchPeople(PersonQuery{})
	var heroes, villains []*PersonRecord
	for _, p := range allPeople {
		if p.Karma >= 0.65 && (p.Popularity >= 0.55 || p.NickName != "" || p.Archetype == "Champion" || p.Archetype == "Archmage") {
			heroes = append(heroes, p)
		} else if p.Karma <= 0.35 && (p.Archetype == "Tyrant" || p.Archetype == "Shadow-Lord" || p.Archetype == "Fallen Hero" || p.NickName != "") {
			villains = append(villains, p)
		}
	}
	sort.Slice(heroes, func(i, j int) bool { return heroes[i].Popularity > heroes[j].Popularity })
	sort.Slice(villains, func(i, j int) bool { return villains[i].Karma < villains[j].Karma })
	if len(heroes) > 10 {
		heroes = heroes[:10]
	}
	if len(villains) > 10 {
		villains = villains[:10]
	}
	bundle.Heroes = heroes
	bundle.Villains = villains
	return bundle
}

// ExportChronicleJSON serializes the world's eras, sagas, heroes, and villains as formatted JSON.
func (m *Civ) ExportChronicleJSON(limit int) ([]byte, error) {
	return json.MarshalIndent(m.BuildStoryBundle(limit), "", "  ")
}

// ExportChronicleMarkdown renders a human-readable Dwarf-Fortress-style chronicle book in Markdown.
func (m *Civ) ExportChronicleMarkdown(limit int) string {
	bundle := m.BuildStoryBundle(limit)
	var b strings.Builder
	fmt.Fprintf(&b, "# World Chronicle (Year %d · Magic: %s)\n\n", bundle.CurrentYear, bundle.MagicLevel)

	b.WriteString("## World Ages\n")
	for _, era := range bundle.Eras {
		fmt.Fprintf(&b, "- **%s** (Years %d–%d, %d events): %s\n", era.Name, era.StartYear, era.EndYear, era.EventCount, era.Summary)
	}
	if len(bundle.Houses) > 0 {
		b.WriteString("\n## Great Dynastic Houses\n")
		for i, h := range bundle.Houses {
			if i >= 10 {
				break
			}
			fmt.Fprintf(&b, "- **%s** (*\"%s\"*) — %s · Renown %.0f · %d living / %d total\n", h.Name, h.Motto, h.CultureName, h.Renown, h.LivingCount, h.TotalMembers)
		}
	}
	if len(bundle.CreationMyths) > 0 {
		b.WriteString("\n## Creation Myths\n")
		for i, cm := range bundle.CreationMyths {
			if i >= 6 {
				break
			}
			fmt.Fprintf(&b, "- **%s** (*%s*): %s\n", cm.Title, cm.CultureName, cm.Text)
		}
	}
	if len(bundle.Prophecies) > 0 {
		b.WriteString("\n## Prophecies\n")
		for _, prop := range bundle.Prophecies {
			status := "Unfulfilled"
			if prop.Fulfilled {
				status = fmt.Sprintf("Fulfilled Year %d", prop.FulfilledYear)
			}
			fmt.Fprintf(&b, "- **%s** (*%s*, spoken Year %d by %s): \"%s\"\n", prop.Title, status, prop.SpokenYear, prop.ProphetName, prop.Text)
		}
	}
	b.WriteString("\n## Great Sagas\n\n")
	for _, st := range bundle.Stories {
		fmt.Fprintf(&b, "### %s *(%s · %s · Years %d–%d)*\n\n%s\n\n", st.Title, st.Kind, st.Tone, st.StartYear, st.EndYear, st.Prose)
	}
	if len(bundle.Ballads) > 0 {
		b.WriteString("\n## Folk Ballads\n\n")
		for i, bal := range bundle.Ballads {
			if i >= 6 {
				break
			}
			fmt.Fprintf(&b, "### %s *(Year %d · %s · sung over %s)*\n\n", bal.Title, bal.Year, bal.BardName, bal.SungOver)
			for _, v := range bal.Verses {
				fmt.Fprintf(&b, "> %s\n", v)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func hasAnyTag(tags []string, targets ...string) bool {
	for _, t := range tags {
		for _, want := range targets {
			if t == want {
				return true
			}
		}
	}
	return false
}

func firstNameOr(list []string, fallback string) string {
	if len(list) > 0 && list[0] != "" {
		return list[0]
	}
	return fallback
}

func lowerFirst(s string) string {
	if len(s) == 0 {
		return s
	}
	for _, pref := range []string{"The ", "A ", "An ", "In ", "Holding ", "Despite ", "After ", "Before ", "Over ", "With ", "Driven ", "Scandal "} {
		if strings.HasPrefix(s, pref) {
			return strings.ToLower(s[:1]) + s[1:]
		}
	}
	return s
}
