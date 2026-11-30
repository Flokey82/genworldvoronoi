package bio

import (
	"testing"

	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestProceduralEcologyCoverage(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2500
	gCfg.NumPlates = 12
	gCfg.NumVolcanoes = 6

	g, err := geo.NewGeo(101, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	bCfg := NewBioConfig()
	bCfg.EnableRandomSpecies = true
	bCfg.NumSpecies = 72
	b := NewBio(g, bCfg)
	b.GenerateBiology()

	var floraCount, faunaCount, fungiCount, proceduralCount int
	var hasFiber, hasWoolOrFur, hasDye, hasFungus, hasPoison, hasSpice bool
	for _, s := range b.Species.Objects {
		if s.Procedural {
			proceduralCount++
		}
		switch s.Kingdom {
		case SpeciesKingdomFlora:
			floraCount++
		case SpeciesKingdomFauna:
			faunaCount++
		case SpeciesKingdomFunga:
			fungiCount++
		}
		if s.Traits.Has(TraitPlantFiber) {
			hasFiber = true
		}
		if s.Traits.Has(TraitWool) || s.Traits.Has(TraitFur) {
			hasWoolOrFur = true
		}
		if s.Traits.Has(TraitDye) && s.DyeHex != "" {
			hasDye = true
		}
		if s.Traits.Has(TraitEdibleFungus) {
			hasFungus = true
		}
		if s.Traits.Has(TraitPoisonous) {
			hasPoison = true
		}
		if s.Traits.Has(TraitSpice) {
			hasSpice = true
		}
	}

	if proceduralCount < 25 {
		t.Fatalf("expected >=25 procedural species, got %d", proceduralCount)
	}
	if floraCount == 0 || faunaCount == 0 || fungiCount < 3 {
		t.Fatalf("expected balanced kingdoms (flora=%d fauna=%d fungi=%d)", floraCount, faunaCount, fungiCount)
	}
	if !hasFiber || !hasWoolOrFur || !hasDye || !hasFungus || !hasPoison || !hasSpice {
		t.Fatalf("missing expected ecological traits: fiber=%v wool/fur=%v dye=%v fungus=%v poison=%v spice=%v",
			hasFiber, hasWoolOrFur, hasDye, hasFungus, hasPoison, hasSpice)
	}

	// Verify regional ecology returns ranked local species for land regions.
	var landRegions []int
	for r := 0; r < g.SphereMesh.NumRegions && len(landRegions) < 60; r++ {
		if g.Elevation.Values[r] > 0 {
			landRegions = append(landRegions, r)
		}
	}
	eco := b.GetRegionalEcology(landRegions)
	if len(eco.Grains)+len(eco.Tubers)+len(eco.Meats)+len(eco.EdibleFungi) == 0 {
		t.Fatalf("expected edible local species in RegionalEcology")
	}

	summaries := b.GetSpeciesSummaries("funga")
	if len(summaries) < 3 {
		t.Fatalf("expected >=3 fungal species summaries, got %d", len(summaries))
	}
	t.Logf("Generated %d total species (%d procedural: flora=%d fauna=%d fungi=%d); sample mushroom: %s (%v)",
		len(b.Species.Objects), proceduralCount, floraCount, faunaCount, fungiCount, summaries[0].Name, summaries[0].Traits)
}
