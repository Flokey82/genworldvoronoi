package civ2

import (
	"fmt"
	"strings"

	"github.com/Flokey82/genetics/geneticshuman"
)

// tickDrama advances Dwarf-Fortress-style personal stories each year:
// - Fey Mood Masterworks (engraved with real world history, crafted from local materials/dyes)
// - Diplomatic Feasts & Poisoned Banquets (using real regional dishes, drinks, and bio poisons!)
// - Star-Crossed Forbidden Romances across rival cities
// - Progression & resolution of Vows (Vengeance, Reclaim Heirloom, Break Curse, Forbidden Love)
// - Dynamic Archetype & Epithet updates for notable people
func (m *Civ) tickDrama() {
	if len(m.People) == 0 {
		return
	}

	// 1. Update emergent archetypes for living notable people & sync Archive snapshots.
	for _, p := range m.People {
		if p.Dead() {
			continue
		}
		m.updatePersonArchetype(p)
	}

	// 2. Dwarf-Fortress Fey Mood Masterwork (~12% per year across the world, boosted by Golden Ages).
	if m.Rand.Float64() < 0.14 && len(m.Artifacts) < 40 {
		m.triggerFeyMoodMasterwork()
	}

	// 3. Diplomatic Feasts & Poisoned Banquets (~14% per year).
	if m.Rand.Float64() < 0.15 && len(m.Cities.Objects) >= 2 {
		m.triggerCulturalFeastOrPoisoning()
	}

	// 4. Star-Crossed Forbidden Romances (~8% per year).
	if m.Rand.Float64() < 0.08 && len(m.Cities.Objects) >= 2 {
		m.triggerForbiddenRomance()
	}

	// 5. Progress & resolve active Vows!
	m.tickActiveVows()
}

func (m *Civ) updatePersonArchetype(p *Person) {
	switch {
	case p.ArcaneTalent >= 0.72 && p.ArcaneSchool == ArcaneShadow && float64(p.Karma) < 0.35:
		p.Archetype = "Shadow-Lord"
	case p.ArcaneTalent >= 0.65:
		p.Archetype = "Archmage"
	case float64(p.Karma) < 0.25 && (p.Traits.HasTrait(geneticshuman.TraitCruel) || p.Traits.HasTrait(geneticshuman.TraitDeceptive)):
		p.Archetype = "Tyrant"
	case float64(p.Karma) > 0.72 && float64(p.Popularity) > 0.65:
		p.Archetype = "Champion"
	case p.Gold > 400:
		p.Archetype = "Merchant Prince"
	case len(p.Artifacts) >= 2:
		p.Archetype = "Master Artisan"
	default:
		for _, v := range p.Vows {
			if !v.Fulfilled && !v.Failed {
				if v.Kind == VowVengeance {
					p.Archetype = "Avenger"
					break
				}
				if v.Kind == VowForbiddenLove {
					p.Archetype = "Star-Crossed Lover"
					break
				}
			}
		}
	}
}

func (m *Civ) triggerFeyMoodMasterwork() {
	// Pick an adult artisan/noble/mage; favor people in Golden Age cultures.
	var cand *Person
	for attempt := 0; attempt < 12; attempt++ {
		p := m.People[m.Rand.Intn(len(m.People))]
		if p.Dead() || p.Age < 18 || p.Age > 68 {
			continue
		}
		cand = p
		if p.Culture != nil && p.Culture.GoldenAgeYears > 0 {
			break
		}
	}
	if cand == nil {
		return
	}

	// Pick a real past historical event (excluding other masterworks) to engrave!
	var engraveID int
	var engraveText string
	if len(m.History.Events) > 0 {
		for tries := 0; tries < 14; tries++ {
			ev := m.History.Events[m.Rand.Intn(len(m.History.Events))]
			if ev.Type == "masterwork" {
				continue
			}
			if ev.DramaWeight >= 4.0 || ev.Type == "war" || ev.Type == "battle" || ev.Type == HistoryEventWonder || ev.Type == HistoryEventMythic {
				engraveID = ev.EventID
				engraveText = ev.Msg
				break
			}
		}
	}
	if engraveText == "" {
		engraveText = fmt.Sprintf("the ancient founding of the %s people", func() string {
			if cand.Culture != nil {
				return cand.Culture.Name
			}
			return "realm"
		}())
	}

	// Choose artifact kind & local material grounded in the culture's actual attire/ecology!
	kinds := []ArtifactKind{ArtifactKindSword, ArtifactKindCrown, ArtifactKindCloak, ArtifactKindTapestry, ArtifactKindChalice, ArtifactKindRing}
	if cand.ArcaneTalent >= 0.4 && m.MagicLevel != MagicNone {
		kinds = append(kinds, ArtifactKindGrimoire, ArtifactKindStaff)
	}
	kind := kinds[m.Rand.Intn(len(kinds))]

	material := "inlaid steel and gold"
	if cand.Culture != nil && cand.Culture.Attire != nil && (kind == ArtifactKindCloak || kind == ArtifactKindTapestry) {
		material = fmt.Sprintf("%s-dyed %s", strings.ToLower(cand.Culture.Attire.NobleDye.Name), cand.Culture.Attire.LuxuryMaterial)
	} else if cand.Culture != nil && cand.Culture.Architecture != nil && cand.Culture.Architecture.LocalTimber != "" && kind == ArtifactKindStaff {
		material = "ley-carved " + strings.ToLower(cand.Culture.Architecture.LocalTimber)
	}

	prefixes := []string{"Dawn", "Star", "Ashen", "Sovereign", "Weeping", "Gilded", "Oath", "Frost", "Saffron", "Twilight"}
	suffixes := map[ArtifactKind][]string{
		ArtifactKindSword:    {"Edge", "Fang", "Reckoning", "Oathblade"},
		ArtifactKindCrown:    {"Diadem", "Circlet", "Sovereignty", "Laurel"},
		ArtifactKindCloak:    {"Mantle", "Shroud", "Aegis", "Banner"},
		ArtifactKindTapestry: {"Chronicle", "Weave", "Elegy", "Loom"},
		ArtifactKindChalice:  {"Goblet", "Cup", "Vessel", "Graal"},
		ArtifactKindRing:     {"Signet", "Band", "Seal", "Loop"},
		ArtifactKindGrimoire: {"Codex", "Tome", "Compendium", "Grimoire"},
		ArtifactKindStaff:    {"Spire", "Crook", "Scepter", "Rod"},
	}
	sOpts := suffixes[kind]
	if len(sOpts) == 0 {
		sOpts = []string{"Relic"}
	}
	pref := prefixes[m.Rand.Intn(len(prefixes))]
	suff := sOpts[m.Rand.Intn(len(sOpts))]
	if strings.HasPrefix(strings.ToLower(suff), strings.ToLower(pref)) {
		suff = sOpts[(m.Rand.Intn(len(sOpts)-1)+1)%len(sOpts)]
	}
	artName := fmt.Sprintf("%s-%s", pref, suff)

	school := ""
	if m.MagicLevel != MagicNone && (cand.ArcaneTalent >= 0.4 || (cand.Culture != nil && cand.Culture.ArcaneSchool != "")) {
		if cand.ArcaneSchool != "" {
			school = cand.ArcaneSchool
		} else if cand.Culture != nil {
			school = cand.Culture.ArcaneSchool
		}
	}

	art := m.createLegendaryArtifact(cand, kind, artName, material, engraveID, engraveText, school)
	cand.Artifacts = append(cand.Artifacts, art)
	cand.Popularity.Add(0.20)
	cand.Archetype = "Master Artisan"
	if cand.NickName == "" {
		cand.NickName = "the Inspired"
	}
	if cand.Culture != nil {
		cand.Culture.Prestige += 8
	}

	// Rare dark curse if Shadow magic or cruel maker!
	curseNote := ""
	if (school == ArcaneShadow || float64(cand.Karma) < 0.25) && m.Rand.Float64() < 0.45 {
		art.CurseLevel = 2
		art.Condition = curseAmbitionAndCruelty
		curseNote = " — yet dark whispers clung to its making, cursing its future bearers."
	}

	parts := []ObjectReference{cand.Ref(), art.Ref()}
	if cand.City != nil {
		parts = append(parts, cand.City.Ref())
	}
	ev := m.History.AddCausalEvent("masterwork",
		fmt.Sprintf("Seized by a Fey Mood, %s crafted the legendary %s %s from %s, depicting %s%s",
			cand.Name(), strings.ToLower(string(kind)), art.Name, material, trimSentence(engraveText), curseNote),
		art.Ref(), EventMeta{
			Participants: parts,
			RegionID:     cand.Region,
			Tags:         []string{"masterwork", "heirloom", "triumphant"},
			DramaWeight:  7.5,
		})
	m.Archive.RecordPerson(cand)

	// If cursed, spawn a Break Curse vow on the bearer or an heir!
	if art.CurseLevel > 0 {
		cand.Vows = append(cand.Vows, &Vow{
			Kind:         VowBreakCurse,
			TargetRef:    art.Ref(),
			TargetName:   art.Name,
			Description:  fmt.Sprintf("Sought to break the dark curse bound to %s", art.Name),
			SwornYear:    m.Geo.Calendar.GetYear(),
			CauseEventID: ev.EventID,
		})
	}
}

func (m *Civ) triggerCulturalFeastOrPoisoning() {
	host := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
	guest := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
	if host.ID == guest.ID || host.Population <= 0 || guest.Population <= 0 {
		return
	}
	hostLeader := entityLeader(host)
	guestLeader := entityLeader(guest)
	if hostLeader == nil || guestLeader == nil || hostLeader.ID == guestLeader.ID {
		return
	}

	dish := "roasted hearth feast"
	drink := "spiced wine"
	var poison string
	if host.Culture != nil && host.Culture.Cuisine != nil {
		dish = host.Culture.Cuisine.FeastDish()
		drink = host.Culture.Cuisine.SignatureDrinkName()
		if len(host.Culture.Cuisine.KnownPoisons) > 0 {
			poison = host.Culture.Cuisine.KnownPoisons[0]
		}
	}
	if poison == "" && guest.Culture != nil && guest.Culture.Cuisine != nil && len(guest.Culture.Cuisine.KnownPoisons) > 0 {
		poison = guest.Culture.Cuisine.KnownPoisons[0]
	}

	rel := m.GetRelationship(host.Ref(), guest.Ref())
	isHostile := rel == DiplomacyRelationshipHostile || rel == DiplomacyRelationshipWar ||
		hostLeader.Traits.HasTrait(geneticshuman.TraitDeceptive) || hostLeader.Traits.HasTrait(geneticshuman.TraitCruel)

	// 32% chance of a treacherous Poisoned Banquet when relations are tense or host is treacherous!
	if isHostile && poison != "" && m.Rand.Float64() < 0.34 {
		guestLeader.Death = LifeEvent{
			Year:   int(m.Geo.Calendar.GetYear()),
			Day:    m.Geo.Calendar.GetDayOfYear(),
			Region: host.ID,
		}
		m.Archive.RecordDeath(guestLeader, fmt.Sprintf("poisoned with %s at a banquet in %s", poison, host.Name))
		hostLeader.Karma.Add(-0.35)
		hostLeader.NickName = "the Poison-Cup"
		hostLeader.Archetype = "Tyrant"

		ev := m.History.AddCausalEvent("feast",
			fmt.Sprintf("Treachery at the banquet of %s! Over platters of %s and cups of %s, %s slipped deadly %s into the goblet of %s, murdering their rival guest.",
				host.Name, dish, drink, hostLeader.Name(), poison, guestLeader.Name()),
			hostLeader.Ref(), EventMeta{
				Participants: []ObjectReference{hostLeader.Ref(), guestLeader.Ref(), host.Ref(), guest.Ref()},
				RegionID:     host.ID,
				Tags:         []string{"feast", "poison", "betrayal", "tragic", "death", "villain"},
				DramaWeight:  9.2,
			})
		m.Archive.RecordPerson(hostLeader)
		m.recordSecret("Poisoning", hostLeader, fmt.Sprintf("%s slipped %s into %s's goblet at the banquet of %s", hostLeader.Name(), poison, guestLeader.Name(), host.Name), nil, ev.EventID)
		m.triggerBereavementVows(guestLeader, hostLeader.Ref(), hostLeader.Name(), ev.EventID)
		// Retaliatory war over the Poisoned Banquet!
		m.startNamedWar(guest, host, CasusPoisonedFeast, ev.EventID)
		return
	}

	// Otherwise, a celebratory Cultural Feast that warms diplomacy and satisfaction!
	host.Satisfaction.Add(0.08)
	guest.Satisfaction.Add(0.06)
	if rel == DiplomacyRelationshipNeutral || rel == DiplomacyRelationshipNone {
		m.SetRelationship(host.Ref(), guest.Ref(), DiplomacyRelationshipFriendly)
	}
	archDesc := "the grand hall"
	if host.Culture != nil && host.Culture.Architecture != nil {
		archDesc = "the " + host.Culture.Architecture.ShortPhrase()
	}
	m.History.AddCausalEvent("feast",
		fmt.Sprintf("%s hosted %s beneath %s of %s, sharing %s and %s in celebration.",
			hostLeader.Name(), guestLeader.Name(), archDesc, host.Name, dish, drink),
		host.Ref(), EventMeta{
			Participants: []ObjectReference{host.Ref(), guest.Ref(), hostLeader.Ref(), guestLeader.Ref()},
			RegionID:     host.ID,
			Tags:         []string{"feast", "cuisine", "diplomacy", "triumphant"},
			DramaWeight:  4.2,
		})
}

func (m *Civ) triggerForbiddenRomance() {
	if len(m.People) < 6 {
		return
	}
	var a, b *Person
	for tries := 0; tries < 20; tries++ {
		p1 := m.People[m.Rand.Intn(len(m.People))]
		p2 := m.People[m.Rand.Intn(len(m.People))]
		if p1.Dead() || p2.Dead() || p1.ID == p2.ID || p1.Age < 18 || p1.Age > 45 || p2.Age < 18 || p2.Age > 45 {
			continue
		}
		if p1.City == nil || p2.City == nil || p1.City.ID == p2.City.ID {
			continue
		}
		rel := m.GetRelationship(p1.City.Ref(), p2.City.Ref())
		if rel == DiplomacyRelationshipHostile || rel == DiplomacyRelationshipWar || (p1.Culture != nil && p2.Culture != nil && p1.Culture.ID != p2.Culture.ID) {
			a, b = p1, p2
			break
		}
	}
	if a == nil || b == nil {
		return
	}
	// Avoid duplicating an active romance vow.
	for _, v := range a.Vows {
		if v.Kind == VowForbiddenLove {
			return
		}
	}

	ev := m.History.AddCausalEvent("romance",
		fmt.Sprintf("Despite the bitter rivalry between %s and %s, %s and %s fell into a secret, star-crossed love.",
			a.City.Name, b.City.Name, a.Name(), b.Name()),
		a.Ref(), EventMeta{
			Participants: []ObjectReference{a.Ref(), b.Ref(), a.City.Ref(), b.City.Ref()},
			RegionID:     a.Region,
			Tags:         []string{"romance", "forbidden_love", "vow"},
			DramaWeight:  7.2,
		})
	vow := &Vow{
		Kind:         VowForbiddenLove,
		TargetRef:    b.Ref(),
		TargetName:   b.Name(),
		Description:  fmt.Sprintf("Bound in secret love to %s of %s", b.Name(), b.City.Name),
		SwornYear:    m.Geo.Calendar.GetYear(),
		CauseEventID: ev.EventID,
	}
	a.Vows = append(a.Vows, vow)
	m.recordSecret("ForbiddenLove", a, fmt.Sprintf("%s and %s carried on a secret forbidden romance across rival borders", a.Name(), b.Name()), []int{b.ID}, ev.EventID)
}

func (m *Civ) tickActiveVows() {
	year := m.Geo.Calendar.GetYear()
	personByID := make(map[int]*Person, len(m.People))
	for _, p := range m.People {
		personByID[p.ID] = p
	}

	for _, p := range m.People {
		if p.Dead() || len(p.Vows) == 0 {
			continue
		}
		for _, v := range p.Vows {
			if v.Fulfilled || v.Failed {
				continue
			}
			// Give vows a few years to build narrative tension before resolving.
			if year-v.SwornYear < 3 || m.Rand.Float64() > 0.22 {
				continue
			}

			switch v.Kind {
			case VowVengeance:
				m.resolveVengeanceVow(p, v, personByID)
			case VowReclaimHeirloom:
				m.resolveHeirloomVow(p, v, personByID)
			case VowForbiddenLove:
				m.resolveForbiddenLoveVow(p, v, personByID)
			case VowBreakCurse:
				m.resolveBreakCurseVow(p, v)
			}
		}
	}
}

func (m *Civ) resolveVengeanceVow(avenger *Person, v *Vow, personByID map[int]*Person) {
	year := m.Geo.Calendar.GetYear()
	// Target may be a Person or a Mythic Beast!
	if v.TargetRef.Type == ObjectTypeBeast {
		for _, beast := range m.MythicThreats {
			if beast.ID == v.TargetRef.ID && beast.Active {
				if city := m.Cities.Get(beast.RegionID); city != nil {
					m.resolveBeastHunt(beast, avenger, city)
					if !beast.Active {
						v.Fulfilled = true
						v.ResolvedYear = year
					} else {
						v.Failed = true
						v.ResolvedYear = year
					}
					return
				}
			}
		}
		return
	}

	target := personByID[v.TargetRef.ID]
	if target == nil || target.Dead() {
		v.Fulfilled = true
		v.ResolvedYear = year
		return
	}

	// Confrontation!
	avengerRoll := float64(avenger.Popularity)*0.4 + avenger.ArcaneTalent*0.5 + float64(len(avenger.Artifacts))*0.2 + m.Rand.Float64()
	targetRoll := float64(target.Popularity)*0.4 + target.ArcaneTalent*0.5 + float64(len(target.Artifacts))*0.2 + m.Rand.Float64()
	if avengerRoll >= targetRoll {
		v.Fulfilled = true
		v.ResolvedYear = year
		target.Death = LifeEvent{Year: int(year), Day: m.Geo.Calendar.GetDayOfYear(), Region: target.Region}
		m.Archive.RecordDeath(target, fmt.Sprintf("struck down by %s in fulfillment of a Vow of Vengeance", avenger.Name()))
		avenger.Popularity.Add(0.22)
		if avenger.NickName == "" {
			avenger.NickName = "the Avenging"
		}
		m.History.AddCausalEvent("vengeance",
			fmt.Sprintf("After %d years of pursuit, %s cornered %s and fulfilled their Vow of Vengeance, bringing justice at last!",
				year-v.SwornYear, avenger.Name(), target.Name()),
			avenger.Ref(), EventMeta{
				Participants: []ObjectReference{avenger.Ref(), target.Ref()},
				RegionID:     target.Region,
				CauseEventID: v.CauseEventID,
				Tags:         []string{"vengeance", "triumphant", "duel", "death"},
				DramaWeight:  9.0,
			})
	} else {
		v.Failed = true
		v.ResolvedYear = year
		avenger.Death = LifeEvent{Year: int(year), Day: m.Geo.Calendar.GetDayOfYear(), Region: target.Region}
		m.Archive.RecordDeath(avenger, fmt.Sprintf("fell to %s while seeking vengeance", target.Name()))
		m.History.AddCausalEvent("vengeance",
			fmt.Sprintf("In a heartbreaking reckoning, %s confronted %s to avenge their kin — only to fall beneath the same cruel hand.",
				avenger.Name(), target.Name()),
			avenger.Ref(), EventMeta{
				Participants: []ObjectReference{avenger.Ref(), target.Ref()},
				RegionID:     target.Region,
				CauseEventID: v.CauseEventID,
				Tags:         []string{"vengeance", "tragic", "sacrifice", "death"},
				DramaWeight:  9.0,
			})
	}
}

func (m *Civ) resolveHeirloomVow(seeker *Person, v *Vow, personByID map[int]*Person) {
	year := m.Geo.Calendar.GetYear()
	var targetArt *Artifact
	for _, a := range m.Artifacts {
		if a.ID == v.TargetRef.ID {
			targetArt = a
			break
		}
	}
	if targetArt == nil {
		v.Failed = true
		v.ResolvedYear = year
		return
	}
	// Find current holder.
	var holder *Person
	for _, p := range m.People {
		for _, a := range p.Artifacts {
			if a.ID == targetArt.ID {
				holder = p
				break
			}
		}
	}
	if holder == seeker {
		v.Fulfilled = true
		v.ResolvedYear = year
		return
	}
	if m.Rand.Float64() < 0.65 {
		v.Fulfilled = true
		v.ResolvedYear = year
		holderName := "the vaults of a rival house"
		if holder != nil {
			holderName = holder.Name()
		}
		m.transferArtifact(targetArt, holder, seeker, "reclaimed", fmt.Sprintf("Reclaimed by %s in Year %d", seeker.Name(), year))
		seeker.Popularity.Add(0.24)
		parts := []ObjectReference{seeker.Ref(), targetArt.Ref()}
		if holder != nil {
			parts = append(parts, holder.Ref())
		}
		m.History.AddCausalEvent("heirloom",
			fmt.Sprintf("Against steep odds, %s reclaimed the ancestral heirloom %s from %s, restoring honor to their bloodline!",
				seeker.Name(), targetArt.Name, holderName),
			seeker.Ref(), EventMeta{
				Participants: parts,
				RegionID:     seeker.Region,
				CauseEventID: v.CauseEventID,
				Tags:         []string{"heirloom", "heroic", "triumphant"},
				DramaWeight:  8.5,
			})
	}
}

func (m *Civ) resolveForbiddenLoveVow(loverA *Person, v *Vow, personByID map[int]*Person) {
	year := m.Geo.Calendar.GetYear()
	loverB := personByID[v.TargetRef.ID]
	if loverB == nil || loverB.Dead() {
		v.Failed = true
		v.ResolvedYear = year
		loverA.NickName = "the Heartbroken"
		m.History.AddCausalEvent("romance",
			fmt.Sprintf("%s mourned the passing of their forbidden love %s, wearing mourning cloth for the rest of their days.",
				loverA.Name(), v.TargetName),
			loverA.Ref(), EventMeta{
				Participants: []ObjectReference{loverA.Ref(), v.TargetRef},
				RegionID:     loverA.Region,
				CauseEventID: v.CauseEventID,
				Tags:         []string{"romance", "tragic", "heartbreak"},
				DramaWeight:  8.5,
			})
		return
	}

	// 50% heartwarming triumph (union & peace!) vs 50% heartbreaking tragedy!
	if m.Rand.Float64() < 0.52 {
		v.Fulfilled = true
		v.ResolvedYear = year
		loverA.Spouse = loverB
		loverB.Spouse = loverA
		if loverA.City != nil && loverB.City != nil {
			m.SetRelationship(loverA.City.Ref(), loverB.City.Ref(), DiplomacyRelationshipFriendly)
		}
		m.History.AddCausalEvent("romance",
			fmt.Sprintf("Defying generations of enmity, %s and %s wed openly, mending the rift between their peoples in a joyous union!",
				loverA.Name(), loverB.Name()),
			loverA.Ref(), EventMeta{
				Participants: []ObjectReference{loverA.Ref(), loverB.Ref()},
				RegionID:     loverA.Region,
				CauseEventID: v.CauseEventID,
				Tags:         []string{"romance", "triumphant", "peace"},
				DramaWeight:  8.5,
			})
	} else {
		v.Failed = true
		v.ResolvedYear = year
		loverB.Death = LifeEvent{Year: int(year), Day: m.Geo.Calendar.GetDayOfYear(), Region: loverB.Region}
		m.Archive.RecordDeath(loverB, "slain by kin to sever a forbidden romance")
		loverA.NickName = "the Star-Wept"
		m.History.AddCausalEvent("romance",
			fmt.Sprintf("Tragedy struck the star-crossed lovers: %s was cut down by vengeful kin before %s could reach the border, leaving a legend of unbroken grief.",
				loverB.Name(), loverA.Name()),
			loverA.Ref(), EventMeta{
				Participants: []ObjectReference{loverA.Ref(), loverB.Ref()},
				RegionID:     loverB.Region,
				CauseEventID: v.CauseEventID,
				Tags:         []string{"romance", "tragic", "heartbreak", "death"},
				DramaWeight:  9.2,
			})
	}
}

func (m *Civ) resolveBreakCurseVow(p *Person, v *Vow) {
	year := m.Geo.Calendar.GetYear()
	var art *Artifact
	for _, a := range m.Artifacts {
		if a.ID == v.TargetRef.ID {
			art = a
			break
		}
	}
	if art == nil {
		v.Failed = true
		v.ResolvedYear = year
		return
	}
	if float64(p.Karma)+p.ArcaneTalent*0.5+m.Rand.Float64()*0.5 > 0.85 {
		v.Fulfilled = true
		v.ResolvedYear = year
		art.CurseLevel = 0
		art.Condition = blessingOfTheBrave
		art.NotedDeeds = append(art.NotedDeeds, fmt.Sprintf("Purified of its curse by %s in Year %d", p.Name(), year))
		p.Karma.Add(0.25)
		p.Popularity.Add(0.20)
		m.History.AddCausalEvent("curse",
			fmt.Sprintf("Through perilous rite and unyielding will, %s shattered the dark curse upon %s, cleansing it into a beacon of hope!",
				p.Name(), art.Name),
			p.Ref(), EventMeta{
				Participants: []ObjectReference{p.Ref(), art.Ref()},
				RegionID:     p.Region,
				CauseEventID: v.CauseEventID,
				Tags:         []string{"curse", "magic", "triumphant", "heroic"},
				DramaWeight:  8.5,
			})
	} else {
		v.Failed = true
		v.ResolvedYear = year
		p.Karma.Add(-0.30)
		p.Archetype = "Fallen Hero"
		p.NickName = "the Cursed"
		m.History.AddCausalEvent("curse",
			fmt.Sprintf("Trying to master the hex upon %s, %s was consumed by its malice, falling from grace into bitter shadow.",
				art.Name, p.Name()),
			p.Ref(), EventMeta{
				Participants: []ObjectReference{p.Ref(), art.Ref()},
				RegionID:     p.Region,
				CauseEventID: v.CauseEventID,
				Tags:         []string{"curse", "magic", "tragic", "corruption"},
				DramaWeight:  8.8,
			})
	}
}

func trimSentence(s string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > 96 {
		cut := string(runes[:96])
		if idx := strings.LastIndex(cut, " "); idx > 40 {
			cut = cut[:idx]
		}
		return strings.TrimRight(cut, " .,;:-") + "..."
	}
	return strings.TrimSuffix(s, ".")
}
