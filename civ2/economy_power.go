package civ2

import (
	"fmt"
	"math"
	"strings"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
)

const (
	HistoryEventTrade   = "trade"
	HistoryEventEconomy = "economy"
	HistoryEventWonder  = "wonder"
	HistoryEventCulture = "culture"
	HistoryEventMagic   = "magic"
	HistoryEventMythic  = "mythic"
)

// TradeLeague represents an alliance of wealthy commercial cities pooling influence and trade lanes.
type TradeLeague struct {
	ID            int      `json:"id"`
	Name          string   `json:"name"`
	FoundedYear   int64    `json:"founded_year"`
	LeaderCityID  int      `json:"leader_city_id"`
	LeaderName    string   `json:"leader_name"`
	MemberCityIDs []int    `json:"member_city_ids"`
	MemberNames   []string `json:"member_names"`
	Specialty     string   `json:"specialty"`
	EconomicPower float64  `json:"economic_power"`
	Active        bool     `json:"active"`
}

func (tl *TradeLeague) Ref() ObjectReference {
	return ObjectReference{ID: tl.ID, Type: ObjectTypeTradeLeague}
}

// TradeEmbargo tracks an active commercial blockade between two powers.
type TradeEmbargo struct {
	Imposer      ObjectReference `json:"imposer"`
	Target       ObjectReference `json:"target"`
	ImposerName  string          `json:"imposer_name"`
	TargetName   string          `json:"target_name"`
	Year         int64           `json:"year"`
	CauseEventID int             `json:"cause_event_id"`
	Active       bool            `json:"active"`
}

// Wonder represents a unique monumental landmark built in a culture's vernacular architectural style.
type Wonder struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	CityID      int    `json:"city_id"`
	CityName    string `json:"city_name"`
	RegionID    int    `json:"region_id"`
	CultureID   int    `json:"culture_id"`
	CultureName string `json:"culture_name"`
	StyleName   string `json:"style_name"`
	Description string `json:"description"`
	BuiltYear   int64  `json:"built_year"`
	BuilderID   int    `json:"builder_id,omitempty"`
	BuilderName string `json:"builder_name,omitempty"`
}

func (w *Wonder) Ref() ObjectReference {
	return ObjectReference{ID: w.ID, Type: ObjectTypeWonder}
}

// oceanCurrentTradeBonus computes a trade profitability multiplier in [1.0, 1.55]
// based on how favorably ocean currents align with the bearing between two coastal ports.
func (m *Civ) oceanCurrentTradeBonus(rA, rB int) float64 {
	if rA < 0 || rB < 0 || rA >= len(m.LatLon) || rB >= len(m.LatLon) || len(m.RegionToOceanVec) == 0 {
		return 1.0
	}
	dLat := m.LatLon[rB][0] - m.LatLon[rA][0]
	dLon := m.LatLon[rB][1] - m.LatLon[rA][1]
	if dLon > 180 {
		dLon -= 360
	} else if dLon < -180 {
		dLon += 360
	}
	mag := math.Hypot(dLon, dLat)
	if mag < 1e-6 {
		return 1.0
	}
	dirLon, dirLat := dLon/mag, dLat/mag

	// Sample ocean current vectors in ocean cells neighboring both ports.
	var alignSum float64
	var samples int
	outNb := make([]int, 0, 8)
	for _, r := range []int{rA, rB} {
		for _, nb := range m.SphereMesh.R_circulate_r(outNb, r) {
			if nb >= 0 && nb < len(m.RegionToOceanVec) && m.Elevation.Values[nb] <= 0 {
				ov := m.RegionToOceanVec[nb]
				om := math.Hypot(ov[0], ov[1])
				if om > 1e-5 {
					// Bidirectional round-trip route benefits from strong coherent gyre currents.
					dot := math.Abs((ov[0]*dirLon + ov[1]*dirLat) / om)
					alignSum += dot * math.Min(1.0, om*4.0)
					samples++
				}
			}
		}
	}
	if samples == 0 {
		return 1.12 // Baseline coastal maritime advantage.
	}
	avgAlign := alignSum / float64(samples)
	return 1.12 + math.Min(0.43, avgAlign*0.43)
}

// isEmbargoed reports whether an active trade embargo blocks trade between a and b.
func (m *Civ) isEmbargoed(a, b ObjectReference) bool {
	for _, emb := range m.Embargoes {
		if !emb.Active {
			continue
		}
		if (emb.Imposer == a && emb.Target == b) || (emb.Imposer == b && emb.Target == a) {
			return true
		}
	}
	return false
}

// evolveCultureIdentity grows a culture's emergent traditions (Ethos), appellation
// specialties (RegionalGoods), prestige, and Golden Ages from its geography, ecology, and skills.
func (m *Civ) evolveCultureIdentity(c *Culture, stats *regionStats, regions []int) {
	if c == nil || stats == nil || stats.numRegions == 0 {
		return
	}
	year := m.Geo.Calendar.GetYear()

	// 1. Geographic & climatic traditions.
	if stats.numCoastal*3 >= stats.numRegions || c.Type == CultureTypeNaval {
		c.AddTradition(CultureTradition{
			ID:          "master_navigators",
			Name:        "Master Navigators",
			Description: "Chart ocean gyres and seasonal trade winds across distant seas.",
			OriginYear:  year,
		})
	}
	if c.Architecture != nil {
		switch c.Architecture.Climate {
		case ClimateHotArid:
			c.AddTradition(CultureTradition{
				ID:          "desert_star_seekers",
				Name:        "Desert Star-Seekers",
				Description: "Wayfinders and cistern-builders who treasure shade, water, and astronomy.",
				OriginYear:  year,
			})
		case ClimateColdSubpolar:
			c.AddTradition(CultureTradition{
				ID:          "frost_forged",
				Name:        "Frost-Forged",
				Description: "Endure long winters through deep hearths, smoked preserves, and layered pelts.",
				OriginYear:  year,
			})
		case ClimateHotHumid:
			c.AddTradition(CultureTradition{
				ID:          "monsoon_builders",
				Name:        "Monsoon Stilt-Wrights",
				Description: "Thrive in torrential rains with elevated timber halls and spiced cuisine.",
				OriginYear:  year,
			})
		}
		if c.Architecture.QuakeResistance >= 0.25 {
			c.AddTradition(CultureTradition{
				ID:          "ash_born",
				Name:        "Ash-Born",
				Description: "Build flexible braced halls that outlast trembling earth and volcanic ash.",
				OriginYear:  year,
			})
		}
		if c.Architecture.StormResistance >= 0.25 {
			c.AddTradition(CultureTradition{
				ID:          "storm_tempered",
				Name:        "Storm-Tempered",
				Description: "Sail and shelter fearlessly along cyclone-swept coasts.",
				OriginYear:  year,
			})
		}
	}

	// 2. Ecology-driven traditions (mycelium weavers, spice lords, silk guilds).
	var eco *bio.RegionalEcology
	if m.Bio != nil && len(regions) > 0 {
		eco = m.Bio.GetRegionalEcology(regions)
	}
	if eco != nil {
		if len(eco.MyceliumLeathers) > 0 && len(eco.EdibleFungi) > 0 {
			c.AddTradition(CultureTradition{
				ID:          "mycelium_weavers",
				Name:        "Mycelium-Weavers",
				Description: "Cultivate forest fungi for supple rainproof leather, dyes, and savory broths.",
				OriginYear:  year,
			})
		}
		if len(eco.Spices) > 0 {
			c.AddTradition(CultureTradition{
				ID:          "spice_lords",
				Name:        "Spice-Lords",
				Description: "Control coveted aromatic spices prized by courts across the globe.",
				OriginYear:  year,
			})
		}
		if len(eco.Silks) > 0 {
			c.AddTradition(CultureTradition{
				ID:          "silk_guilds",
				Name:        "Silk-Spinners",
				Description: "Weave gossamer dyed garments traded to foreign nobility.",
				OriginYear:  year,
			})
		}
	}
	if c.HasSkill(SkillBanking) || c.HasSkill(SkillSeafaring) {
		c.AddTradition(CultureTradition{
			ID:          "merchant_princes",
			Name:        "Merchant Princes",
			Description: "Command distant markets through letters of credit and maritime leagues.",
			OriginYear:  year,
		})
	}
	if c.HasSkill(SkillArcaneLore) && m.MagicLevel != MagicNone {
		c.AddTradition(CultureTradition{
			ID:          "ley_scholars",
			Name:        "Ley-Scholars",
			Description: "Weave tectonic ley resonance into architecture, craft, and statecraft.",
			OriginYear:  year,
		})
	}

	// 3. Generate Appellation Specialties (signature cultural export goods).
	if len(c.Specialties) < 3 {
		m.populateCultureSpecialties(c, stats, eco)
	}

	// 4. Advance Golden Age countdown or spark a new Golden Age when prestige peaks.
	if c.GoldenAgeYears > 0 {
		c.GoldenAgeYears--
	} else if c.Prestige >= 45 && m.Rand.Float64() < 0.04 {
		c.GoldenAgeYears = 15 + m.Rand.Intn(16)
		c.Prestige += 10
		m.History.AddCausalEvent(HistoryEventCulture,
			fmt.Sprintf("The %s entered a Golden Age of %s architecture, fine %s, and flourishing arts.",
				c.Name, c.Architecture.StyleName, c.Attire.ShortPhrase()),
			c.Ref(), EventMeta{
				Participants: []ObjectReference{c.Ref()},
				RegionID:     c.ID,
				Tags:         []string{"golden_age", "culture", "triumphant"},
				DramaWeight:  5.5,
			})
	}
}

func (m *Civ) populateCultureSpecialties(c *Culture, stats *regionStats, eco *bio.RegionalEcology) {
	hasSpec := func(cat string) bool {
		for _, g := range c.Specialties {
			if g.Category == cat {
				return true
			}
		}
		return false
	}

	// Textile & Dye appellation export.
	if !hasSpec("Textile") && c.Attire != nil {
		name := fmt.Sprintf("%s %s %s", c.Name, c.Attire.NobleDye.Name, titleWord(c.Attire.LuxuryMaterial))
		c.Specialties = append(c.Specialties, &RegionalGood{
			Name:        name,
			Category:    "Textile",
			BaseValue:   18.0,
			Description: fmt.Sprintf("Prized %s steeped in %s dye.", c.Attire.LuxuryMaterial, strings.ToLower(c.Attire.NobleDye.Name)),
		})
	}

	// Culinary / Beverage / Spice appellation export.
	if !hasSpec("Food & Drink") && c.Cuisine != nil {
		if eco != nil && len(eco.Spices) > 0 {
			sp := eco.Spices[0]
			c.Specialties = append(c.Specialties, &RegionalGood{
				Name:        fmt.Sprintf("%s %s Reserve", c.Name, sp.Name),
				Category:    "Food & Drink",
				BaseValue:   22.0,
				Description: fmt.Sprintf("Aromatic %s %s traded in sealed clay amphorae.", sp.FlavorProfile, strings.ToLower(sp.Name)),
			})
		} else if len(c.Cuisine.SignatureDrinks) > 0 {
			dr := c.Cuisine.SignatureDrinks[0]
			c.Specialties = append(c.Specialties, &RegionalGood{
				Name:        dr.Name,
				Category:    "Food & Drink",
				BaseValue:   15.0,
				Description: dr.Description,
			})
		}
	}

	// Craft / Resource / Arcane export.
	if !hasSpec("Craft") {
		switch {
		case c.HasSkill(SkillRuneSmithing) && m.MagicLevel != MagicNone:
			c.Specialties = append(c.Specialties, &RegionalGood{
				Name:        fmt.Sprintf("%s Ley-Runed Steel", c.Name),
				Category:    "Arcane",
				BaseValue:   32.0,
				Description: "Weapons and wards tempered in tectonic ley flame.",
			})
		case stats.numResourceType[geo.ResourceTypeGem] > 0 || c.HasSkill(SkillGlassblowing):
			c.Specialties = append(c.Specialties, &RegionalGood{
				Name:        fmt.Sprintf("%s Sunstone Glassware", c.Name),
				Category:    "Craft",
				BaseValue:   24.0,
				Description: "Jewel-tinted blown glass vessels and stained window panes.",
			})
		case stats.numResourceType[geo.ResourceTypeMetal] > 0:
			c.Specialties = append(c.Specialties, &RegionalGood{
				Name:        fmt.Sprintf("%s Forged Steelwork", c.Name),
				Category:    "Craft",
				BaseValue:   20.0,
				Description: "Fine tempered blades, plowshares, and inlaid armor.",
			})
		case stats.numCoastal > 0 && eco != nil && len(eco.Timbers) > 0:
			c.Specialties = append(c.Specialties, &RegionalGood{
				Name:        fmt.Sprintf("%s %s Galleons", c.Name, eco.Timbers[0].Name),
				Category:    "Maritime",
				BaseValue:   25.0,
				Description: fmt.Sprintf("Fast ocean-going vessels framed in %s.", strings.ToLower(eco.Timbers[0].Name)),
			})
		}
	}
}

// tickEconomicPowers runs once per year to broker land/maritime trade routes,
// form Merchant Trade Leagues, trigger Trade Embargoes, and commission Vernacular Wonders.
func (m *Civ) tickEconomicPowers() {
	// 0. Proactively broker 1-2 new land or ocean-current maritime trade routes between cities.
	if len(m.Cities.Objects) >= 2 && len(m.TradeRoutes) < len(m.Cities.Objects)*2 {
		for attempts := 0; attempts < 6; attempts++ {
			cA := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
			cB := m.Cities.Objects[m.Rand.Intn(len(m.Cities.Objects))]
			if cA.ID == cB.ID {
				continue
			}
			if m.EstablishTradeRoute(cA, cB) {
				break
			}
		}
	}

	// 1. Count active trade routes per city to measure commercial prominence.
	routeCounts := make(map[int]int)
	partners := make(map[int][]*City)
	for _, tr := range m.TradeRoutes {
		if !tr.Active {
			continue
		}
		cA, okA := tr.Source.(*City)
		cB, okB := tr.Destination.(*City)
		if okA {
			routeCounts[cA.ID]++
		}
		if okB {
			routeCounts[cB.ID]++
		}
		if okA && okB {
			partners[cA.ID] = append(partners[cA.ID], cB)
			partners[cB.ID] = append(partners[cB.ID], cA)
		}
	}

	// 2. Form a named Trade League when a coastal or rich trade hub has >= 2 active city partners.
	if len(m.TradeLeagues) < 6 {
		inLeague := make(map[int]bool)
		for _, tl := range m.TradeLeagues {
			for _, id := range tl.MemberCityIDs {
				inLeague[id] = true
			}
		}
		for _, city := range m.Cities.Objects {
			if city.Population < 1200 || inLeague[city.ID] || routeCounts[city.ID] < 2 {
				continue
			}
			if m.Rand.Float64() > 0.08 {
				continue
			}
			members := []*City{city}
			for _, p := range partners[city.ID] {
				if !inLeague[p.ID] && len(members) < 4 {
					members = append(members, p)
				}
			}
			if len(members) < 2 {
				continue
			}
			spec := "Spices & Fine Cloth"
			if city.Culture != nil && len(city.Culture.Specialties) > 0 {
				spec = city.Culture.Specialties[0].Name
			}
			leagueTitles := []string{"Hansa", "Merchant Compact", "Trade League", "Guild Syndicate", "Exchange"}
			leagueName := fmt.Sprintf("The %s %s", city.Name, leagueTitles[m.Rand.Intn(len(leagueTitles))])
			tl := &TradeLeague{
				ID:            len(m.TradeLeagues) + 1,
				Name:          leagueName,
				FoundedYear:   m.Geo.Calendar.GetYear(),
				LeaderCityID:  city.ID,
				LeaderName:    city.Name,
				Specialty:     spec,
				EconomicPower: float64(city.Gold) + float64(len(members)*150),
				Active:        true,
			}
			parts := []ObjectReference{tl.Ref()}
			for _, mem := range members {
				tl.MemberCityIDs = append(tl.MemberCityIDs, mem.ID)
				tl.MemberNames = append(tl.MemberNames, mem.Name)
				parts = append(parts, mem.Ref())
				inLeague[mem.ID] = true
				mem.Gold += 80
				if mem.Culture != nil {
					mem.Culture.Prestige += 5
				}
			}
			m.TradeLeagues = append(m.TradeLeagues, tl)
			m.History.AddCausalEvent(HistoryEventEconomy,
				fmt.Sprintf("%s was chartered in %s (%s), uniting %s to dominate trade in %s.",
					tl.Name, city.Name, strings.Join(tl.MemberNames, ", "), strings.Join(tl.MemberNames, " & "), spec),
				tl.Ref(), EventMeta{
					Participants: parts,
					RegionID:     city.ID,
					Tags:         []string{"economy", "trade_league", "triumphant"},
					DramaWeight:  5.0,
				})
			break
		}
	}

	// Update active Trade Leagues' economic power & dividends.
	for _, tl := range m.TradeLeagues {
		if !tl.Active {
			continue
		}
		var power float64
		for _, cid := range tl.MemberCityIDs {
			if c := m.Cities.Get(cid); c != nil && c.Population > 0 {
				c.Gold += 12 + routeCounts[cid]*6
				power += float64(c.Gold) * 0.25
			}
		}
		tl.EconomicPower = power
	}

	// 3. Economic Warfare: wealthy cities/city-states can embargo hostile rivals.
	if m.Rand.Float64() < 0.08 && len(m.Cities.Objects) >= 2 {
		for _, cA := range m.Cities.Objects {
			if cA.Gold < 250 {
				continue
			}
			for _, cB := range m.Cities.Objects {
				if cA.ID == cB.ID || m.isEmbargoed(cA.Ref(), cB.Ref()) {
					continue
				}
				rel := m.GetRelationship(cA.Ref(), cB.Ref())
				if rel != DiplomacyRelationshipHostile {
					continue
				}
				// Cut any existing routes and record embargo event.
				ev := m.History.AddCausalEvent(HistoryEventEconomy,
					fmt.Sprintf("Merchants of %s imposed a punishing trade embargo against %s, starving its bazaars of luxury goods.",
						cA.Name, cB.Name),
					cA.Ref(), EventMeta{
						Participants: []ObjectReference{cA.Ref(), cB.Ref()},
						RegionID:     cA.ID,
						Tags:         []string{"economy", "embargo", "conflict"},
						DramaWeight:  4.5,
					})
				m.Embargoes = append(m.Embargoes, &TradeEmbargo{
					Imposer:      cA.Ref(),
					Target:       cB.Ref(),
					ImposerName:  cA.Name,
					TargetName:   cB.Name,
					Year:         m.Geo.Calendar.GetYear(),
					CauseEventID: ev.EventID,
					Active:       true,
				})
				if cB.Gold > 40 {
					cB.Gold -= 40
				}
				cB.Satisfaction.Add(-0.08)
				goto doneEmbargo
			}
		}
	}
doneEmbargo:

	// 4. Commission Vernacular Wonders in prosperous or Golden-Age cities.
	if len(m.Wonders) < 12 && m.Rand.Float64() < 0.08 {
		hasWonder := make(map[int]bool)
		for _, w := range m.Wonders {
			hasWonder[w.CityID] = true
		}
		for _, city := range m.Cities.Objects {
			if hasWonder[city.ID] || city.Population < 1050 || city.Culture == nil || city.Culture.Architecture == nil {
				continue
			}
			goldenBoost := city.Culture.GoldenAgeYears > 0
			if !goldenBoost && city.Gold < 120 && city.Culture.Prestige < 20 {
				continue
			}
			arch := city.Culture.Architecture
			wonderKinds := []string{"Grand Citadel", "Sun-Court Conservatory", "Great Library", "Hall of Echoes", "Sky-Bridge Basilica", "Sea-Lantern Colossus"}
			if arch.HasArcaneSpire && m.MagicLevel != MagicNone {
				wonderKinds = append(wonderKinds, "Ley-Crystal Observatory", "Astral Spire")
			}
			if arch.HasStilts {
				wonderKinds = append(wonderKinds, "Floating Canopy Palace")
			}
			if arch.HasWindCatcher {
				wonderKinds = append(wonderKinds, "Tower of the Four Winds")
			}
			kind := wonderKinds[m.Rand.Intn(len(wonderKinds))]
			wName := fmt.Sprintf("The %s of %s", kind, city.Name)
			var builderID int
			var builderName string
			var builder *Person
			if city.GoverningPeople != nil && city.GoverningPeople.Leadership != nil && city.GoverningPeople.Leadership.Leader != nil && !city.GoverningPeople.Leadership.Leader.Dead() {
				builder = city.GoverningPeople.Leadership.Leader
				builderID = builder.ID
				builderName = builder.Name()
			}
			desc := fmt.Sprintf("A %s wonder of %s resting on %s, celebrating the %s people.",
				arch.StyleName, arch.PrimaryWall, arch.FoundationType, city.Culture.Name)
			w := &Wonder{
				ID:          len(m.Wonders) + 1,
				Name:        wName,
				CityID:      city.ID,
				CityName:    city.Name,
				RegionID:    city.ID,
				CultureID:   city.Culture.ID,
				CultureName: city.Culture.Name,
				StyleName:   arch.StyleName,
				Description: desc,
				BuiltYear:   m.Geo.Calendar.GetYear(),
				BuilderID:   builderID,
				BuilderName: builderName,
			}
			m.Wonders = append(m.Wonders, w)
			city.Culture.Prestige += 18
			city.Satisfaction.Add(0.12)
			arch.AddHistoryMotif("the raising of " + w.Name)
			parts := []ObjectReference{w.Ref(), city.Ref(), city.Culture.Ref()}
			if builder != nil {
				parts = append(parts, builder.Ref())
			}
			m.History.AddCausalEvent(HistoryEventWonder,
				fmt.Sprintf("%s was completed in %s — %s", w.Name, city.Name, desc),
				w.Ref(), EventMeta{
					Participants: parts,
					RegionID:     city.ID,
					Tags:         []string{"wonder", "architecture", "triumphant"},
					DramaWeight:  7.0,
				})
			break
		}
	}
}
