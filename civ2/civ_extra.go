package civ2

import (
	"log"
	"github.com/Flokey82/go_gens/genlanguage"
	"github.com/Flokey82/go_gens/genreligion"
)

func (m *Civ) placeNCultures(n int) {
	elevs := m.Elevation.GetValues()
	placed := 0
	for attempts := 0; placed < n && attempts < n*20; attempts++ {
		r := m.Rand.Intn(m.Geo.NumRegions)
		if elevs[r] <= 0 || m.Cultures.GetIDAt(r) != -1 {
			continue
		}
		lang := genlanguage.GenLanguage(int64(m.getNextFactionID()))
		m.newCulture(r, lang, m.cultureFunc(r))
		placed++
	}
}

func (m *Civ) placeSpecializedCities(pop int) {
	m.placeNCitiesOfType(m.NumFarmingTowns, CityTypeFarming, pop)
	m.placeNCitiesOfType(m.NumDesertOasis, CityTypeDesertOasis, pop)
	m.placeNCitiesOfType(m.NumMiningTowns, CityTypeMining, pop)
	m.placeNCitiesOfType(m.NumMiningGemsTowns, CityTypeMiningGems, pop)
	m.placeNCitiesOfType(m.NumQuarryTowns, CityTypeQuarry, pop)
	m.placeNCitiesOfType(m.NumTradingTowns, CityTypeTrading, pop)
}

func (m *Civ) placeNCitiesOfType(n int, cType CityType, pop int) {
	if n <= 0 {
		return
	}
	fitFn := cType.GetFitnessFunction(m)
	if fitFn == nil {
		return
	}
	seedFn := cType.GetDistanceSeedFunc(m)
	stopRegs := make(map[int]bool)
	regDist := m.AssignDistanceField(seedFn(), stopRegs)

	placed := 0
	for i := 0; i < n; i++ {
		scores := m.CalcCityScoreWithDistanceField(func(r int) float64 {
			if m.Cities.GetIDAt(r) != -1 {
				return -1.0
			}
			return fitFn(r)
		}, regDist)
		bestScore := 0.0
		bestRegion := -1
		for r, s := range scores {
			if s > bestScore {
				bestScore = s
				bestRegion = r
			}
		}
		if bestRegion == -1 {
			break
		}
		culture := m.GetCulture(bestRegion)
		if culture == nil {
			lang := genlanguage.GenLanguage(int64(m.getNextFactionID()))
			culture = m.newCulture(bestRegion, lang, m.cultureFunc(bestRegion))
		}
		m.NewSpecializedCity(bestRegion, pop, culture, cType)
		regDist = m.UpdateDistanceField(regDist, seedFn(), stopRegs)
		placed++
	}
	log.Printf("Placed %d %s cities", placed, cType)
}

func (m *Civ) placeNOrganizedReligions(n int) {
	cities := m.Cities.Objects
	for i := 0; i < n && i < len(cities); i++ {
		m.genOrganizedReligion(cities[i])
	}
}

func (m *Civ) genOrganizedReligion(c *City) *Religion {
	return m.placeReligionAt(c.ID, -1, genreligion.GroupOrganized, c.Culture, nil)
}
