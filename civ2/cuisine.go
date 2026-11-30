package civ2

import (
	"fmt"
	"math"
	"math/rand"
	"strings"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/go_gens/genfood"
)

// TraditionalDish represents a named dish rooted in a culture's local species,
// cooking techniques, climate preservation, or trade fusion.
type TraditionalDish struct {
	Name          string   `json:"name"`
	Role          string   `json:"role"` // "Everyday Staple", "Tavern Favorite", "Seasonal Preserve", "Ceremonial Feast", "Trade Fusion"
	Description   string   `json:"description"`
	Ingredients   []string `json:"ingredients"`
	Preparation   string   `json:"preparation"`
	FlavorProfile string   `json:"flavor_profile"`
	OriginNote    string   `json:"origin_note,omitempty"`
}

// TraditionalDrink represents a regional fermented or infused beverage.
type TraditionalDrink struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"` // "Ale", "Wine", "Mead", "Cordial", "Tea", "Fermented Milk"
	BaseSpecies string `json:"base_species"`
	Description string `json:"description"`
}

// CulturalCuisine captures a culture's foodstuffs, preservation methods, drinks,
// traditional dishes, and discovered local poisons/medicines.
type CulturalCuisine struct {
	Climate             ClimateClass       `json:"climate"`
	StapleFoodstuffs    []string           `json:"staple_foodstuffs"`
	PreservationMethods []string           `json:"preservation_methods"`
	SignatureDrinks     []TraditionalDrink `json:"signature_drinks"`
	Dishes              []TraditionalDish  `json:"dishes"`
	KnownPoisons        []string           `json:"known_poisons,omitempty"`
	KnownMedicinals     []string           `json:"known_medicinals,omitempty"`
	SourceSpecies       []string           `json:"source_species,omitempty"`
	DietDiversity       float64            `json:"diet_diversity"`
	FamineResilience    float64            `json:"famine_resilience"`
}

// FeastDish returns the culture's flagship ceremonial feast dish name (for stories & banquets).
func (cc *CulturalCuisine) FeastDish() string {
	if cc == nil || len(cc.Dishes) == 0 {
		return "roasted hearth stew"
	}
	for _, d := range cc.Dishes {
		if d.Role == "Ceremonial Feast" {
			return d.Name
		}
	}
	return cc.Dishes[0].Name
}

// SignatureDrinkName returns the primary regional drink name.
func (cc *CulturalCuisine) SignatureDrinkName() string {
	if cc == nil || len(cc.SignatureDrinks) == 0 {
		return "spiced ale"
	}
	return cc.SignatureDrinks[0].Name
}

// DisasterMitigation returns a casualty multiplier in [0.70, 1.0] for famine/drought.
func (cc *CulturalCuisine) DisasterMitigation(disName string) float64 {
	if cc == nil {
		return 1.0
	}
	if disName == geo.DisFamine.Name || disName == geo.DisDrought.Name {
		res := cc.FamineResilience
		if res > 0.30 {
			res = 0.30
		}
		return 1.0 - res
	}
	return 1.0
}

// GenerateCulturalCuisine creates foodstuffs, climate-shaped preservation methods,
// beverages, and named traditional dishes directly from local flora, fauna, and fungi,
// integrating cooking methods from go_gens/genfood.
func (m *Civ) GenerateCulturalCuisine(c *Culture, regions []int, eco *bio.RegionalEcology) *CulturalCuisine {
	if len(regions) == 0 {
		regions = []int{c.ID}
	}
	rng := rand.New(rand.NewSource(m.Seed ^ int64(c.ID*6151+93)))
	climate := m.ClassifyRegionClimate(c.ID)

	usedSp := make(map[string]bool)
	var sourceSpecies []string
	useSp := func(list []*bio.Species, idx int, fallback string) (string, string) {
		if len(list) == 0 {
			return fallback, "savory"
		}
		sp := list[idx%len(list)]
		if !usedSp[sp.Name] {
			usedSp[sp.Name] = true
			sourceSpecies = append(sourceSpecies, sp.Name)
		}
		flav := sp.FlavorProfile
		if flav == "" {
			flav = "savory"
		}
		return sp.Name, flav
	}

	var (
		grain, grainFlav     = "Wild Barley", "nutty"
		tuber, tuberFlav     = "Earth Yam", "earthy"
		meat, meatFlav       = "Highland Ram", "savory"
		seafood, seaFlav     = "", ""
		dairy, _             = "", ""
		mushroom, mushFlav   = "", ""
		fruit, fruitFlav     = "Wild Plum", "tart"
		spice, spiceFlav     = "", ""
		herb, _              = "Mountain Sage", "aromatic"
		sweetener, _         = "", ""
		fermenter            = ""
		hasGrain, hasSeafood bool
		hasDairy, hasFungi   bool
		hasSpice, hasFruit   bool
	)

	if eco != nil {
		if len(eco.Grains) > 0 {
			grain, grainFlav = useSp(eco.Grains, 0, grain)
			hasGrain = true
		}
		if len(eco.Tubers) > 0 {
			tuber, tuberFlav = useSp(eco.Tubers, 0, tuber)
		}
		if len(eco.Meats) > 0 {
			meat, meatFlav = useSp(eco.Meats, 0, meat)
		}
		if len(eco.Seafood) > 0 {
			seafood, seaFlav = useSp(eco.Seafood, 0, "")
			hasSeafood = true
		}
		if len(eco.Dairy) > 0 {
			dairy, _ = useSp(eco.Dairy, 0, "")
			hasDairy = true
		}
		if len(eco.EdibleFungi) > 0 {
			mushroom, mushFlav = useSp(eco.EdibleFungi, 0, "")
			hasFungi = true
		}
		if len(eco.Fruits) > 0 {
			fruit, fruitFlav = useSp(eco.Fruits, 0, fruit)
			hasFruit = true
		}
		if len(eco.Spices) > 0 {
			spice, spiceFlav = useSp(eco.Spices, 0, "")
			hasSpice = true
		}
		if len(eco.Herbs) > 0 {
			herb, _ = useSp(eco.Herbs, 0, herb)
		}
		if len(eco.Sweeteners) > 0 {
			sweetener, _ = useSp(eco.Sweeteners, 0, "")
		}
		if len(eco.Fermenters) > 0 {
			fermenter, _ = useSp(eco.Fermenters, 0, "")
		}
	}

	// Climate-adapted preservation & preparation methods from genfood.
	var preserves []string
	var primaryPrep, feastPrep, preservePrep string
	switch climate {
	case ClimateHotArid:
		preserves = []string{genfood.MethodDried, genfood.MethodCured, genfood.MethodPreserved}
		primaryPrep = genfood.MethodBaked
		feastPrep = genfood.MethodSlowRoasted
		preservePrep = genfood.MethodDried
	case ClimateHotHumid:
		preserves = []string{genfood.MethodPickled, genfood.MethodCurried, genfood.MethodSmoked}
		primaryPrep = genfood.MethodSteamed
		feastPrep = genfood.MethodCurried
		preservePrep = genfood.MethodPickled
	case ClimateColdSubpolar:
		preserves = []string{genfood.MethodSmoked, genfood.MethodCured, genfood.MethodFrozen}
		primaryPrep = genfood.MethodStewed
		feastPrep = genfood.MethodRoasted
		preservePrep = genfood.MethodSmoked
	case ClimateMediterranean:
		preserves = []string{genfood.MethodCured, genfood.MethodDried, genfood.MethodPickled}
		primaryPrep = genfood.MethodGrilled
		feastPrep = genfood.MethodRoasted
		preservePrep = genfood.MethodCured
	default:
		preserves = []string{genfood.MethodSmoked, genfood.MethodPickled, genfood.MethodPreserved}
		primaryPrep = genfood.MethodStewed
		feastPrep = genfood.MethodRoasted
		preservePrep = genfood.MethodSmoked
	}

	// Build staple foodstuffs list.
	var staples []string
	if hasGrain {
		switch climate {
		case ClimateHotArid, ClimateMediterranean:
			staples = append(staples, fmt.Sprintf("Hearth-baked %s flatbreads", grain))
		case ClimateHotHumid:
			staples = append(staples, fmt.Sprintf("Steamed %s bowls", grain))
		default:
			staples = append(staples, fmt.Sprintf("Dense %s loaves & winter porridge", grain))
		}
	} else {
		staples = append(staples, fmt.Sprintf("Mashed %s cakes", tuber))
	}
	if hasSeafood {
		staples = append(staples, fmt.Sprintf("%s %s", strings.Title(preservePrep), seafood))
	}
	if hasDairy {
		staples = append(staples, fmt.Sprintf("Aged %s cheese & cultured butter", dairy))
	}
	if hasFungi {
		staples = append(staples, fmt.Sprintf("Foraged %s broths & dried caps", mushroom))
	}
	if hasFruit {
		staples = append(staples, fmt.Sprintf("Preserved %s compotes", fruit))
	}

	// Build 4 named traditional dishes.
	var dishes []TraditionalDish

	// 1. Everyday Staple Dish
	if hasSeafood && (c.Type == CultureTypeNaval || rng.Float64() < 0.55) {
		seasoning := herb
		if hasSpice {
			seasoning = spice
		}
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("%s %s over %s", titleWord(primaryPrep), seafood, grain),
			Role:          "Everyday Staple",
			Description:   fmt.Sprintf("A %s daily meal of %s %s laid atop warm %s seasoned with %s.", seaFlav, primaryPrep, strings.ToLower(seafood), strings.ToLower(grain), strings.ToLower(seasoning)),
			Ingredients:   []string{seafood, grain, seasoning},
			Preparation:   primaryPrep,
			FlavorProfile: seaFlav,
		})
	} else if hasFungi {
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("%s %s & %s Potage", titleWord(primaryPrep), mushroom, tuber),
			Role:          "Everyday Staple",
			Description:   fmt.Sprintf("Hearty %s broth simmering %s %s with %s and crushed %s.", mushFlav, primaryPrep, strings.ToLower(mushroom), strings.ToLower(tuber), strings.ToLower(herb)),
			Ingredients:   []string{mushroom, tuber, herb},
			Preparation:   primaryPrep,
			FlavorProfile: mushFlav,
		})
	} else {
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("%s %s Flatbread with %s", titleWord(primaryPrep), grain, herb),
			Role:          "Everyday Staple",
			Description:   fmt.Sprintf("Warm, %s %s %s folded around roasted %s and %s.", grainFlav, primaryPrep, strings.ToLower(grain), strings.ToLower(tuber), strings.ToLower(herb)),
			Ingredients:   []string{grain, tuber, herb},
			Preparation:   primaryPrep,
			FlavorProfile: grainFlav,
		})
	}

	// 2. Tavern / Street Favorite
	if hasFungi && hasDairy {
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("Seared %s & %s Curd Skillet", mushroom, dairy),
			Role:          "Tavern Favorite",
			Description:   fmt.Sprintf("Sizzling %s tossed in melted %s curds and fragrant %s, mopped up with %s.", strings.ToLower(mushroom), strings.ToLower(dairy), strings.ToLower(herb), strings.ToLower(grain)),
			Ingredients:   []string{mushroom, dairy, herb, grain},
			Preparation:   genfood.MethodFried,
			FlavorProfile: "savory & creamy",
		})
	} else if hasSpice {
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("%s-Spiced %s Skewers", spice, meat),
			Role:          "Tavern Favorite",
			Description:   fmt.Sprintf("Flame-grilled %s rubbed in %s %s and served with %s relish.", strings.ToLower(meat), spiceFlav, strings.ToLower(spice), strings.ToLower(fruit)),
			Ingredients:   []string{meat, spice, fruit},
			Preparation:   genfood.MethodGrilled,
			FlavorProfile: spiceFlav,
		})
	} else {
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("Hearth-Grilled %s & %s Pie", meat, tuber),
			Role:          "Tavern Favorite",
			Description:   fmt.Sprintf("Crisp %s crust packed with %s %s, %s, and wild %s.", strings.ToLower(grain), meatFlav, strings.ToLower(meat), strings.ToLower(tuber), strings.ToLower(herb)),
			Ingredients:   []string{meat, tuber, grain, herb},
			Preparation:   genfood.MethodBaked,
			FlavorProfile: meatFlav,
		})
	}

	// 3. Seasonal / Travel Preserve
	if hasSeafood {
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("%s %s & %s Hardtack", titleWord(preservePrep), seafood, grain),
			Role:          "Seasonal Preserve",
			Description:   fmt.Sprintf("Long-keeping coastal provisions of %s %s packed alongside crisp %s cakes for voyages and winter.", preservePrep, strings.ToLower(seafood), strings.ToLower(grain)),
			Ingredients:   []string{seafood, grain},
			Preparation:   preservePrep,
			FlavorProfile: "briny & savory",
		})
	} else if hasFungi {
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("%s %s & Salted %s Jar", titleWord(preservePrep), mushroom, meat),
			Role:          "Seasonal Preserve",
			Description:   fmt.Sprintf("Cellar-aged %s %s layered with %s and %s to sustain households through lean seasons.", preservePrep, strings.ToLower(mushroom), strings.ToLower(meat), strings.ToLower(herb)),
			Ingredients:   []string{mushroom, meat, herb},
			Preparation:   preservePrep,
			FlavorProfile: "pungent & rich",
		})
	} else {
		dishes = append(dishes, TraditionalDish{
			Name:          fmt.Sprintf("%s %s Strips with %s Cake", titleWord(preservePrep), meat, fruit),
			Role:          "Seasonal Preserve",
			Description:   fmt.Sprintf("Travel-ready %s %s paired with pressed %s for winter marches and caravans.", preservePrep, strings.ToLower(meat), strings.ToLower(fruit)),
			Ingredients:   []string{meat, fruit},
			Preparation:   preservePrep,
			FlavorProfile: "smoky & sweet",
		})
	}

	// 4. Royal / Ceremonial Feast Dish
	feastSide := tuber
	if hasFungi {
		feastSide = mushroom
	}
	feastGlaze := fruit
	feastFlav := fruitFlav
	if hasSpice && spice != feastSide {
		feastGlaze = spice + " & " + fruit
		feastFlav = spiceFlav + " & " + fruitFlav
	} else if sweetener != "" && sweetener != feastSide {
		feastGlaze = sweetener + " & " + fruit
	}
	feastCenter := meat
	if hasSeafood && c.Type == CultureTypeNaval {
		feastCenter = seafood
	}
	dishes = append(dishes, TraditionalDish{
		Name:          fmt.Sprintf("%s %s with %s Glaze & %s", titleWord(feastPrep), feastCenter, feastGlaze, feastSide),
		Role:          "Ceremonial Feast",
		Description:   fmt.Sprintf("The prized banquet centerpiece of the %s: %s %s lacquered in %s, surrounded by buttered %s.", c.Name, feastPrep, strings.ToLower(feastCenter), strings.ToLower(feastGlaze), strings.ToLower(feastSide)),
		Ingredients:   []string{feastCenter, feastGlaze, feastSide, herb},
		Preparation:   feastPrep,
		FlavorProfile: feastFlav,
	})

	// Build 2 signature drinks.
	var drinks []TraditionalDrink
	fermNote := "wild fermentation"
	if fermenter != "" {
		fermNote = strings.ToLower(fermenter) + " fermentation"
	}
	if hasFruit {
		drinks = append(drinks, TraditionalDrink{
			Name:        fmt.Sprintf("%s %s Wine", c.Name, fruit),
			Kind:        "Wine",
			BaseSpecies: fruit,
			Description: fmt.Sprintf("A %s vintage crafted from crushed %s through %s.", fruitFlav, strings.ToLower(fruit), fermNote),
		})
	}
	if hasGrain {
		drinks = append(drinks, TraditionalDrink{
			Name:        fmt.Sprintf("Smoked %s Ale", grain),
			Kind:        "Ale",
			BaseSpecies: grain,
			Description: fmt.Sprintf("A %s brew malted from %s and bittered with %s.", grainFlav, strings.ToLower(grain), strings.ToLower(herb)),
		})
	}
	if hasFungi && (len(drinks) < 2 || rng.Float64() < 0.45) {
		drinks = append(drinks, TraditionalDrink{
			Name:        fmt.Sprintf("%s Cordial", mushroom),
			Kind:        "Cordial",
			BaseSpecies: mushroom,
			Description: fmt.Sprintf("An earthy, warming tonic steeped from dried %s caps and %s.", strings.ToLower(mushroom), strings.ToLower(herb)),
		})
	}
	if hasDairy && c.Type == CultureTypeNomadic {
		drinks = append(drinks, TraditionalDrink{
			Name:        fmt.Sprintf("Fermented %s Koumiss", dairy),
			Kind:        "Fermented Milk",
			BaseSpecies: dairy,
			Description: fmt.Sprintf("Lightly effervescent cultured milk of the %s herds, staple of the open steppe.", strings.ToLower(dairy)),
		})
	}
	if len(drinks) == 0 {
		drinks = append(drinks, TraditionalDrink{
			Name:        fmt.Sprintf("Spiced %s Infusion", herb),
			Kind:        "Tea",
			BaseSpecies: herb,
			Description: fmt.Sprintf("Fragrant steeped infusion of mountain %s and %s.", strings.ToLower(herb), strings.ToLower(tuber)),
		})
	}

	// Collect known local poisons (for Phase 3 Poisoned Feasts!) and medicinals.
	var poisons, medicinals []string
	if eco != nil {
		for _, p := range eco.Poisons {
			poisons = append(poisons, p.Name)
			if len(poisons) >= 2 {
				break
			}
		}
		for _, med := range eco.Medicinals {
			medicinals = append(medicinals, med.Name)
			if len(medicinals) >= 2 {
				break
			}
		}
	}

	// Compute diet diversity & famine resilience.
	foodSources := 1.0 // base grain/tuber
	if hasSeafood {
		foodSources += 1.0
	}
	if hasDairy {
		foodSources += 0.8
	}
	if hasFungi {
		foodSources += 0.9
	}
	if hasFruit {
		foodSources += 0.5
	}
	if eco != nil && len(eco.Nuts) > 0 {
		foodSources += 0.5
	}
	diversity := math.Min(1.0, foodSources/4.5)
	famineRes := math.Min(0.30, 0.08+diversity*0.20)
	if len(preserves) >= 3 {
		famineRes = math.Min(0.30, famineRes+0.04)
	}

	_ = tuberFlav
	return &CulturalCuisine{
		Climate:             climate,
		StapleFoodstuffs:    staples,
		PreservationMethods: preserves,
		SignatureDrinks:     drinks,
		Dishes:              dishes,
		KnownPoisons:        poisons,
		KnownMedicinals:     medicinals,
		SourceSpecies:       sourceSpecies,
		DietDiversity:       diversity,
		FamineResilience:    famineRes,
	}
}

// EvolveFusionDish introduces a new culinary fusion dish when a culture trades
// with a foreign culture possessing different spices, fungi, fruits, or seafood.
func (cc *CulturalCuisine) EvolveFusionDish(ownCultureName, partnerName string, partnerEco *bio.RegionalEcology) *TraditionalDish {
	if cc == nil || partnerEco == nil {
		return nil
	}
	// Cap fusion dishes so menus stay curated.
	fusionCount := 0
	for _, d := range cc.Dishes {
		if d.Role == "Trade Fusion" {
			fusionCount++
			if strings.Contains(d.OriginNote, partnerName) {
				return nil
			}
		}
	}
	if fusionCount >= 2 {
		return nil
	}

	var exoticName, exoticFlav string
	switch {
	case len(partnerEco.Spices) > 0:
		exoticName = partnerEco.Spices[0].Name
		exoticFlav = partnerEco.Spices[0].FlavorProfile
	case len(partnerEco.EdibleFungi) > 0:
		exoticName = partnerEco.EdibleFungi[0].Name
		exoticFlav = partnerEco.EdibleFungi[0].FlavorProfile
	case len(partnerEco.Fruits) > 0:
		exoticName = partnerEco.Fruits[0].Name
		exoticFlav = partnerEco.Fruits[0].FlavorProfile
	default:
		return nil
	}
	if exoticFlav == "" {
		exoticFlav = "aromatic"
	}

	// Check we don't already list this species natively.
	for _, s := range cc.SourceSpecies {
		if s == exoticName {
			return nil
		}
	}

	base := "hearth roast"
	if len(cc.Dishes) > 0 && len(cc.Dishes[0].Ingredients) > 0 {
		base = cc.Dishes[0].Ingredients[0]
	}
	dish := TraditionalDish{
		Name:          fmt.Sprintf("%s-Spiced %s (%s Style)", exoticName, base, partnerName),
		Role:          "Trade Fusion",
		Description:   fmt.Sprintf("A prized fusion combining %s %s with imported %s from %s merchants.", ownCultureName, strings.ToLower(base), strings.ToLower(exoticName), partnerName),
		Ingredients:   []string{base, exoticName},
		Preparation:   genfood.MethodSlowRoasted,
		FlavorProfile: exoticFlav,
		OriginNote:    fmt.Sprintf("Born of trade with the %s", partnerName),
	}
	cc.Dishes = append(cc.Dishes, dish)
	return &dish
}

func titleWord(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "slowroasted", "slow-roasted")
	s = strings.ReplaceAll(s, "deepfriend", "crisp-fried")
	s = strings.ReplaceAll(s, "lightlyfried", "pan-seared")
	return strings.ToUpper(s[:1]) + s[1:]
}
