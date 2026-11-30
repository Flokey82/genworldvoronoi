package civ2

import (
	"testing"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestEconomyAndMagicModes(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2500
	gCfg.NumPlates = 12
	gCfg.NumVolcanoes = 6
	g, err := geo.NewGeo(303, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	// 1. MagicNone must keep all arcane/mythic systems completely off.
	cNoneCfg := NewCivConfig()
	cNoneCfg.NumCultures = 8
	cNoneCfg.NumCities = 12
	cNoneCfg.NumCityStates = 6
	cNoneCfg.NumEmpires = 2
	cNoneCfg.NumTribes = 4
	cNoneCfg.NumMiningTowns = 2
	cNoneCfg.NumMiningGemsTowns = 1
	cNoneCfg.NumQuarryTowns = 1
	cNoneCfg.NumFarmingTowns = 2
	cNoneCfg.NumTradingTowns = 2
	cNoneCfg.NumDesertOasis = 1
	cNoneCfg.MagicLevel = MagicNone

	cNone := NewCiv(g, cNoneCfg)
	cNone.SetBio(b)
	cNone.GenerateCivilization()
	noneYears, mythYears := 40, 80
	if testing.Short() {
		noneYears, mythYears = 15, 25
	}
	for yr := 0; yr < noneYears; yr++ {
		cNone.Tick()
		g.Calendar.TickYear()
	}
	if len(cNone.ArcaneOrders) != 0 || len(cNone.MythicThreats) != 0 {
		t.Fatalf("MagicNone should produce zero arcane orders/beasts, got orders=%d beasts=%d",
			len(cNone.ArcaneOrders), len(cNone.MythicThreats))
	}

	// 2. MagicMythic must evolve cultural ethos, specialties, arcane orders, and mythic threats.
	g2, _ := geo.NewGeo(303, gCfg)
	g2.GenerateGeology()
	b2 := bio.NewBio(g2, bio.NewBioConfig())
	b2.GenerateBiology()

	cMythCfg := *cNoneCfg
	cMythCfg.MagicLevel = MagicMythic
	cMyth := NewCiv(g2, &cMythCfg)
	cMyth.SetBio(b2)
	cMyth.GenerateCivilization()
	for yr := 0; yr < mythYears; yr++ {
		cMyth.Tick()
		g2.Calendar.TickYear()
	}

	var withEthos, withSpec, withArcane int
	for _, cult := range cMyth.Cultures.Objects {
		if len(cult.Ethos) > 0 {
			withEthos++
		}
		if len(cult.Specialties) > 0 {
			withSpec++
		}
		if cult.ArcaneSchool != "" {
			withArcane++
		}
	}
	if withEthos == 0 || withSpec == 0 {
		t.Fatalf("expected cultures to develop ethos (%d) and specialties (%d)", withEthos, withSpec)
	}
	if len(cMyth.ArcaneOrders) == 0 || withArcane == 0 {
		t.Fatalf("expected MagicMythic to establish arcane schools (%d) and orders (%d)", withArcane, len(cMyth.ArcaneOrders))
	}
	t.Logf("80-yr MagicMythic summary: cultures(ethos=%d, spec=%d, arcane=%d), orders=%d, mythicThreats=%d, tradeLeagues=%d, wonders=%d, artifacts=%d",
		withEthos, withSpec, withArcane, len(cMyth.ArcaneOrders), len(cMyth.MythicThreats), len(cMyth.TradeLeagues), len(cMyth.Wonders), len(cMyth.Artifacts))
}
