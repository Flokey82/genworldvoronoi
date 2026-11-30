package civ2

import (
	"fmt"
	"math"
	"strings"

	"github.com/Flokey82/genworldvoronoi/geo"
)

// The 6 Arcane Schools tied to geography, climate, ecology, and ley intensity.
const (
	ArcaneNone      = ""
	ArcaneGeomancy  = "Geomancy"  // Highlands/volcanoes: quake wards, living basalt
	ArcaneTempest   = "Tempest"   // Naval/ocean currents: storm-calling, safe voyages
	ArcaneSolar     = "Solar"     // Arid/high-sunlight: drought-breaking, radiant healing
	ArcaneRunecraft = "Runecraft" // Mining/forging: spell-forged blades & woven wards
	ArcaneVitalism  = "Vitalism"  // Forests/fungi/rivers: harvest blessings, fungal alchemy
	ArcaneShadow    = "Shadow"    // Forbidden/cursed: blood pacts, siege sorcery, dark lords
)

// ArcaneOrder represents an organized mage tower, coven, or academy anchored on a Ley Nexus.
type ArcaneOrder struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	School       string  `json:"school"`
	RegionID     int     `json:"region_id"`
	FoundedYear  int64   `json:"founded_year"`
	ArchmageID   int     `json:"archmage_id,omitempty"`
	ArchmageName string  `json:"archmage_name,omitempty"`
	CultureID    int     `json:"culture_id,omitempty"`
	CultureName  string  `json:"culture_name,omitempty"`
	LeyStrength  float64 `json:"ley_strength"`
	Active       bool    `json:"active"`
}

func (ao *ArcaneOrder) Ref() ObjectReference {
	return ObjectReference{ID: ao.ID, Type: ObjectTypeArcaneOrder}
}

// MythicThreat represents a rare legendary beast or calamity awakening from tectonic
// volcanoes, abyssal trenches, glaciers, or ruptured ley nexuses.
type MythicThreat struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind"` // "Volcanic Wyrm", "Abyssal Kraken", "Glacier Titan", "Mycelial Blight-Sovereign"
	RegionID     int     `json:"region_id"`
	AwakenedYear int64   `json:"awakened_year"`
	SlainYear    int64   `json:"slain_year,omitempty"`
	SlayerID     int     `json:"slayer_id,omitempty"`
	SlayerName   string  `json:"slayer_name,omitempty"`
	Power        float64 `json:"power"`
	Victims      int     `json:"victims"`
	Active       bool    `json:"active"`
	CauseEventID int     `json:"cause_event_id,omitempty"`
}

func (mt *MythicThreat) Ref() ObjectReference {
	return ObjectReference{ID: mt.ID, Type: ObjectTypeBeast}
}

// initMagicWorld initializes ley-aligned cultural arcane schools and starting arcane orders
// when MagicLevel > MagicNone.
func (m *Civ) initMagicWorld() {
	if m.MagicLevel == MagicNone {
		return
	}
	for _, c := range m.Cultures.Objects {
		m.assignCultureArcaneSchool(c)
	}
	// Seed 1-3 Ley Nexus Arcane Orders depending on magic intensity.
	nexuses := m.GetLeyNexuses(0.68, 6)
	maxInitial := 1
	if m.MagicLevel == MagicMythic {
		maxInitial = 3
	}
	for _, r := range nexuses {
		if len(m.ArcaneOrders) >= maxInitial {
			break
		}
		m.foundArcaneOrderAt(r, nil)
	}
}

func (m *Civ) assignCultureArcaneSchool(c *Culture) {
	if c == nil || m.MagicLevel == MagicNone || c.ArcaneSchool != "" {
		return
	}
	ley := 0.0
	if c.ID >= 0 && c.ID < len(m.LeyIntensity) {
		ley = m.LeyIntensity[c.ID]
	}
	threshold := 0.42
	if m.MagicLevel == MagicMythic {
		threshold = 0.25
	}
	if ley < threshold && !c.HasSkill(SkillArcaneLore) {
		return
	}
	climate := m.ClassifyRegionClimate(c.ID)
	switch {
	case m.RegionIsVolcano[c.ID] || m.RegionIsMountain[c.ID]:
		c.ArcaneSchool = ArcaneGeomancy
	case c.Type == CultureTypeNaval || m.RegCellTypes.Values[c.ID] == geo.CellTypeCoastalLand:
		c.ArcaneSchool = ArcaneTempest
	case climate == ClimateHotArid:
		c.ArcaneSchool = ArcaneSolar
	case m.hasResourceAny(c.ID, geo.ResourceTypeMetal) || m.hasResourceAny(c.ID, geo.ResourceTypeGem):
		c.ArcaneSchool = ArcaneRunecraft
	case climate == ClimateHotHumid || climate == ClimateTemperate:
		c.ArcaneSchool = ArcaneVitalism
	default:
		c.ArcaneSchool = ArcaneRunecraft
	}
}

func (m *Civ) foundArcaneOrderAt(r int, founder *Person) *ArcaneOrder {
	if r < 0 || r >= m.SphereMesh.NumRegions {
		return nil
	}
	for _, existing := range m.ArcaneOrders {
		if existing.RegionID == r {
			return existing
		}
	}
	cult := m.Cultures.GetAt(r)
	school := ArcaneGeomancy
	cultID := -1
	cultName := "Ancient"
	if cult != nil {
		m.assignCultureArcaneSchool(cult)
		if cult.ArcaneSchool != "" {
			school = cult.ArcaneSchool
		}
		cultID = cult.ID
		cultName = cult.Name
	}
	if founder != nil && founder.ArcaneSchool != "" {
		school = founder.ArcaneSchool
	}
	titles := map[string][]string{
		ArcaneGeomancy:  {"Citadel of Living Basalt", "Circle of the Deep Earth"},
		ArcaneTempest:   {"Spire of the Gale-Callers", "Order of the Silver Tide"},
		ArcaneSolar:     {"Sanctum of the Unsetting Sun", "Radiant Astrolabe College"},
		ArcaneRunecraft: {"Forge of the First Rune", "Conclave of Runesmiths"},
		ArcaneVitalism:  {"Grove of the Luminous Spore", "Circle of Verdant Balm"},
		ArcaneShadow:    {"Obsidian Cabal of the Veil", "Ashen Covenant"},
	}
	opts := titles[school]
	if len(opts) == 0 {
		opts = []string{"Order of the Ley"}
	}
	name := fmt.Sprintf("The %s", opts[m.Rand.Intn(len(opts))])
	if cult != nil {
		name = fmt.Sprintf("The %s %s", cult.Name, opts[m.Rand.Intn(len(opts))])
	}
	ley := 0.5
	if r < len(m.LeyIntensity) {
		ley = m.LeyIntensity[r]
	}
	order := &ArcaneOrder{
		ID:          len(m.ArcaneOrders) + 1,
		Name:        name,
		School:      school,
		RegionID:    r,
		FoundedYear: m.Geo.Calendar.GetYear(),
		CultureID:   cultID,
		CultureName: cultName,
		LeyStrength: ley,
		Active:      true,
	}
	parts := []ObjectReference{order.Ref()}
	if founder != nil {
		order.ArchmageID = founder.ID
		order.ArchmageName = founder.Name()
		founder.Title = "Archmage"
		parts = append(parts, founder.Ref())
	}
	if cult != nil {
		parts = append(parts, cult.Ref())
		cult.Prestige += 8
	}
	m.ArcaneOrders = append(m.ArcaneOrders, order)
	m.History.AddCausalEvent(HistoryEventMagic,
		fmt.Sprintf("%s (%s) was established atop a tectonic ley nexus.", order.Name, order.School),
		order.Ref(), EventMeta{
			Participants: parts,
			RegionID:     r,
			Tags:         []string{"magic", "arcane_order"},
			DramaWeight:  5.0,
		})
	return order
}

// awakenPersonArcaneTalent evaluates whether a person manifests Ley-Touched talent
// from genetics/parentage and local ley intensity.
func (m *Civ) awakenPersonArcaneTalent(p *Person) {
	if p == nil || m.MagicLevel == MagicNone || p.ArcaneTalent > 0 {
		return
	}
	ley := 0.0
	if p.Region >= 0 && p.Region < len(m.LeyIntensity) {
		ley = m.LeyIntensity[p.Region]
	}
	baseChance := 0.025 + ley*0.05
	if m.MagicLevel == MagicMythic {
		baseChance *= 2.2
	}
	// Heritable arcane bloodline bonus!
	var parentTalent float64
	if p.Father != nil && p.Father.ArcaneTalent > parentTalent {
		parentTalent = p.Father.ArcaneTalent
	}
	if p.Mother != nil && p.Mother.ArcaneTalent > parentTalent {
		parentTalent = p.Mother.ArcaneTalent
	}
	if parentTalent > 0.3 {
		baseChance += 0.30
	}
	if m.Rand.Float64() > baseChance {
		return
	}
	p.ArcaneTalent = math.Min(1.0, 0.35+ley*0.35+parentTalent*0.25+m.Rand.Float64()*0.25)
	if p.Culture != nil && p.Culture.ArcaneSchool != "" {
		p.ArcaneSchool = p.Culture.ArcaneSchool
	} else {
		schools := []string{ArcaneGeomancy, ArcaneTempest, ArcaneSolar, ArcaneRunecraft, ArcaneVitalism}
		p.ArcaneSchool = schools[m.Rand.Intn(len(schools))]
	}
	// Low karma mages can be tempted into Shadow sorcery!
	if float64(p.Karma) < 0.32 && m.Rand.Float64() < 0.55 {
		p.ArcaneSchool = ArcaneShadow
	}
}

// tickMagic advances arcane orders, mythic beasts, hero hunts, and rare ley cataclysms.
func (m *Civ) tickMagic() {
	if m.MagicLevel == MagicNone {
		return
	}

	// 1. Ensure ley-aligned cultures adopt arcane schools & awaken talent in notable people.
	for _, c := range m.Cultures.Objects {
		m.assignCultureArcaneSchool(c)
	}
	for _, p := range m.People {
		if p.Dead() {
			continue
		}
		if p.ArcaneTalent == 0 && p.Age >= 14 && p.Age <= 30 && m.Rand.Float64() < 0.04 {
			m.awakenPersonArcaneTalent(p)
		}
		// High-talent mage can found a new Arcane Order if none exists near them.
		if p.ArcaneTalent >= 0.72 && p.Title == "" && len(m.ArcaneOrders) < 8 && m.Rand.Float64() < 0.03 {
			m.foundArcaneOrderAt(p.Region, p)
		}
	}

	// 2. Possibly awaken a rare Mythic Beast / Calamity.
	activeBeasts := 0
	for _, b := range m.MythicThreats {
		if b.Active {
			activeBeasts++
		}
	}
	spawnChance := 0.014
	maxActive := 1
	if m.MagicLevel == MagicMythic {
		spawnChance = 0.032
		maxActive = 2
	}
	if activeBeasts < maxActive && len(m.MythicThreats) < 8 && m.Rand.Float64() < spawnChance {
		m.spawnMythicThreat()
	}

	// 3. Tick active Mythic Threats: raid nearby settlements or face heroic Champions!
	for _, beast := range m.MythicThreats {
		if !beast.Active {
			continue
		}
		m.tickMythicThreat(beast)
	}

	// 4. Rare Arcane Cataclysm if a Shadow Archmage exists with very low karma.
	if m.Rand.Float64() < 0.006 {
		for _, p := range m.People {
			if !p.Dead() && p.ArcaneTalent >= 0.75 && p.ArcaneSchool == ArcaneShadow && float64(p.Karma) < 0.25 {
				m.triggerArcaneCataclysm(p)
				break
			}
		}
	}
}

func (m *Civ) spawnMythicThreat() {
	if len(m.Cities.Objects) == 0 {
		return
	}
	targetCity := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
	r := targetCity.ID
	climate := m.ClassifyRegionClimate(r)

	var kind string
	var prefixes, suffixes []string
	switch {
	case m.RegionIsVolcano[r] || climate == ClimateHotArid:
		kind = "Volcanic Wyrm"
		prefixes = []string{"Ignis", "Cinder", "Ash", "Pyro", "Basalt", "Searing"}
		suffixes = []string{"vael", "drake", "maw", "scourge", "fang", "wyrm"}
	case m.RegCellTypes.Values[r] == geo.CellTypeCoastalLand:
		kind = "Abyssal Kraken"
		prefixes = []string{"Thalass", "Deep", "Mael", "Tide", "Abyss", "Sunken"}
		suffixes = []string{"gor", "rend", "coil", "bane", "krak", "dread"}
	case climate == ClimateColdSubpolar:
		kind = "Glacier Titan"
		prefixes = []string{"Rime", "Frost", "Hoar", "Glac", "Winter", "Boreal"}
		suffixes = []string{"grim", "born", "crag", "fist", "troll", "colossus"}
	default:
		kind = "Mycelial Blight-Sovereign"
		prefixes = []string{"Spore", "Rot", "Gloom", "Mire", "Thorn", "Shadow"}
		suffixes = []string{"vein", "crown", "stalker", "blight", "maw", "shroud"}
	}
	name := prefixes[m.Rand.Intn(len(prefixes))] + "-" + strings.Title(suffixes[m.Rand.Intn(len(suffixes))])
	power := 40.0 + m.Rand.Float64()*45.0
	if m.MagicLevel == MagicMythic {
		power += 15.0
	}

	mt := &MythicThreat{
		ID:           len(m.MythicThreats) + 1,
		Name:         name,
		Kind:         kind,
		RegionID:     r,
		AwakenedYear: m.Geo.Calendar.GetYear(),
		Power:        power,
		Active:       true,
	}
	ev := m.History.AddCausalEvent(HistoryEventMythic,
		fmt.Sprintf("The %s %s awakened near %s, casting a pall of terror across the realm.", mt.Kind, mt.Name, targetCity.Name),
		mt.Ref(), EventMeta{
			Participants: []ObjectReference{mt.Ref(), targetCity.Ref()},
			RegionID:     r,
			Tags:         []string{"mythic", "monster", "tragic", "magic"},
			DramaWeight:  8.0,
		})
	mt.CauseEventID = ev.EventID
	m.MythicThreats = append(m.MythicThreats, mt)
}

func (m *Civ) tickMythicThreat(beast *MythicThreat) {
	// Find closest living city to the beast.
	var target *City
	bestDist := math.MaxFloat64
	for _, c := range m.Cities.Objects {
		if c.Population <= 0 {
			continue
		}
		d := m.GetDistance(beast.RegionID, c.ID)
		if d < bestDist {
			bestDist = d
			target = c
		}
	}
	if target == nil {
		return
	}

	// 45% chance per year a brave Champion or Archmage confronts the beast!
	if m.Rand.Float64() < 0.45 {
		champ := m.pickBeastHunter(target)
		if champ != nil {
			m.resolveBeastHunt(beast, champ, target)
			return
		}
	}

	// Otherwise, the beast raids the nearby city.
	if m.Rand.Float64() < 0.60 {
		loss := max(25, int(float64(target.Population)*0.06))
		if loss > target.Population/3 {
			loss = target.Population / 3
		}
		target.Population -= loss
		beast.Victims += loss
		target.Satisfaction.Add(-0.12)
		m.History.AddCausalEvent(HistoryEventMythic,
			fmt.Sprintf("The %s %s ravaged the outskirts of %s, claiming %d lives.", beast.Kind, beast.Name, target.Name, loss),
			beast.Ref(), EventMeta{
				Participants: []ObjectReference{beast.Ref(), target.Ref()},
				RegionID:     target.ID,
				CauseEventID: beast.CauseEventID,
				Tags:         []string{"mythic", "raid", "tragic"},
				DramaWeight:  6.5,
			})
	}
}

func (m *Civ) pickBeastHunter(near *City) *Person {
	var best *Person
	bestScore := -1.0
	for _, p := range m.People {
		if p.Dead() || p.Age < 18 || p.Age > 62 {
			continue
		}
		score := float64(p.Popularity)*0.4 + p.ArcaneTalent*0.8 + float64(p.Karma)*0.3
		if p.City != nil && p.City.ID == near.ID {
			score += 0.9
		}
		if p.Title != "" {
			score += 0.3
		}
		score += m.Rand.Float64() * 0.5
		if score > bestScore {
			bestScore = score
			best = p
		}
	}
	return best
}

func (m *Civ) resolveBeastHunt(beast *MythicThreat, champ *Person, city *City) {
	champPower := 30.0 + float64(champ.Popularity)*25.0 + champ.ArcaneTalent*45.0 + float64(len(champ.Artifacts))*12.0 + m.Rand.Float64()*35.0
	if champPower >= beast.Power {
		// Heroic Triumph!
		beast.Active = false
		beast.SlainYear = m.Geo.Calendar.GetYear()
		beast.SlayerID = champ.ID
		beast.SlayerName = champ.Name()
		champ.Popularity.Add(0.35)
		champ.Karma.Add(0.25)
		champ.NickName = "Wyrm-Slayer"
		if strings.Contains(beast.Kind, "Kraken") {
			champ.NickName = "Tide-Breaker"
		} else if strings.Contains(beast.Kind, "Titan") {
			champ.NickName = "Frost-Bane"
		} else if strings.Contains(beast.Kind, "Blight") {
			champ.NickName = "Blight-Cleanser"
		}

		ev := m.History.AddCausalEvent(HistoryEventMythic,
			fmt.Sprintf("%s confronted and slew the %s %s outside %s, saving the realm and earning the name %s!",
				champ.Name(), beast.Kind, beast.Name, city.Name, champ.NickName),
			champ.Ref(), EventMeta{
				Participants: []ObjectReference{champ.Ref(), beast.Ref(), city.Ref()},
				RegionID:     city.ID,
				CauseEventID: beast.CauseEventID,
				Tags:         []string{"mythic", "heroic", "triumphant", "slaying"},
				DramaWeight:  9.5,
			})

		// Carve the slaying into the local culture's vernacular architecture!
		if city.Culture != nil {
			city.Culture.Prestige += 20
			if city.Culture.Architecture != nil {
				city.Culture.Architecture.AddHistoryMotif("the slaying of " + beast.Name)
			}
		}

		// Forge a trophy artifact from the beast!
		art := m.createLegendaryArtifact(champ, ArtifactKindSword, fmt.Sprintf("%s-Bane", beast.Name),
			"forged from the bones and scales of "+beast.Name, ev.EventID,
			fmt.Sprintf("the slaying of %s by %s", beast.Name, champ.Name()), champ.ArcaneSchool)
		if art != nil {
			champ.Artifacts = append(champ.Artifacts, art)
		}
	} else {
		// Heartbreaking Heroic Sacrifice / Martyrdom!
		beast.Power = math.Max(20.0, beast.Power-15.0) // Wounded the beast for the next hero!
		beast.Victims++
		champ.Death = LifeEvent{
			Year:   int(m.Geo.Calendar.GetYear()),
			Day:    m.Geo.Calendar.GetDayOfYear(),
			Region: city.ID,
		}
		ev := m.History.AddCausalEvent(HistoryEventMythic,
			fmt.Sprintf("%s stood alone against the %s %s to shield %s, wounding the monster before falling in a blaze of tragic sacrifice.",
				champ.Name(), beast.Kind, beast.Name, city.Name),
			champ.Ref(), EventMeta{
				Participants: []ObjectReference{champ.Ref(), beast.Ref(), city.Ref()},
				RegionID:     city.ID,
				CauseEventID: beast.CauseEventID,
				Tags:         []string{"mythic", "sacrifice", "tragic", "death"},
				DramaWeight:  9.0,
			})
		m.Archive.RecordDeath(champ, fmt.Sprintf("slain by the %s %s", beast.Kind, beast.Name))
		// Spawn a Vow of Vengeance in any surviving child or spouse (hooked into Phase 3 drama!).
		m.triggerBereavementVows(champ, beast.Ref(), beast.Name, ev.EventID)
	}
}

func (m *Civ) triggerArcaneCataclysm(mage *Person) {
	cityName := "the frontier"
	var cityRef ObjectReference
	if mage.City != nil {
		cityName = mage.City.Name
		cityRef = mage.City.Ref()
		loss := max(40, mage.City.Population/8)
		mage.City.Population = max(50, mage.City.Population-loss)
		mage.City.Satisfaction.Add(-0.25)
	}
	if mage.Region >= 0 && mage.Region < len(m.SoilExhaustion) {
		m.SoilExhaustion[mage.Region] = math.Min(1.0, m.SoilExhaustion[mage.Region]+0.5)
	}
	mage.NickName = "the Ley-Breaker"
	mage.Karma.Add(-0.35)
	parts := []ObjectReference{mage.Ref()}
	if mage.City != nil {
		parts = append(parts, cityRef)
	}
	m.History.AddCausalEvent(HistoryEventMagic,
		fmt.Sprintf("Consumed by Shadow hubris, %s ruptured a tectonic ley vein near %s, unleashing a violet Shattering that scarred the soil for generations.",
			mage.Name(), cityName),
		mage.Ref(), EventMeta{
			Participants: parts,
			RegionID:     mage.Region,
			Tags:         []string{"magic", "cataclysm", "tragic", "villain"},
			DramaWeight:  9.0,
		})
}
