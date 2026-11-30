package civ2

import (
	"strings"
	"testing"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
)

func TestVernacularMaterialCulture(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2500
	gCfg.NumPlates = 12
	gCfg.NumVolcanoes = 6
	g, err := geo.NewGeo(202, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	b := bio.NewBio(g, bio.NewBioConfig())
	b.GenerateBiology()

	cCfg := NewCivConfig()
	cCfg.NumCultures = 8
	cCfg.NumCities = 12
	cCfg.NumCityStates = 6
	cCfg.NumEmpires = 2
	cCfg.NumTribes = 4
	cCfg.NumMiningTowns = 2
	cCfg.NumMiningGemsTowns = 1
	cCfg.NumQuarryTowns = 1
	cCfg.NumFarmingTowns = 2
	cCfg.NumTradingTowns = 2
	cCfg.NumDesertOasis = 1

	c := NewCiv(g, cCfg)
	c.SetBio(b)
	c.GenerateCivilization()

	if len(c.Cultures.Objects) == 0 {
		t.Fatalf("expected cultures to be generated")
	}

	climatesSeen := make(map[ClimateClass]int)
	for _, cult := range c.Cultures.Objects {
		if cult.Architecture == nil {
			t.Fatalf("culture %s missing VernacularArchitecture", cult.Name)
		}
		if cult.Attire == nil {
			t.Fatalf("culture %s missing CulturalAttire", cult.Name)
		}
		if cult.Cuisine == nil {
			t.Fatalf("culture %s missing CulturalCuisine", cult.Name)
		}
		svg := cult.Architecture.RenderFacadeSVG()
		if !strings.HasPrefix(svg, "<svg") || !strings.HasSuffix(svg, "</svg>") {
			t.Fatalf("invalid facade SVG for culture %s", cult.Name)
		}
		if len(cult.Cuisine.Dishes) < 4 {
			t.Fatalf("expected >=4 traditional dishes for %s, got %d", cult.Name, len(cult.Cuisine.Dishes))
		}
		if len(cult.Cuisine.SignatureDrinks) == 0 {
			t.Fatalf("expected signature drinks for %s", cult.Name)
		}
		if cult.Attire.PrimaryDye.Hex == "" {
			t.Fatalf("expected natural dye hex for %s", cult.Name)
		}
		climatesSeen[cult.Architecture.Climate]++
	}

	// Verify culinary fusion between two distinct cultures works cleanly.
	if len(c.Cultures.Objects) >= 2 {
		c0, c1 := c.Cultures.Objects[0], c.Cultures.Objects[1]
		var r1 []int
		for r, cid := range c.Cultures.Regions {
			if cid == c1.ID {
				r1 = append(r1, r)
			}
		}
		eco1 := b.GetRegionalEcology(r1)
		_ = c0.Cuisine.EvolveFusionDish(c0.Name, c1.Name, eco1)
	}

	// Log a rich sample culture so we can inspect generated flavor directly!
	sample := c.Cultures.Objects[0]
	t.Logf("Sample Culture: %s (%s)", sample.Name, sample.Architecture.Climate)
	t.Logf("  Architecture: %s", sample.Architecture.Description())
	t.Logf("  Everyday Dress: %s (Primary dye: %s %s)", sample.Attire.EverydayDress, sample.Attire.PrimaryDye.Name, sample.Attire.PrimaryDye.Hex)
	t.Logf("  Feast Dish: %s | Drink: %s", sample.Cuisine.FeastDish(), sample.Cuisine.SignatureDrinkName())
	t.Logf("  Climates represented: %v", climatesSeen)

	// Verify upgraded city flavor text includes climate, live weather, and vernacular culture.
	if len(c.Cities.Objects) > 0 {
		flavor := c.GenerateCityFlavorText(c.Cities.Objects[0])
		if !strings.Contains(flavor, "°C") || !strings.Contains(flavor, "Current weather:") {
			t.Fatalf("expected climate temperature and live weather in city flavor text, got:\n%s", flavor)
		}
		if !strings.Contains(flavor, "skyline") || !strings.Contains(flavor, "Locals wear") {
			t.Fatalf("expected vernacular architecture and clothing in city flavor text, got:\n%s", flavor)
		}
		t.Logf("Sample City Flavor Text:\n%s", flavor)
	}
}

func TestFamilyInheritanceAndHeirloomProvenance(t *testing.T) {
	gCfg := geo.NewGeoConfig()
	gCfg.NumPoints = 2000
	gCfg.NumPlates = 10
	gCfg.NumVolcanoes = 4
	g, err := geo.NewGeo(404, gCfg)
	if err != nil {
		t.Fatalf("NewGeo: %v", err)
	}
	g.GenerateGeology()

	cCfg := NewCivConfig()
	cCfg.NumCultures = 4
	cCfg.NumCities = 6
	cCfg.NumCityStates = 2
	cCfg.NumEmpires = 1
	cCfg.NumTribes = 2
	cCfg.NumMiningTowns = 1
	cCfg.NumMiningGemsTowns = 0
	cCfg.NumQuarryTowns = 0
	cCfg.NumFarmingTowns = 1
	cCfg.NumTradingTowns = 0
	cCfg.NumDesertOasis = 0

	c := NewCiv(g, cCfg)
	c.GenerateCivilization()

	// Create a married couple with a legendary heirloom and verify childbirth + inheritance!
	cult := c.Cultures.Objects[0]
	mom := c.newRandomPersonAt(cult.ID, cult, GenderFemale, nil)
	mom.Age = 24
	mom.Birth.Year = int(g.Calendar.GetYear()) - 24
	dad := c.newRandomPersonAt(cult.ID, cult, GenderMale, nil)
	dad.Age = 26
	dad.Birth.Year = int(g.Calendar.GetYear()) - 26
	mom.Spouse = dad
	dad.Spouse = mom

	art := c.createLegendaryArtifact(mom, ArtifactKindRing, "Dawn-Signet", "burnished gold", 0, "the founding", "")
	mom.addArtifact(c, art)
	mom.Gold = 150.0

	// Trigger pregnancy & advance 1 year so child is born.
	mom.newPersonPregnancy(c.getNextPersonID(), dad)
	child := c.tickPersonPregnancy(mom, 365)
	if child == nil || child.Mother != mom || child.Father != dad {
		t.Fatalf("expected child born to mom & dad with genetic parents wired")
	}
	if _, ok := c.Archive.GetPerson(child.ID); !ok {
		t.Fatalf("expected newborn child to be immediately archived")
	}

	// Kill mom and verify heirloom + gold transfer with "inherited" provenance!
	c.killPerson(mom, "old age")
	inherited := false
	for _, oh := range art.OwnerHistory {
		if oh.How == "inherited" {
			inherited = true
			break
		}
	}
	if !inherited {
		t.Fatalf("expected Artifact.OwnerHistory to record 'inherited' transfer, got %+v", art.OwnerHistory)
	}
	if dad.Gold+child.Gold < 140.0 {
		t.Fatalf("expected gold inheritance to spouse/child, got dad=%.1f child=%.1f", dad.Gold, child.Gold)
	}
}
