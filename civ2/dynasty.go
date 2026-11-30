package civ2

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
)

// HouseHeraldry describes the visual coat of arms of a DynasticHouse, derived
// directly from its culture's natural dyes and local flora/fauna/fungi.
type HouseHeraldry struct {
	FieldHex     string `json:"field_hex"`
	SecondaryHex string `json:"secondary_hex"`
	AccentHex    string `json:"accent_hex"`
	Pattern      string `json:"pattern"` // "per_pale", "chevron", "fess", "quarter", "saltire"
	Charge       string `json:"charge"`  // "elk", "sword", "crown", "tree", "wave", "sun", "mushroom", "star"
	ChargeLabel  string `json:"charge_label"`
}

// DynasticHouse represents a renowned noble, merchant, or warrior bloodline.
type DynasticHouse struct {
	ID            int           `json:"id"`
	LastName      string        `json:"last_name"`
	Name          string        `json:"name"`
	Motto         string        `json:"motto"`
	Heraldry      HouseHeraldry `json:"heraldry"`
	FounderID     int           `json:"founder_id"`
	FounderName   string        `json:"founder_name"`
	FoundedYear   int64         `json:"founded_year"`
	CultureID     int           `json:"culture_id"`
	CultureName   string        `json:"culture_name"`
	SeatCityName  string        `json:"seat_city_name,omitempty"`
	RegionID      int           `json:"region_id"`
	Renown        float64       `json:"renown"`
	LivingCount   int           `json:"living_count"`
	TotalMembers  int           `json:"total_members"`
	Heirlooms     []string      `json:"heirlooms,omitempty"`
	NotableTitles []string      `json:"notable_titles,omitempty"`
}

// HouseFeud tracks a multi-generational blood feud between two DynasticHouses.
type HouseFeud struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	HouseAID     int    `json:"house_a_id"`
	HouseAName   string `json:"house_a_name"`
	HouseBID     int    `json:"house_b_id"`
	HouseBName   string `json:"house_b_name"`
	StartYear    int64  `json:"start_year"`
	EndYear      int64  `json:"end_year,omitempty"`
	Cause        string `json:"cause"`
	CauseEventID int    `json:"cause_event_id,omitempty"`
	RegionID     int    `json:"region_id"`
	Casualties   int    `json:"casualties"`
	Active       bool   `json:"active"`
	Resolution   string `json:"resolution,omitempty"`
}

// GenerateTribeClanName builds an evocative cultural/ecological clan name for a tribe
// instead of generic "T 29" identifiers.
func (m *Civ) GenerateTribeClanName(regionID int, c *Culture) string {
	rng := rand.New(rand.NewSource(m.Seed ^ int64(regionID*9973+len(m.Tribes.Objects)*313+19)))
	var totem string
	if m.Bio != nil {
		eco := m.Bio.GetRegionalEcology([]int{regionID})
		switch {
		case len(eco.Meats) > 0 && rng.Float64() < 0.45:
			totem = eco.Meats[0].Name
		case len(eco.Furs) > 0 && rng.Float64() < 0.45:
			totem = eco.Furs[0].Name
		case len(eco.EdibleFungi) > 0 && rng.Float64() < 0.35:
			totem = eco.EdibleFungi[0].Name
		case len(eco.Timbers) > 0:
			totem = eco.Timbers[0].Name
		case len(eco.Fruits) > 0:
			totem = eco.Fruits[0].Name
		}
	}
	if totem != "" {
		if b := m.PackBundle(); b != nil && b.Phrases != nil {
			if s, ok := b.Phrases.Render("clan.totem_format", map[string]string{"totem": totem}, m.buildTemplateTags(regionID, ""), rng); ok && s != "" {
				return s
			}
		}
		forms := []string{
			fmt.Sprintf("Clan of the %s", totem),
			fmt.Sprintf("The %s Kin", totem),
			fmt.Sprintf("The %s Walkers", totem),
			fmt.Sprintf("Sons of the %s", totem),
		}
		return forms[rng.Intn(len(forms))]
	}
	climate := m.ClassifyRegionClimate(regionID)
	prefixes := map[ClimateClass][]string{
		ClimateColdSubpolar:  {"Frost-Wind", "Glacier", "Snow-Owl", "Rime-Wolf"},
		ClimateHotArid:       {"Red-Dune", "Star-Dune", "Sun-Spear", "Ochre-Wind"},
		ClimateHotHumid:      {"Monsoon", "Emerald-Canopy", "River-Mist", "Rain-Fern"},
		ClimateMediterranean: {"Sun-Coast", "Olive-Ridge", "Azure-Tide", "Limestone"},
		ClimateContinental:   {"Steppe-Hawk", "Iron-Grass", "Thunder-Hoof", "Amber-Plain"},
		ClimateTemperate:     {"Oak-Heart", "Silver-Brook", "Green-Vale", "Moss-Stone"},
	}
	opts := prefixes[climate]
	if len(opts) == 0 {
		opts = []string{"Wild-Hearth", "Dawn-Trail"}
	}
	suffixes := []string{"Clan", "Tribe", "Kindred", "Horde", "Band"}
	return fmt.Sprintf("The %s %s", opts[rng.Intn(len(opts))], suffixes[rng.Intn(len(suffixes))])
}

// RenderCrestSVG renders a crisp heraldic shield SVG for this DynasticHouse.
func (h *DynasticHouse) RenderCrestSVG() string {
	if h == nil {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 140"></svg>`
	}
	f1 := h.Heraldry.FieldHex
	if f1 == "" {
		f1 = "#2b4c7e"
	}
	f2 := h.Heraldry.SecondaryHex
	if f2 == "" {
		f2 = "#9b2335"
	}
	acc := h.Heraldry.AccentHex
	if acc == "" {
		acc = "#e2c044"
	}

	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 140" width="120" height="140">`)
	b.WriteString(`<defs><clipPath id="shield"><path d="M 14 12 L 106 12 L 106 68 Q 106 112 60 130 Q 14 112 14 68 Z"/></clipPath></defs>`)
	b.WriteString(`<g clip-path="url(#shield)">`)
	fmt.Fprintf(&b, `<rect x="10" y="10" width="100" height="125" fill="%s"/>`, f1)

	switch h.Heraldry.Pattern {
	case "per_pale":
		fmt.Fprintf(&b, `<rect x="60" y="10" width="52" height="125" fill="%s"/>`, f2)
	case "fess":
		fmt.Fprintf(&b, `<rect x="10" y="50" width="100" height="28" fill="%s"/>`, f2)
	case "quarter":
		fmt.Fprintf(&b, `<rect x="60" y="10" width="52" height="58" fill="%s"/>`, f2)
		fmt.Fprintf(&b, `<rect x="10" y="68" width="50" height="66" fill="%s"/>`, f2)
	case "saltire":
		fmt.Fprintf(&b, `<line x1="12" y1="12" x2="108" y2="128" stroke="%s" stroke-width="18"/>`, f2)
		fmt.Fprintf(&b, `<line x1="108" y1="12" x2="12" y2="128" stroke="%s" stroke-width="18"/>`, f2)
	default: // chevron
		fmt.Fprintf(&b, `<polygon points="10,92 60,48 110,92 110,114 60,70 10,114" fill="%s"/>`, f2)
	}

	// Central heraldic charge silhouette.
	switch h.Heraldry.Charge {
	case "crown":
		fmt.Fprintf(&b, `<polygon points="34,76 38,46 50,60 60,40 70,60 82,46 86,76" fill="%s" stroke="#111827" stroke-width="2"/>`, acc)
	case "sword":
		fmt.Fprintf(&b, `<rect x="57" y="28" width="6" height="58" fill="%s" stroke="#111827" stroke-width="1.5"/>`, acc)
		fmt.Fprintf(&b, `<rect x="42" y="72" width="36" height="6" rx="2" fill="%s" stroke="#111827" stroke-width="1.5"/>`, acc)
		fmt.Fprintf(&b, `<circle cx="60" cy="96" r="5" fill="%s" stroke="#111827" stroke-width="1.5"/>`, acc)
	case "tree":
		fmt.Fprintf(&b, `<rect x="56" y="72" width="8" height="24" fill="%s"/>`, acc)
		fmt.Fprintf(&b, `<circle cx="60" cy="54" r="20" fill="%s" stroke="#111827" stroke-width="1.5"/>`, acc)
	case "mushroom":
		fmt.Fprintf(&b, `<rect x="54" y="66" width="12" height="26" rx="3" fill="#f8fafc" stroke="#111827" stroke-width="1.5"/>`)
		fmt.Fprintf(&b, `<path d="M 32 68 Q 60 28 88 68 Z" fill="%s" stroke="#111827" stroke-width="1.8"/>`, acc)
		b.WriteString(`<circle cx="50" cy="54" r="3.5" fill="#f8fafc"/><circle cx="70" cy="52" r="4" fill="#f8fafc"/><circle cx="60" cy="43" r="3" fill="#f8fafc"/>`)
	case "wave":
		fmt.Fprintf(&b, `<path d="M 24 68 Q 42 46 60 68 T 96 68 L 96 84 Q 78 64 60 84 T 24 84 Z" fill="%s" stroke="#111827" stroke-width="1.5"/>`, acc)
	case "sun":
		fmt.Fprintf(&b, `<circle cx="60" cy="64" r="16" fill="%s" stroke="#111827" stroke-width="1.5"/>`, acc)
		for deg := 0; deg < 360; deg += 45 {
			fmt.Fprintf(&b, `<line x1="60" y1="64" x2="60" y2="38" stroke="%s" stroke-width="3" transform="rotate(%d 60 64)"/>`, acc, deg)
		}
		fmt.Fprintf(&b, `<circle cx="60" cy="64" r="14" fill="%s"/>`, acc)
	case "star":
		fmt.Fprintf(&b, `<polygon points="60,30 67,52 90,52 71,66 78,88 60,74 42,88 49,66 30,52 53,52" fill="%s" stroke="#111827" stroke-width="1.5"/>`, acc)
	default: // elk / beast antlers
		fmt.Fprintf(&b, `<path d="M 48 84 L 60 66 L 72 84 M 60 66 L 60 54 M 60 54 L 40 36 M 48 44 L 46 30 M 60 54 L 80 36 M 72 44 L 74 30" fill="none" stroke="%s" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/>`, acc)
	}
	b.WriteString(`</g>`)
	// Outer metallic shield border.
	b.WriteString(`<path d="M 14 12 L 106 12 L 106 68 Q 106 112 60 130 Q 14 112 14 68 Z" fill="none" stroke="#e2e8f0" stroke-width="3.5"/>`)
	b.WriteString(`</svg>`)
	return b.String()
}

func (m *Civ) findHouseByLastName(lastName string) *DynasticHouse {
	if lastName == "" {
		return nil
	}
	for _, h := range m.Houses {
		if h.LastName == lastName {
			return h
		}
	}
	return nil
}

// tickDynasties maintains DynasticHouses for prominent surnames, updates House Renown,
// and triggers/resolves multi-generational House Blood Feuds.
func (m *Civ) tickDynasties() {
	// 1. Group living & archived people by LastName to discover prominent Houses.
	livingByLast := make(map[string][]*Person)
	for _, p := range m.People {
		if p.Dead() || p.LastName == "" {
			continue
		}
		livingByLast[p.LastName] = append(livingByLast[p.LastName], p)
	}

	// Count total archived members per surname.
	totalByLast := make(map[string]int)
	founderByLast := make(map[string]*PersonRecord)
	allRecs := m.Archive.SearchPeople(PersonQuery{})
	for _, rec := range allRecs {
		if rec.LastName == "" {
			continue
		}
		totalByLast[rec.LastName]++
		if existing, ok := founderByLast[rec.LastName]; !ok || rec.BirthYear < existing.BirthYear {
			founderByLast[rec.LastName] = rec
		}
	}

	// Found new Houses for notable surnames (rulers, legends, or lineages with >=3 members).
	for last, members := range livingByLast {
		if h := m.findHouseByLastName(last); h != nil {
			m.refreshHouseStats(h, members, totalByLast[last])
			continue
		}
		if len(m.Houses) >= 24 {
			continue
		}
		notable := totalByLast[last] >= 3
		var rep *Person
		for _, p := range members {
			if rep == nil || float64(p.Popularity) > float64(rep.Popularity) {
				rep = p
			}
			if p.Title != "" || len(p.Artifacts) > 0 || p.ArcaneTalent >= 0.6 {
				notable = true
			}
		}
		if !notable || rep == nil {
			continue
		}
		h := m.createDynasticHouse(last, rep, founderByLast[last], len(members), totalByLast[last])
		m.Houses = append(m.Houses, h)
	}

	// Keep houses sorted by Renown desc.
	sort.Slice(m.Houses, func(i, j int) bool {
		if m.Houses[i].Renown != m.Houses[j].Renown {
			return m.Houses[i].Renown > m.Houses[j].Renown
		}
		return m.Houses[i].ID < m.Houses[j].ID
	})

	// 2. Check for House Blood Feuds triggered by deep inter-house hatred/nemeses or rivalries!
	if len(m.HouseFeuds) < 8 && m.Rand.Float64() < 0.18 {
		for _, p := range m.People {
			if p.Dead() || p.LastName == "" || p.Opinions == nil {
				continue
			}
			hA := m.findHouseByLastName(p.LastName)
			if hA == nil {
				continue
			}
			nem := p.Opinions.GetNemesis()
			if nem == nil || nem.Dead() || nem.LastName == "" || nem.LastName == p.LastName {
				// Also check any living member of another House whom p strongly resents.
				for _, other := range m.People {
					if other == p || other.Dead() || other.LastName == "" || other.LastName == p.LastName {
						continue
					}
					if p.Opinions.GetOpinion(other) <= -0.35 && m.findHouseByLastName(other.LastName) != nil {
						nem = other
						break
					}
				}
			}
			if nem == nil || nem.Dead() || nem.LastName == "" || nem.LastName == p.LastName {
				continue
			}
			hB := m.findHouseByLastName(nem.LastName)
			if hB == nil || m.hasHouseFeud(hA.ID, hB.ID) {
				continue
			}
			feud := &HouseFeud{
				ID:         len(m.HouseFeuds) + 1,
				Name:       fmt.Sprintf("The Blood Feud of %s and %s", hA.Name, hB.Name),
				HouseAID:   hA.ID,
				HouseAName: hA.Name,
				HouseBID:   hB.ID,
				HouseBName: hB.Name,
				StartYear:  m.Geo.Calendar.GetYear(),
				Cause:      fmt.Sprintf("Bitter hatred between %s and %s", p.Name(), nem.Name()),
				RegionID:   p.Region,
				Active:     true,
			}
			ev := m.History.AddCausalEvent("feud",
				fmt.Sprintf("%s erupted! Sworn enmity between %s and %s divided both bloodlines for generations.",
					feud.Name, p.Name(), nem.Name()),
				p.Ref(), EventMeta{
					Participants: []ObjectReference{p.Ref(), nem.Ref()},
					RegionID:     p.Region,
					Tags:         []string{"feud", "dynasty", "tragic", "conflict"},
					DramaWeight:  7.8,
				})
			feud.CauseEventID = ev.EventID
			m.HouseFeuds = append(m.HouseFeuds, feud)
			break
		}
	}

	// 3. Advance active House Feuds (either escalating into a duel or ending in reconciliation!).
	for _, feud := range m.HouseFeuds {
		if !feud.Active || m.Geo.Calendar.GetYear()-feud.StartYear < 6 || m.Rand.Float64() > 0.14 {
			continue
		}
		hA := m.getHouseByID(feud.HouseAID)
		hB := m.getHouseByID(feud.HouseBID)
		if hA == nil || hB == nil {
			continue
		}
		mA := livingByLast[hA.LastName]
		mB := livingByLast[hB.LastName]
		if len(mA) == 0 || len(mB) == 0 {
			feud.Active = false
			feud.EndYear = m.Geo.Calendar.GetYear()
			feud.Resolution = "Ended when one bloodline withered away"
			continue
		}
		pA, pB := mA[0], mB[0]
		if m.Rand.Float64() < 0.45 {
			// Heartwarming Reconciliation!
			feud.Active = false
			feud.EndYear = m.Geo.Calendar.GetYear()
			feud.Resolution = fmt.Sprintf("Reconciled by %s and %s in Year %d", pA.Name(), pB.Name(), feud.EndYear)
			pA.Opinions.AddOpinion(pB, 0.65, nil)
			pB.Opinions.AddOpinion(pA, 0.65, nil)
			m.History.AddCausalEvent("feud",
				fmt.Sprintf("After %d years of bloodshed, %s and %s clasped hands over shared bread and ended %s!",
					feud.EndYear-feud.StartYear, pA.Name(), pB.Name(), feud.Name),
				pA.Ref(), EventMeta{
					Participants: []ObjectReference{pA.Ref(), pB.Ref()},
					RegionID:     pA.Region,
					CauseEventID: feud.CauseEventID,
					Tags:         []string{"feud", "dynasty", "peace", "triumphant"},
					DramaWeight:  8.4,
				})
		} else {
			// Tragic street duel escalates the feud!
			feud.Casualties++
			pB.Death = LifeEvent{Year: int(m.Geo.Calendar.GetYear()), Day: m.Geo.Calendar.GetDayOfYear(), Region: pB.Region}
			m.Archive.RecordDeath(pB, fmt.Sprintf("slain by %s during %s", pA.Name(), feud.Name))
			ev := m.History.AddCausalEvent("feud",
				fmt.Sprintf("%s claimed another victim: %s cut down %s in a bitter street duel.",
					feud.Name, pA.Name(), pB.Name()),
				pA.Ref(), EventMeta{
					Participants: []ObjectReference{pA.Ref(), pB.Ref()},
					RegionID:     pB.Region,
					CauseEventID: feud.CauseEventID,
					Tags:         []string{"feud", "dynasty", "duel", "tragic", "death"},
					DramaWeight:  8.2,
				})
			m.triggerBereavementVows(pB, pA.Ref(), pA.Name(), ev.EventID)
		}
	}
}

func (m *Civ) createDynasticHouse(last string, rep *Person, founder *PersonRecord, living, total int) *DynasticHouse {
	rng := rand.New(rand.NewSource(m.Seed ^ int64(rep.ID*4219+len(last)*97)))
	cult := rep.Culture
	cultName := "Old Realm"
	cultID := -1
	fieldHex, secHex, accHex := "#2b4c7e", "#9b2335", "#e2c044"
	climate := m.ClassifyRegionClimate(rep.Region)
	if cult != nil {
		cultName = cult.Name
		cultID = cult.ID
		if cult.Attire != nil {
			fieldHex = cult.Attire.PrimaryDye.Hex
			secHex = cult.Attire.AccentDye.Hex
			accHex = cult.Attire.NobleDye.Hex
		}
	}

	patterns := []string{"per_pale", "chevron", "fess", "quarter", "saltire"}
	charge, chargeLabel := "crown", "Golden Crown"
	switch {
	case rep.ArcaneTalent >= 0.45 && m.MagicLevel != MagicNone:
		charge, chargeLabel = "star", "Ley Star"
	case climate == ClimateColdSubpolar:
		charge, chargeLabel = "elk", "Frost Elk"
	case climate == ClimateHotArid || climate == ClimateMediterranean:
		charge, chargeLabel = "sun", "Blazing Sun"
	case cult != nil && cult.Type == CultureTypeNaval:
		charge, chargeLabel = "wave", "Cresting Wave"
	case cult != nil && cult.HasTradition("mycelium_weavers"):
		charge, chargeLabel = "mushroom", "Forest Cap"
	case rep.Education == "Martial" || rep.Title != "":
		charge, chargeLabel = "sword", "Oathblade"
	default:
		charge, chargeLabel = "tree", "Ancient Tree"
	}

	motto := ""
	if b := m.PackBundle(); b != nil && b.Phrases != nil {
		motto, _ = b.Phrases.Render("house.motto", m.buildTemplateVars(rep, nil, rep.City, rep.Region), m.buildTemplateTags(rep.Region, ""), rng)
	}
	if motto == "" {
		mottos := []string{
			"In Frost, Unbroken", "By Silk and Silver", "Roots Deeper Than Stone",
			"From Ash, We Rise", "Stars Above the Storm", "Quiet Hands, Sharp Thorns",
			"Honor Outlasts Gold", "We Remember Every Debt", "Through Tempest to Harbor",
			"Light in the Deep Woods", "Blood Keeps Its Oath", "The Hearth Never Dies",
		}
		motto = mottos[rng.Intn(len(mottos))]
	}
	founderID, founderName, foundedYear := rep.ID, rep.Name(), m.Geo.Calendar.GetYear()
	if founder != nil {
		founderID = founder.ID
		founderName = founder.FullName
		if founder.BirthYear > 0 {
			foundedYear = int64(founder.BirthYear) + 20
		}
	}
	seat := ""
	if rep.City != nil {
		seat = rep.City.Name
	}

	h := &DynasticHouse{
		ID:       len(m.Houses) + 1,
		LastName: last,
		Name:     "House " + last,
		Motto:    motto,
		Heraldry: HouseHeraldry{
			FieldHex:     fieldHex,
			SecondaryHex: secHex,
			AccentHex:    accHex,
			Pattern:      patterns[rng.Intn(len(patterns))],
			Charge:       charge,
			ChargeLabel:  chargeLabel,
		},
		FounderID:    founderID,
		FounderName:  founderName,
		FoundedYear:  foundedYear,
		CultureID:    cultID,
		CultureName:  cultName,
		SeatCityName: seat,
		RegionID:     rep.Region,
		LivingCount:  living,
		TotalMembers: total,
		Renown:       float64(total*8) + float64(rep.Popularity)*25.0,
	}
	return h
}

func (m *Civ) refreshHouseStats(h *DynasticHouse, living []*Person, total int) {
	h.LivingCount = len(living)
	h.TotalMembers = total
	renown := float64(total * 6)
	var heirlooms []string
	var titles []string
	seenH := map[string]bool{}
	seenT := map[string]bool{}
	for _, p := range living {
		renown += float64(p.Popularity)*15.0 + float64(len(p.Artifacts))*12.0
		if p.Title != "" && !seenT[p.Title] {
			seenT[p.Title] = true
			titles = append(titles, p.Title)
			renown += 10
		}
		for _, a := range p.Artifacts {
			if a != nil && !seenH[a.Name] {
				seenH[a.Name] = true
				heirlooms = append(heirlooms, a.Name)
			}
		}
		if h.SeatCityName == "" && p.City != nil {
			h.SeatCityName = p.City.Name
		}
	}
	h.Renown = renown
	h.Heirlooms = heirlooms
	h.NotableTitles = titles
}

func (m *Civ) hasHouseFeud(aID, bID int) bool {
	for _, f := range m.HouseFeuds {
		if (f.HouseAID == aID && f.HouseBID == bID) || (f.HouseAID == bID && f.HouseBID == aID) {
			return true
		}
	}
	return false
}

func (m *Civ) getHouseByID(id int) *DynasticHouse {
	for _, h := range m.Houses {
		if h.ID == id {
			return h
		}
	}
	return nil
}
