package civ2

import (
	"fmt"
	"math"

	"github.com/Flokey82/genbiome"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func (m *Civ) handleProduction(r int, s *Storage, pop int, origin fmt.Stringer) {
	biome := m.Geo.GetRegWhittakerModBiome(r)
	precipitation := m.Geo.Rainfall.GetValues()[r] * geo.MaxPrecipitation * 100
	steepness := m.Geo.Steepness.GetValues()[r]
	temp := m.GetRegTemperature(r)

	// Suitability for gathering.
	gatheringScore := 0.2 + 0.8*(1.0-steepness)*(math.Min(precipitation, 1000)/1000)*math.Max(0, math.Min(temp/30, 1.0))
	if biome == genbiome.WhittakerModBiomeSnow || biome == genbiome.WhittakerModBiomeSubtropicalDesert {
		gatheringScore *= 0.5
	}

	// Suitability for hunting.
	huntingScore := 0.4 + 0.6*(1.0-steepness)*(math.Min(precipitation, 1000)/1000)*math.Max(0, math.Min(temp/30, 1.0))
	if biome == genbiome.WhittakerModBiomeTemperateRainforest || biome == genbiome.WhittakerModBiomeTropicalRainforest {
		huntingScore *= 0.5
	}

	// Apply weather-driven harvest modifier (droughts, cloud-modulated sunlight, ENSO).
	harvestMult := m.Geo.GetHarvestMultiplier(r)
	if pe, ok := origin.(peopleThing); ok {
		if infra := pe.GetInfrastructure(); infra != nil && harvestMult < 1.0 {
			for _, b := range infra.Buildings {
				if b.Name == "Aquaeduct" {
					// Irrigation halves drought-induced crop loss.
					harvestMult = 1.0 - (1.0-harvestMult)*0.5
					break
				}
			}
		}
		// Record significant crop failures during regional droughts for historical tracking.
		if harvestMult < 0.62 && pop >= 200 && m.Geo.GetDroughtSeverity(r) >= 0.40 {
			m.History.AddEvent(HistoryEventWeather,
				fmt.Sprintf("Severe drought caused crop failure in %s (harvest fell to %d%% of normal).", origin.String(), int(harvestMult*100)),
				pe.Ref())
		}
	}

	// Production rates.
	foodHunting := float64(pop) * 0.5 * huntingScore * 5.0 * (0.6 + 0.4*harvestMult)
	foodGathering := float64(pop) * 0.9 * gatheringScore * 3.0 * harvestMult

	s.AddResource(ResFood, int(foodHunting+foodGathering))
	s.AddResource(ResLeather, int(foodHunting*0.2))

	// Raw resources from the region.
	res := m.getResources(r, true)
	s.AddResources(res)
}

func (m *Civ) handleConsumption(e peopleThing, s *Storage, pop int) {
	if s == nil || pop <= 0 {
		return
	}
	gov := e.GetGoverningPeople()

	// Feed people.
	foodNeeded := pop
	if !s.RemoveResource(ResFood, foodNeeded) {
		avail := s.GetResource(ResFood)
		if avail > 0 {
			s.RemoveResource(ResFood, avail)
		}
		// Famine: lose up to 5% of unfed population and lower satisfaction.
		unfed := foodNeeded - avail
		deaths := unfed / 20
		if deaths > 0 {
			newPop := max(0, pop-deaths)
			e.SetPopulation(newPop)
			pop = newPop
			if r := e.GetRegionID(); r >= 0 && m.Geo.GetDroughtSeverity(r) >= 0.35 {
				m.History.AddEvent(HistoryEventDisaster,
					fmt.Sprintf("Famine brought on by drought claimed %d lives in %s.", deaths, e.String()),
					e.Ref())
			}
		}
		if gov != nil {
			gov.Satisfaction.Add(-0.08)
		}
	} else if gov != nil {
		// Well-fed population gradually recovers satisfaction.
		gov.Satisfaction.Add(0.02)
	}

	// Fuel (wood).
	fuelNeeded := pop / 2
	if fuelNeeded > 0 && !s.TakeNOfType(geo.ResourceTypeWood, fuelNeeded) {
		if gov != nil {
			gov.Satisfaction.Add(-0.03)
		}
	}
}
