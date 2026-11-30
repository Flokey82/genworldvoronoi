package civ2

import (
	"fmt"
	"math"

	"github.com/Flokey82/genworldvoronoi/geo"
)

func (m *Civ) tickDisasters(e peopleThing, nDays int) {
	// Roughly once every 50 years on average if ticking yearly.
	if m.Rand.Intn(50) != 0 {
		return
	}

	regionID := e.GetRegionID()
	if regionID < 0 || regionID >= m.SphereMesh.NumRegions {
		return
	}

	// 1. Collect potential disasters.
	disasters := m.disasterFunc(regionID).GetDisasters()

	// Internal disasters.
	pop := e.GetPopulation()
	if pop > 1000 {
		disasters = append(disasters, geo.DisDisease)
	}
	if pop > 10000 {
		disasters = append(disasters, geo.DisPlague)
	}

	// Check storage for famine (including manufactured ResFood, plants, and animals).
	storage := e.GetStorage()
	if storage != nil {
		foodCount := storage.GetResource(ResFood)
		for res, count := range storage.Resources {
			if res.Type == geo.ResourceTypePlant || res.Type == geo.ResourceTypeAnimal {
				foodCount += count
			}
		}
		if foodCount < pop/10 {
			disasters = append(disasters, geo.DisFamine)
		}
	}

	// Industry-specific disasters.
	if m.hasResourceAny(regionID, geo.ResourceTypeMetal) || m.hasResourceAny(regionID, geo.ResourceTypeGem) || m.hasResourceAny(regionID, geo.ResourceTypeStone) {
		disasters = append(disasters, geo.DisCaveIn)
	}

	// Biome-specific disasters.
	if m.GetRegTemperature(regionID) > 30 && m.Moisture.Values[regionID] < 0.1 {
		disasters = append(disasters, geo.DisSandstorm)
	}

	if len(disasters) == 0 {
		return
	}

	// 2. Pick a disaster deterministically using m.Rand.
	dis := disasters[m.Rand.Intn(len(disasters))]
	if dis == geo.DisNone {
		return
	}

	// 3. Apply mitigation, casualties, history, and migration.
	m.applyDisasterImpact(e, dis, 1.0, HistoryEventDisaster, "")
}

// applyDisasterImpact resolves casualties, infrastructure mitigation, unrest,
// historical event logging, and refugee migration for any disaster hitting e.
func (m *Civ) applyDisasterImpact(e peopleThing, dis geo.Disaster, severityScale float64, eventType, customHeadline string) {
	pop := e.GetPopulation()
	if pop <= 0 {
		return
	}
	regionID := e.GetRegionID()

	// Record disaster for reactive catastrophe-triggered storylets & patient conspiracies.
	m.RecentDisasters = append(m.RecentDisasters, DisasterRecord{
		Kind:     dis.Name,
		RegionID: regionID,
		Year:     m.Geo.Calendar.GetYear(),
	})
	if len(m.RecentDisasters) > 48 {
		m.RecentDisasters = m.RecentDisasters[len(m.RecentDisasters)-48:]
	}

	// Apply mitigation based on infrastructure.
	popLoss := dis.PopulationLoss * severityScale * (0.8 + m.Rand.Float64()*0.4)
	infra := e.GetInfrastructure()
	if infra != nil {
		for _, b := range infra.Buildings {
			switch b.Name {
			case "Aquaeduct":
				if dis.Name == geo.DisDrought.Name {
					popLoss *= 0.5
				}
			case "Granary":
				if dis.Name == geo.DisFamine.Name || dis.Name == geo.DisDrought.Name {
					popLoss *= 0.7
				}
			case "Walls":
				if dis.Name == geo.DisStorm.Name || dis.Name == geo.DisWildfire.Name || dis.Name == geo.DisCyclone.Name {
					popLoss *= 0.75
				}
			}
		}
	}
	// Apply mitigation from vernacular material culture (architecture, climate clothing, diet diversity).
	if cult := e.GetCulture(); cult != nil {
		if cult.Architecture != nil {
			popLoss *= cult.Architecture.DisasterMitigation(dis.Name)
		}
		if cult.Attire != nil {
			popLoss *= cult.Attire.DisasterMitigation(dis.Name)
		}
		if cult.Cuisine != nil {
			popLoss *= cult.Cuisine.DisasterMitigation(dis.Name)
		}
	}
	if popLoss > 0.65 {
		popLoss = 0.65
	}

	dead := int(math.Ceil(float64(pop) * popLoss))
	if dead > pop {
		dead = pop
	}
	remaining := pop - dead
	e.SetPopulation(remaining)
	if gov := e.GetGoverningPeople(); gov != nil {
		gov.Satisfaction.Add(-popLoss * 0.5)
	}

	msg := customHeadline
	if msg == "" {
		msg = fmt.Sprintf("A %s has struck %s, causing %d deaths.", dis.Name, e.String(), dead)
	} else {
		msg = fmt.Sprintf("%s, causing %d deaths.", msg, dead)
	}
	m.History.AddEvent(eventType, msg, e.Ref())

	// Check for migration on severe disasters.
	if popLoss > 0.1 && remaining > 100 && m.Rand.Intn(100) < 50 {
		migratePop := int(float64(remaining) * (m.Rand.Float64() * 0.3))
		if migratePop > 50 {
			e.SetPopulation(remaining - migratePop)
			newT := m.NewTribeWithCulture(regionID, migratePop, e.GetCulture())
			_ = newT
			m.History.AddEvent(eventType, fmt.Sprintf("Due to the %s, %d people have left %s to find a new home.", dis.Name, migratePop, e.String()), e.Ref())
		}
	}
}

// tickWeatherDisasters matches simulated synoptic storm strikes (cyclones,
// extratropical storms, blizzards) and severe regional droughts against all
// populated cities, settlements, and tribes, recording named historic events.
func (m *Civ) tickWeatherDisasters(summary geo.YearWeatherSummary) {
	if len(summary.StormStrikes) == 0 && len(summary.Droughts) == 0 {
		return
	}

	entities := make([]peopleThing, 0, len(m.Cities.Objects)+len(m.Settlements.Objects)+len(m.Tribes.Objects))
	for _, c := range m.Cities.Objects {
		if c.Population > 0 {
			entities = append(entities, c)
		}
	}
	for _, s := range m.Settlements.Objects {
		if s.Population > 0 {
			entities = append(entities, s)
		}
	}
	for _, t := range m.Tribes.Objects {
		if t.Population > 0 {
			entities = append(entities, t)
		}
	}
	if len(entities) == 0 {
		return
	}

	angDist := func(lat1, lon1, lat2, lon2 float64) float64 {
		dLat := lat1 - lat2
		dLon := lon1 - lon2
		for dLon > 180 {
			dLon -= 360
		}
		for dLon < -180 {
			dLon += 360
		}
		cosLat := math.Cos(0.5 * (lat1 + lat2) * math.Pi / 180.0)
		if cosLat < 0.15 {
			cosLat = 0.15
		}
		return math.Hypot(dLat, dLon*cosLat)
	}

	// 1. Resolve storm strikes (cyclones, extratropical storms, blizzards).
	for _, strike := range summary.StormStrikes {
		for _, e := range entities {
			r := e.GetRegionID()
			if r < 0 || r >= len(m.LatLon) || e.GetPopulation() <= 0 {
				continue
			}
			lat, lon := m.LatLon[r][0], m.LatLon[r][1]
			d := angDist(lat, lon, strike.Lat, strike.Lon)
			if d > strike.RadiusDeg {
				continue
			}
			proximity := math.Exp(-(d * d) / (strike.RadiusDeg * strike.RadiusDeg))
			severity := strike.Intensity * proximity

			var dis geo.Disaster
			var headline string
			switch strike.Kind {
			case geo.StormTropicalCyclone:
				dis = geo.DisCyclone
				headline = fmt.Sprintf("Category %d Tropical Cyclone %s struck %s", strike.Category, strike.StormName, e.String())
			case geo.StormBlizzard:
				dis = geo.DisBlizzard
				headline = fmt.Sprintf("Severe Blizzard %s swept across %s", strike.StormName, e.String())
			default:
				dis = geo.DisStorm
				headline = fmt.Sprintf("Storm %s battered %s", strike.StormName, e.String())
			}
			m.applyDisasterImpact(e, dis, severity, HistoryEventWeather, headline)
		}
	}

	// 2. Resolve severe regional drought catastrophes (~30% annual catastrophe chance
	//    on top of the ongoing crop-yield hit so prolonged droughts feel dramatic).
	for _, dr := range summary.Droughts {
		if dr.Severity < 0.50 {
			continue
		}
		for _, e := range entities {
			r := e.GetRegionID()
			if r < 0 || r >= len(m.LatLon) || e.GetPopulation() <= 0 {
				continue
			}
			d := angDist(m.LatLon[r][0], m.LatLon[r][1], dr.Lat, dr.Lon)
			if d > dr.RadiusDeg*0.85 {
				continue
			}
			if m.Rand.Float64() < 0.30 {
				headline := fmt.Sprintf("Prolonged drought parched %s", e.String())
				m.applyDisasterImpact(e, geo.DisDrought, dr.Severity, HistoryEventWeather, headline)
			}
		}
	}
}
