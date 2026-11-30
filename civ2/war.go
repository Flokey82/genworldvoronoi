package civ2

import (
	"fmt"
	"strings"

	"github.com/Flokey82/genetics/geneticshuman"
)

// CasusBelli describes the historical cause of a named war.
type CasusBelli string

const (
	CasusBorder        CasusBelli = "Border Dispute"
	CasusTradeEmbargo  CasusBelli = "Trade Embargo"
	CasusAssassination CasusBelli = "Assassination"
	CasusPoisonedFeast CasusBelli = "Poisoned Banquet"
	CasusStolenRelic   CasusBelli = "Stolen Heirloom"
	CasusOathBroken    CasusBelli = "Broken Oath"
	CasusArcaneHubris  CasusBelli = "Arcane Hubris"
	CasusSlander       CasusBelli = "Fabricated Slander"
)

// BattleRecord documents a named clash, siege, or duel within a War.
type BattleRecord struct {
	Name            string `json:"name"`
	Year            int64  `json:"year"`
	RegionID        int    `json:"region_id"`
	AttackerCmdID   int    `json:"attacker_cmd_id,omitempty"`
	AttackerCmdName string `json:"attacker_cmd_name,omitempty"`
	DefenderCmdID   int    `json:"defender_cmd_id,omitempty"`
	DefenderCmdName string `json:"defender_cmd_name,omitempty"`
	WinnerName      string `json:"winner_name"`
	Casualties      int    `json:"casualties"`
	Highlight       string `json:"highlight,omitempty"`
	EventID         int    `json:"event_id"`
}

// War is a first-class historical conflict with cause, named battles, commanders, and treaty.
type War struct {
	ID              int             `json:"id"`
	Name            string          `json:"name"`
	StartYear       int64           `json:"start_year"`
	EndYear         int64           `json:"end_year,omitempty"`
	CasusBelli      CasusBelli      `json:"casus_belli"`
	CauseEventID    int             `json:"cause_event_id,omitempty"`
	AttackerRef     ObjectReference `json:"attacker_ref"`
	AttackerName    string          `json:"attacker_name"`
	DefenderRef     ObjectReference `json:"defender_ref"`
	DefenderName    string          `json:"defender_name"`
	RegionID        int             `json:"region_id"`
	Battles         []*BattleRecord `json:"battles,omitempty"`
	TotalCasualties int             `json:"total_casualties"`
	Outcome         string          `json:"outcome,omitempty"`
	TreatyName      string          `json:"treaty_name,omitempty"`
	Active          bool            `json:"active"`
}

func (w *War) Ref() ObjectReference {
	return ObjectReference{ID: w.ID, Type: ObjectTypeWar}
}

func entityCleanName(e peopleThing) string {
	if e == nil {
		return "Unknown"
	}
	switch v := e.(type) {
	case *City:
		return v.Name
	case *CityState:
		return v.Name
	case *Empire:
		return v.Name
	case *Settlement:
		return v.Name
	case *Tribe:
		return v.Name()
	default:
		return e.String()
	}
}

func entityLeader(e peopleThing) *Person {
	if e == nil {
		return nil
	}
	gp := e.GetGoverningPeople()
	if gp == nil || gp.Leadership == nil {
		return nil
	}
	if gp.Leadership.Leader != nil && !gp.Leadership.Leader.Dead() {
		return gp.Leadership.Leader
	}
	return nil
}

// findActiveWar returns the active War between a and b if one exists.
func (m *Civ) findActiveWar(a, b ObjectReference) *War {
	for _, w := range m.Wars {
		if !w.Active {
			continue
		}
		if (w.AttackerRef == a && w.DefenderRef == b) || (w.AttackerRef == b && w.DefenderRef == a) {
			return w
		}
	}
	return nil
}

// startNamedWar creates a first-class War record with evocative naming and causal links.
func (m *Civ) startNamedWar(attacker, defender peopleThing, casus CasusBelli, causeEventID int) *War {
	if existing := m.findActiveWar(attacker.Ref(), defender.Ref()); existing != nil {
		return existing
	}
	aName := entityCleanName(attacker)
	dName := entityCleanName(defender)
	m.SetRelationship(attacker.Ref(), defender.Ref(), DiplomacyRelationshipWar)

	var warName string
	switch casus {
	case CasusTradeEmbargo:
		good := "the Silver Lanes"
		if c := attacker.GetCulture(); c != nil && len(c.Specialties) > 0 {
			good = c.Specialties[0].Name
		}
		warName = fmt.Sprintf("The Trade War of %s", good)
	case CasusPoisonedFeast:
		warName = fmt.Sprintf("The War of the Poisoned Goblet (%s vs. %s)", aName, dName)
	case CasusAssassination:
		warName = fmt.Sprintf("The Blood-Vengeance War of %s", aName)
	case CasusStolenRelic:
		warName = fmt.Sprintf("The War of the Stolen Heirloom")
	case CasusArcaneHubris:
		warName = fmt.Sprintf("The Ley-Fire War of %s", dName)
	case CasusSlander:
		warName = fmt.Sprintf("The War of the Whispered Lie (%s vs. %s)", aName, dName)
	default:
		motifs := []string{"Ash and Iron", "Broken Banners", "the Red Frontier", "Crimson Sails", "the Bitter Harvest", "the Shattered Peace"}
		if m.Rand.Float64() < 0.5 {
			warName = fmt.Sprintf("The War of %s", motifs[m.Rand.Intn(len(motifs))])
		} else {
			warName = fmt.Sprintf("The %s–%s War", strings.TrimPrefix(aName, "The "), strings.TrimPrefix(dName, "The "))
		}
	}

	w := &War{
		ID:           len(m.Wars) + 1,
		Name:         warName,
		StartYear:    m.Geo.Calendar.GetYear(),
		CasusBelli:   casus,
		CauseEventID: causeEventID,
		AttackerRef:  attacker.Ref(),
		AttackerName: aName,
		DefenderRef:  defender.Ref(),
		DefenderName: dName,
		RegionID:     defender.GetRegionID(),
		Active:       true,
	}
	parts := []ObjectReference{w.Ref(), attacker.Ref(), defender.Ref()}
	if lA := entityLeader(attacker); lA != nil {
		parts = append(parts, lA.Ref())
	}
	if lD := entityLeader(defender); lD != nil {
		parts = append(parts, lD.Ref())
	}
	ev := m.History.AddCausalEvent("war",
		fmt.Sprintf("%s began: %s marched against %s over a %s!", w.Name, aName, dName, strings.ToLower(string(casus))),
		w.Ref(), EventMeta{
			Participants: parts,
			RegionID:     w.RegionID,
			CauseEventID: causeEventID,
			Tags:         []string{"war", "conflict"},
			DramaWeight:  7.5,
		})
	if w.CauseEventID == 0 {
		w.CauseEventID = ev.EventID
	}
	m.Wars = append(m.Wars, w)
	return w
}

// concludeNamedWar closes an active War with a named Treaty and historical outcome.
func (m *Civ) concludeNamedWar(a, b peopleThing) {
	m.SetRelationship(a.Ref(), b.Ref(), DiplomacyRelationshipHostile)
	w := m.findActiveWar(a.Ref(), b.Ref())
	aName, dName := entityCleanName(a), entityCleanName(b)
	if w == nil {
		m.History.AddCausalEvent("peace",
			fmt.Sprintf("%s and %s signed a fragile peace treaty.", aName, dName),
			a.Ref(), EventMeta{
				Participants: []ObjectReference{a.Ref(), b.Ref()},
				RegionID:     a.GetRegionID(),
				Tags:         []string{"peace", "diplomacy"},
				DramaWeight:  4.0,
			})
		return
	}
	w.Active = false
	w.EndYear = m.Geo.Calendar.GetYear()
	w.TreatyName = fmt.Sprintf("Treaty of %s", aName)

	// Decide outcome from battle tallies.
	attWins, defWins := 0, 0
	for _, bt := range w.Battles {
		if bt.WinnerName == w.AttackerName {
			attWins++
		} else {
			defWins++
		}
	}
	switch {
	case attWins > defWins:
		w.Outcome = fmt.Sprintf("Victory for %s", w.AttackerName)
	case defWins > attWins:
		w.Outcome = fmt.Sprintf("Stubborn defense by %s", w.DefenderName)
	default:
		w.Outcome = "Exhausted stalemate"
	}

	m.History.AddCausalEvent("peace",
		fmt.Sprintf("%s ended with the %s (%s; %d battles, %d fallen).",
			w.Name, w.TreatyName, w.Outcome, len(w.Battles), w.TotalCasualties),
		w.Ref(), EventMeta{
			Participants: []ObjectReference{w.Ref(), w.AttackerRef, w.DefenderRef},
			RegionID:     w.RegionID,
			CauseEventID: w.CauseEventID,
			Tags:         []string{"peace", "war", "treaty"},
			DramaWeight:  6.5,
		})
}

// resolveNamedBattle upgrades wartime combat into named Battles with Commanders,
// Champion Duels, Gate Betrayals, and Heroic Last Stands.
func (m *Civ) resolveNamedBattle(attacker, defender peopleThing, attackerWon bool, casualties int) {
	w := m.findActiveWar(attacker.Ref(), defender.Ref())
	if w == nil {
		w = m.startNamedWar(attacker, defender, CasusBorder, 0)
	}
	aName, dName := entityCleanName(attacker), entityCleanName(defender)
	winnerName := dName
	if attackerWon {
		winnerName = aName
	}

	cmdA := entityLeader(attacker)
	cmdD := entityLeader(defender)

	terrainWords := []string{"Crossing", "Heights", "Fields", "Gate", "Harbor", "Pass", "Redoubt", "Shore"}
	battleName := fmt.Sprintf("The Battle of %s %s", dName, terrainWords[m.Rand.Intn(len(terrainWords))])

	rec := &BattleRecord{
		Name:       battleName,
		Year:       m.Geo.Calendar.GetYear(),
		RegionID:   defender.GetRegionID(),
		WinnerName: winnerName,
		Casualties: casualties,
	}
	parts := []ObjectReference{w.Ref(), attacker.Ref(), defender.Ref()}
	if cmdA != nil {
		rec.AttackerCmdID = cmdA.ID
		rec.AttackerCmdName = cmdA.Name()
		parts = append(parts, cmdA.Ref())
	}
	if cmdD != nil {
		rec.DefenderCmdID = cmdD.ID
		rec.DefenderCmdName = cmdD.Name()
		parts = append(parts, cmdD.Ref())
	}

	tags := []string{"battle", "war"}
	drama := 5.5
	var highlight string

	// 1. Check for dramatic battlefield turning point: Duel, Betrayal, or Heroic Last Stand!
	roll := m.Rand.Float64()
	switch {
	case cmdA != nil && cmdD != nil && roll < 0.24:
		// Champion Duel!
		var victor, fallen *Person
		if attackerWon {
			victor, fallen = cmdA, cmdD
		} else {
			victor, fallen = cmdD, cmdA
		}
		if m.Rand.Float64() < 0.45 {
			// Fatal duel!
			fallen.Death = LifeEvent{
				Year:   int(m.Geo.Calendar.GetYear()),
				Day:    m.Geo.Calendar.GetDayOfYear(),
				Region: rec.RegionID,
			}
			m.Archive.RecordDeath(fallen, fmt.Sprintf("slain in a duel by %s at %s", victor.Name(), battleName))
			victor.Popularity.Add(0.22)
			if victor.NickName == "" {
				victor.NickName = "the Duelist"
			}
			highlight = fmt.Sprintf("%s slew %s in single combat amid the clash!", victor.Name(), fallen.Name())
			tags = append(tags, "duel", "death", "tragic")
			drama = 8.5

			// Loot an heirloom weapon/artifact if the fallen held one!
			var looted *Artifact
			if len(fallen.Artifacts) > 0 {
				looted = fallen.Artifacts[0]
				m.transferArtifact(looted, fallen, victor, "looted", fmt.Sprintf("Claimed from %s at %s", fallen.Name(), battleName))
				highlight += fmt.Sprintf(" %s claimed the heirloom %s.", victor.Name(), looted.Name)
			}

			loserName := dName
			if !attackerWon {
				loserName = aName
			}
			ev := m.History.AddCausalEvent("battle",
				fmt.Sprintf("%s (%s): %s prevailed over %s (%d fallen). %s",
					battleName, w.Name, winnerName, loserName, casualties, highlight),
				w.Ref(), EventMeta{
					Participants: parts,
					RegionID:     rec.RegionID,
					CauseEventID: w.CauseEventID,
					Tags:         tags,
					DramaWeight:  drama,
				})
			rec.Highlight = highlight
			rec.EventID = ev.EventID
			w.Battles = append(w.Battles, rec)
			w.TotalCasualties += casualties
			m.triggerBereavementVows(fallen, victor.Ref(), victor.Name(), ev.EventID)
			if looted != nil {
				m.triggerHeirloomReclaimVow(fallen, victor, looted, ev.EventID)
			}
			return
		}
		victor.Popularity.Add(0.14)
		highlight = fmt.Sprintf("%s bested %s in a fierce commander's duel before the lines broke.", victor.Name(), fallen.Name())
		tags = append(tags, "duel", "heroic")
		drama = 7.0

	case attackerWon && roll < 0.36:
		// Treacherous Gate Betrayal!
		if traitor := m.pickDeceptiveInsider(defender); traitor != nil {
			traitor.Karma.Add(-0.30)
			traitor.NickName = "the Oathbreaker"
			parts = append(parts, traitor.Ref())
			highlight = fmt.Sprintf("%s secretly unbarred the gates of %s to the %s host in a bitter act of betrayal!", traitor.Name(), dName, aName)
			tags = append(tags, "betrayal", "tragic", "villain")
			drama = 8.5
		}

	case !attackerWon && cmdD != nil && roll < 0.42:
		// Heroic Defense / Last Stand!
		if cmdD.Traits.HasTrait(geneticshuman.TraitBrave) || float64(cmdD.Karma) > 0.55 {
			cmdD.Popularity.Add(0.25)
			if cmdD.NickName == "" {
				cmdD.NickName = "the Unbroken"
			}
			highlight = fmt.Sprintf("%s rallied the defenders of %s in a legendary stand that broke the siege!", cmdD.Name(), dName)
			tags = append(tags, "heroic", "triumphant", "last_stand")
			drama = 8.0
			if cult := defender.GetCulture(); cult != nil && cult.Architecture != nil {
				cult.Architecture.AddHistoryMotif("the defense of " + dName + " by " + cmdD.Name())
			}
		}
	}

	msg := fmt.Sprintf("%s (%s): %s triumphed (%d fallen).", battleName, w.Name, winnerName, casualties)
	if highlight != "" {
		msg += " " + highlight
	}
	ev := m.History.AddCausalEvent("battle", msg, w.Ref(), EventMeta{
		Participants: parts,
		RegionID:     rec.RegionID,
		CauseEventID: w.CauseEventID,
		Tags:         tags,
		DramaWeight:  drama,
	})
	rec.Highlight = highlight
	rec.EventID = ev.EventID
	w.Battles = append(w.Battles, rec)
	w.TotalCasualties += casualties
}

func (m *Civ) pickDeceptiveInsider(e peopleThing) *Person {
	gp := e.GetGoverningPeople()
	if gp == nil {
		return nil
	}
	for _, fac := range gp.Factions {
		if fac.Leader != nil && !fac.Leader.Dead() && fac != gp.Leadership {
			if fac.Leader.Traits.HasTrait(geneticshuman.TraitDeceptive) || fac.Leader.Traits.HasTrait(geneticshuman.TraitAmbitious) {
				return fac.Leader
			}
		}
	}
	return nil
}

func (m *Civ) triggerHeirloomReclaimVow(formerOwner, thief *Person, art *Artifact, causeEventID int) {
	if formerOwner == nil || art == nil {
		return
	}
	var heir *Person
	for _, ch := range formerOwner.Children {
		if ch != nil && !ch.Dead() {
			heir = ch
			break
		}
	}
	if heir == nil {
		return
	}
	vow := &Vow{
		Kind:         VowReclaimHeirloom,
		TargetRef:    art.Ref(),
		TargetName:   art.Name,
		Description:  fmt.Sprintf("Swore to reclaim the lost heirloom %s from %s", art.Name, thief.Name()),
		SwornYear:    m.Geo.Calendar.GetYear(),
		CauseEventID: causeEventID,
	}
	heir.Vows = append(heir.Vows, vow)
	m.History.AddCausalEvent("vow",
		fmt.Sprintf("%s swore an oath to reclaim the stolen heirloom %s from %s.", heir.Name(), art.Name, thief.Name()),
		heir.Ref(), EventMeta{
			Participants: []ObjectReference{heir.Ref(), art.Ref(), thief.Ref()},
			RegionID:     heir.Region,
			CauseEventID: causeEventID,
			Tags:         []string{"vow", "heirloom", "heroic"},
			DramaWeight:  6.5,
		})
}
