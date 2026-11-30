package civ2

import (
	"strings"
	"testing"

	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestWeatherCropFailureAndStormArchive(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2000
	gCfg.NumPlates = 12
	gCfg.NumVolcanoes = 2
	g, err := geo.NewGeo(12345, gCfg)
	if err != nil {
		t.Fatal(err)
	}
	g.GenerateGeology()

	cCfg := NewCivConfig()
	cCfg.NumCities = 5
	cCfg.NumCityStates = 0
	cCfg.NumEmpires = 0
	cCfg.NumTribes = 3
	cCfg.NumCultures = 2
	cCfg.SeedEntities = true

	c := NewCiv(g, cCfg)
	c.GenerateCivilization()
	if len(c.Cities.Objects) == 0 {
		t.Fatal("expected seeded cities")
	}

	city := c.Cities.Objects[0]
	lat, lon := g.LatLon[city.ID][0], g.LatLon[city.ID][1]

	// 1. Compare food production with and without a severe drought directly over the city.
	g.Weather.Droughts = nil
	sClear := NewStorage()
	c.handleProduction(city.ID, sClear, city.Population, city)
	foodClear := sClear.GetResource(ResFood)

	g.Weather.Droughts = []*geo.DroughtZone{{
		ID:        1,
		Name:      "GreatDrought",
		Lat:       lat,
		Lon:       lon,
		RadiusDeg: 10.0,
		Severity:  0.80,
		DaysLeft:  365,
	}}
	sDrought := NewStorage()
	c.handleProduction(city.ID, sDrought, city.Population, city)
	foodDrought := sDrought.GetResource(ResFood)

	t.Logf("City %s food production: normal=%d vs drought=%d", city.Name, foodClear, foodDrought)
	if foodDrought >= foodClear {
		t.Errorf("expected drought to cut food harvest: drought=%d >= normal=%d", foodDrought, foodClear)
	}

	// Verify crop failure event was recorded in History & Archive.
	weatherEvents := c.Archive.SearchEvents(EventQuery{Type: HistoryEventWeather})
	foundCropFail := false
	for _, ev := range weatherEvents {
		if strings.Contains(ev.Message, "crop failure") {
			foundCropFail = true
			break
		}
	}
	if !foundCropFail {
		t.Errorf("expected crop failure event in Archive, got %d weather events", len(weatherEvents))
	}

	// 2. Strike the city with a named Category 4 Tropical Cyclone and Severe Blizzard.
	popBefore := city.Population
	summary := geo.YearWeatherSummary{
		Year: 42,
		StormStrikes: []geo.StormStrike{
			{
				StormID:   10,
				StormName: "Vaelor",
				Kind:      geo.StormTropicalCyclone,
				Category:  4,
				Lat:       lat,
				Lon:       lon,
				RadiusDeg: 6.0,
				Intensity: 0.85,
				DayOfYear: 210,
			},
			{
				StormID:   11,
				StormName: "Korin",
				Kind:      geo.StormBlizzard,
				Category:  3,
				Lat:       lat,
				Lon:       lon,
				RadiusDeg: 7.0,
				Intensity: 0.65,
				DayOfYear: 15,
			},
		},
	}
	c.tickWeatherDisasters(summary)

	if city.Population >= popBefore {
		t.Errorf("expected storm strikes to cause casualties: popBefore=%d popAfter=%d", popBefore, city.Population)
	}

	events := c.Archive.SearchEvents(EventQuery{Type: HistoryEventWeather})
	var foundCyclone, foundBlizzard bool
	for _, ev := range events {
		if strings.Contains(ev.Message, "Cyclone Vaelor") {
			foundCyclone = true
		}
		if strings.Contains(ev.Message, "Blizzard Korin") {
			foundBlizzard = true
		}
	}
	if !foundCyclone || !foundBlizzard {
		t.Errorf("expected both Cyclone Vaelor (%v) and Blizzard Korin (%v) in Archive", foundCyclone, foundBlizzard)
	}

	// 3. Run 5 yearly ticks end-to-end to confirm stability.
	for i := 0; i < 5; i++ {
		c.Tick()
	}
}
