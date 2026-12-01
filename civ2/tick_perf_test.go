package civ2

import (
	"testing"
	"time"

	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestCivTickProfile(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping tick profile in short mode")
	}
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 50000
	g, err := geo.NewGeo(12345, gCfg)
	if err != nil {
		t.Fatal(err)
	}
	g.GenerateGeology()

	cCfg := NewCivConfig()
	cCfg.NumCities = 30
	cCfg.NumCityStates = 12
	cCfg.NumEmpires = 4
	cCfg.NumTribes = 0
	cCfg.NumFarmingTowns = 8
	cCfg.NumMiningTowns = 8
	cCfg.NumMiningGemsTowns = 4
	cCfg.NumQuarryTowns = 4
	cCfg.NumTradingTowns = 4
	cCfg.NumDesertOasis = 4

	tGen := time.Now()
	c := NewCiv(g, cCfg)
	c.GenerateCivilization()
	t.Logf("GenerateCivilization (50k): %v", time.Since(tGen))

	var dWeather, dTribes, dSettle, dCities, dWDis, dCS, dEmp, dRel, dCult, dPeople, dTrade, dRest time.Duration
	const years = 10
	for y := 0; y < years; y++ {
		nDays := 365
		s := time.Now()
		ws := c.Geo.SimulateYearWeather()
		dWeather += time.Since(s)

		s = time.Now()
		c.tickTribes(nDays)
		dTribes += time.Since(s)

		s = time.Now()
		c.tickSettlements(nDays)
		dSettle += time.Since(s)

		s = time.Now()
		c.tickCities(nDays)
		dCities += time.Since(s)

		s = time.Now()
		c.tickWeatherDisasters(ws)
		dWDis += time.Since(s)

		s = time.Now()
		c.tickCityStates(nDays)
		dCS += time.Since(s)

		s = time.Now()
		c.tickEmpires(nDays)
		dEmp += time.Since(s)

		s = time.Now()
		c.tickReligions(nDays)
		dRel += time.Since(s)

		s = time.Now()
		c.tickCultures(nDays)
		dCult += time.Since(s)

		s = time.Now()
		c.tickPeople(nDays)
		dPeople += time.Since(s)

		s = time.Now()
		c.tickTrade(nDays)
		c.tickEconomicPowers()
		dTrade += time.Since(s)

		s = time.Now()
		c.tickMagic()
		c.tickDrama()
		c.tickCourts()
		c.tickIntrigue()
		c.tickDynasties()
		c.tickRuinsAndExpeditions()
		c.tickPlagues()
		c.tickFestivals()
		c.tickFolklore()
		c.tickStorylets()
		c.tickGOAP()
		c.Archive.SyncWorldState(c)
		c.syncPopulation()
		dRest += time.Since(s)

		c.Geo.Calendar.TickYear()
	}
	total := dWeather + dTribes + dSettle + dCities + dWDis + dCS + dEmp + dRel + dCult + dPeople + dTrade + dRest
	t.Logf("10-year Tick total (50k): %v (%.1f ms/yr)", total, float64(total.Milliseconds())/years)
	t.Logf("  weather=%v tribes=%v settle=%v cities=%v wDis=%v", dWeather, dTribes, dSettle, dCities, dWDis)
	t.Logf("  cityStates=%v empires=%v religions=%v cultures=%v", dCS, dEmp, dRel, dCult)
	t.Logf("  people=%v trade+econ=%v rest=%v", dPeople, dTrade, dRest)
}
