package civ2

import (
	"fmt"
	"math"
	"math/rand"
	"strings"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
)

// DyeSwatch describes a traditional natural dye extracted by a culture.
type DyeSwatch struct {
	Name          string `json:"name"`
	Hex           string `json:"hex"`
	SourceSpecies string `json:"source_species,omitempty"`
}

// CulturalAttire describes a culture's vernacular clothing, textiles, natural dyes,
// and climate/weather protection derived from local flora, fauna, fungi, and conditions.
type CulturalAttire struct {
	Climate            ClimateClass `json:"climate"`
	PrimaryMaterial    string       `json:"primary_material"`
	SecondaryMaterial  string       `json:"secondary_material"`
	LuxuryMaterial     string       `json:"luxury_material"`
	PrimaryDye         DyeSwatch    `json:"primary_dye"`
	AccentDye          DyeSwatch    `json:"accent_dye"`
	NobleDye           DyeSwatch    `json:"noble_dye"`
	EverydayDress      string       `json:"everyday_dress"`
	NobleRegalia       string       `json:"noble_regalia"`
	WarriorGarb        string       `json:"warrior_garb"`
	CeremonialVestment string       `json:"ceremonial_vestment"`
	Headwear           string       `json:"headwear"`
	Footwear           string       `json:"footwear"`
	WeatherAdaptations []string     `json:"weather_adaptations"`
	SourceSpecies      []string     `json:"source_species,omitempty"`

	// Mechanical resilience modifiers [0.0, 0.35] reducing weather exposure losses.
	ColdProtection  float64 `json:"cold_protection"`
	HeatProtection  float64 `json:"heat_protection"`
	StormProtection float64 `json:"storm_protection"`
}

// ShortPhrase returns a vivid garment phrase for chronicle prose.
func (ca *CulturalAttire) ShortPhrase() string {
	if ca == nil {
		return "dyed wool cloaks"
	}
	return fmt.Sprintf("%s-dyed %s", strings.ToLower(ca.PrimaryDye.Name), ca.PrimaryMaterial)
}

// NoblePhrase returns a vivid noble attire phrase for chronicle prose.
func (ca *CulturalAttire) NoblePhrase() string {
	if ca == nil {
		return "embroidered royal mantles"
	}
	return fmt.Sprintf("%s-dyed %s", strings.ToLower(ca.NobleDye.Name), ca.LuxuryMaterial)
}

// DisasterMitigation returns a casualty multiplier in [0.65, 1.0] from protective attire.
func (ca *CulturalAttire) DisasterMitigation(disName string) float64 {
	if ca == nil {
		return 1.0
	}
	var res float64
	switch disName {
	case geo.DisBlizzard.Name:
		res = ca.ColdProtection
	case geo.DisDrought.Name, geo.DisSandstorm.Name:
		res = ca.HeatProtection
	case geo.DisCyclone.Name, geo.DisStorm.Name:
		res = ca.StormProtection
	}
	if res > 0.35 {
		res = 0.35
	}
	return 1.0 - res
}

// GenerateCulturalAttire derives vernacular clothing, textiles, and natural dyes
// directly from the culture's climate, weather, and regional procedural ecology.
func (m *Civ) GenerateCulturalAttire(c *Culture, regions []int, eco *bio.RegionalEcology) *CulturalAttire {
	if len(regions) == 0 {
		regions = []int{c.ID}
	}
	rng := rand.New(rand.NewSource(m.Seed ^ int64(c.ID*4099+57)))
	climate := m.ClassifyRegionClimate(c.ID)

	pick := func(opts []string) string {
		if len(opts) == 0 {
			return ""
		}
		return opts[rng.Intn(len(opts))]
	}

	usedSpecies := make(map[string]bool)
	var speciesList []string
	recordSp := func(sp *bio.Species) string {
		if sp == nil {
			return ""
		}
		if !usedSpecies[sp.Name] {
			usedSpecies[sp.Name] = true
			speciesList = append(speciesList, sp.Name)
		}
		if sp.MaterialName != "" {
			return sp.MaterialName
		}
		return strings.ToLower(sp.Name)
	}

	// Gather local materials from bio.RegionalEcology.
	var plantMat, woolMat, furMat, hideMat, silkMat, mycMat string
	if eco != nil {
		if len(eco.PlantFibers) > 0 {
			plantMat = recordSp(eco.PlantFibers[0])
		}
		if len(eco.Wools) > 0 {
			woolMat = recordSp(eco.Wools[0])
		}
		if len(eco.Furs) > 0 {
			furMat = recordSp(eco.Furs[0])
		}
		if len(eco.Hides) > 0 {
			hideMat = recordSp(eco.Hides[0])
		}
		if len(eco.Silks) > 0 {
			silkMat = recordSp(eco.Silks[0])
		}
		if len(eco.MyceliumLeathers) > 0 {
			mycMat = recordSp(eco.MyceliumLeathers[0])
		}
	}

	// Fallback materials if a region lacks a category (or Bio is nil in unit tests).
	if plantMat == "" {
		plantMat = "spun wild-flax linen"
	}
	if woolMat == "" {
		woolMat = "coarse highland wool"
	}
	if furMat == "" {
		furMat = "thick mountain-beast fur"
	}
	if hideMat == "" {
		hideMat = "tanned herd-hide"
	}
	if silkMat == "" {
		silkMat = "fine combed linen-silk"
	}

	// Select distinct natural dye palette from local dye species (flora, marine mollusks, fungi).
	var dyes []DyeSwatch
	seenDye := make(map[string]bool)
	if eco != nil {
		for _, sp := range eco.Dyes {
			if sp.DyeColor == "" || seenDye[sp.DyeColor] {
				continue
			}
			seenDye[sp.DyeColor] = true
			recordSp(sp)
			dyes = append(dyes, DyeSwatch{
				Name:          sp.DyeColor,
				Hex:           sp.DyeHex,
				SourceSpecies: sp.Name,
			})
			if len(dyes) >= 4 {
				break
			}
		}
	}
	fallbackDyes := []DyeSwatch{
		{Name: "Earth Ochre", Hex: "#b57c3a"},
		{Name: "Slate Indigo", Hex: "#3b5978"},
		{Name: "Madder Russet", Hex: "#8c352b"},
		{Name: "Moss Green", Hex: "#4a6b4e"},
	}
	for _, fd := range fallbackDyes {
		if len(dyes) >= 3 {
			break
		}
		if !seenDye[fd.Name] {
			seenDye[fd.Name] = true
			dyes = append(dyes, fd)
		}
	}

	attire := &CulturalAttire{
		Climate:    climate,
		PrimaryDye: dyes[0],
		AccentDye:  dyes[1],
		NobleDye:   dyes[len(dyes)-1],
	}

	// Check coastal / windy exposure across territory.
	var coastalFrac float64
	for _, r := range regions {
		if r >= 0 && r < len(m.RegCellTypes.Values) && m.RegCellTypes.Values[r] == geo.CellTypeCoastalLand {
			coastalFrac++
		}
	}
	coastalFrac /= math.Max(1, float64(len(regions)))
	isMaritime := coastalFrac > 0.30 || c.Type == CultureTypeNaval

	switch climate {
	case ClimateHotArid:
		attire.PrimaryMaterial = plantMat
		attire.SecondaryMaterial = woolMat
		if silkMat != "" && eco != nil && len(eco.Silks) > 0 {
			attire.LuxuryMaterial = silkMat
		} else {
			attire.LuxuryMaterial = "sun-bleached " + plantMat
		}
		attire.Headwear = fmt.Sprintf("layered %s sun-veils and desert headwraps", plantMat)
		attire.Footwear = fmt.Sprintf("open-laced %s sandals", hideMat)
		attire.EverydayDress = fmt.Sprintf("loose, billowing %s robes dyed in %s with woven %s sashes", plantMat, strings.ToLower(attire.PrimaryDye.Name), strings.ToLower(attire.AccentDye.Name))
		attire.NobleRegalia = fmt.Sprintf("flowing %s kaftans trimmed in %s embroidery and hammered metal medallions", attire.LuxuryMaterial, strings.ToLower(attire.NobleDye.Name))
		attire.WarriorGarb = fmt.Sprintf("quilted %s tunics beneath sun-shielding %s surcoats", plantMat, hideMat)
		attire.WeatherAdaptations = append(attire.WeatherAdaptations,
			"Loose breathable layers create cooling shade against relentless sun",
			"Wrapped face-veils guard against dust and sandstorms",
			"Woven night-cloaks insulate against frigid desert nights",
		)
		attire.HeatProtection = 0.26

	case ClimateHotHumid:
		attire.PrimaryMaterial = plantMat
		if mycMat != "" {
			attire.SecondaryMaterial = mycMat
		} else {
			attire.SecondaryMaterial = hideMat
		}
		if eco != nil && len(eco.Silks) > 0 {
			attire.LuxuryMaterial = silkMat
		} else {
			attire.LuxuryMaterial = "gossamer " + plantMat
		}
		attire.Headwear = "wide-brimmed woven reed rain-and-sun hats"
		attire.Footwear = fmt.Sprintf("quick-drying woven %s sandals or bare feet", plantMat)
		attire.EverydayDress = fmt.Sprintf("airy open-weave %s tunics and wrap-skirts patterned in %s and %s", plantMat, strings.ToLower(attire.PrimaryDye.Name), strings.ToLower(attire.AccentDye.Name))
		attire.NobleRegalia = fmt.Sprintf("draped %s mantles steeped in %s dye with shell and bead borders", attire.LuxuryMaterial, strings.ToLower(attire.NobleDye.Name))
		attire.WarriorGarb = fmt.Sprintf("lacquered %s chest-plates over light %s wraps", attire.SecondaryMaterial, plantMat)
		attire.WeatherAdaptations = append(attire.WeatherAdaptations,
			"Open-weave plant textiles dry rapidly between monsoon squalls",
			"Broad woven hats shield against torrential rain and overhead sun",
		)
		attire.HeatProtection = 0.22
		attire.StormProtection = 0.14

	case ClimateColdSubpolar:
		attire.PrimaryMaterial = woolMat
		attire.SecondaryMaterial = furMat
		attire.LuxuryMaterial = fmt.Sprintf("%s-trimmed %s", furMat, woolMat)
		attire.Headwear = fmt.Sprintf("deep %s storm-hoods and ear-flapped fur caps", furMat)
		attire.Footwear = fmt.Sprintf("tall fur-lined %s snow-boots stuffed with dried moss", hideMat)
		attire.EverydayDress = fmt.Sprintf("heavy layered %s coats lined with %s, belted over thick wool trousers in %s hues", woolMat, furMat, strings.ToLower(attire.PrimaryDye.Name))
		attire.NobleRegalia = fmt.Sprintf("floor-length %s mantles dyed rich %s with silver-clasped collars", attire.LuxuryMaterial, strings.ToLower(attire.NobleDye.Name))
		attire.WarriorGarb = fmt.Sprintf("boiled %s lamellar layered over padded %s gambesons and wolf-trimmed cloaks", hideMat, woolMat)
		attire.WeatherAdaptations = append(attire.WeatherAdaptations,
			"Multi-layered fleece and dense pelts trap body warmth in blizzards",
			"Grease-sealed hide boots prevent frostbite on winter marches",
		)
		attire.ColdProtection = 0.30
		attire.StormProtection = 0.16

	case ClimateMediterranean:
		attire.PrimaryMaterial = plantMat
		attire.SecondaryMaterial = woolMat
		if eco != nil && len(eco.Silks) > 0 {
			attire.LuxuryMaterial = silkMat
		} else {
			attire.LuxuryMaterial = "fine pleated " + plantMat
		}
		attire.Headwear = pick([]string{"brimmed straw sun-hats", "woven linen kerchiefs", "laurel-stitched headbands"})
		attire.Footwear = fmt.Sprintf("strapped %s sandals", hideMat)
		attire.EverydayDress = fmt.Sprintf("draped %s tunics pinned at the shoulder with %s border stripes", plantMat, strings.ToLower(attire.AccentDye.Name))
		attire.NobleRegalia = fmt.Sprintf("sweeping %s cloaks steeped in prized %s dye", attire.LuxuryMaterial, strings.ToLower(attire.NobleDye.Name))
		attire.WarriorGarb = fmt.Sprintf("bronze-studded %s cuirasses over pleated %s kilts", hideMat, plantMat)
		attire.WeatherAdaptations = append(attire.WeatherAdaptations,
			"Light draped linen cools in dry summers while wool shawls warm coastal evenings",
		)
		attire.HeatProtection = 0.18

	default: // Temperate & Continental
		attire.PrimaryMaterial = woolMat
		if mycMat != "" && rng.Float64() < 0.45 {
			attire.SecondaryMaterial = mycMat
		} else {
			attire.SecondaryMaterial = plantMat
		}
		if eco != nil && len(eco.Silks) > 0 {
			attire.LuxuryMaterial = silkMat
		} else {
			attire.LuxuryMaterial = "broadcloth " + woolMat
		}
		attire.Headwear = fmt.Sprintf("felted %s caps and hooded weather-cowls", woolMat)
		attire.Footwear = fmt.Sprintf("stitched %s ankle boots", hideMat)
		attire.EverydayDress = fmt.Sprintf("belted %s tunics over %s under-shirts dyed %s with %s trim", woolMat, attire.SecondaryMaterial, strings.ToLower(attire.PrimaryDye.Name), strings.ToLower(attire.AccentDye.Name))
		attire.NobleRegalia = fmt.Sprintf("embroidered %s surcoats in %s bordered with %s", attire.LuxuryMaterial, strings.ToLower(attire.NobleDye.Name), furMat)
		attire.WarriorGarb = fmt.Sprintf("riveted %s brigandines with weatherproof %s campaign cloaks", hideMat, woolMat)
		attire.WeatherAdaptations = append(attire.WeatherAdaptations,
			"Layered under-tunics and heavy cloaks adapt smoothly across four seasons",
		)
		attire.ColdProtection = 0.18
		attire.StormProtection = 0.12
	}

	// Special mycelium-leather adaptation when a culture has abundant bracket-fungi!
	if mycMat != "" && !strings.Contains(attire.EverydayDress, mycMat) {
		attire.WeatherAdaptations = append(attire.WeatherAdaptations,
			fmt.Sprintf("Supple rainproof capes and satchels crafted from %s", mycMat),
		)
		attire.StormProtection = math.Min(0.35, attire.StormProtection+0.08)
	}

	// Maritime waxed storm-cloak override.
	if isMaritime {
		attire.WeatherAdaptations = append(attire.WeatherAdaptations,
			fmt.Sprintf("Waxed, oil-treated %s storm cloaks repel ocean spray and gales", attire.PrimaryMaterial),
		)
		attire.StormProtection = math.Min(0.35, attire.StormProtection+0.12)
	}

	// Ceremonial vestments reflect religion & arcane resonance.
	if eco != nil && len(eco.ArcaneSpecies) > 0 && m.MagicLevel != MagicNone {
		glowSp := eco.ArcaneSpecies[0]
		recordSp(glowSp)
		attire.CeremonialVestment = fmt.Sprintf("luminous %s robes threaded with %s pigment and stitched arcane sigils", attire.LuxuryMaterial, strings.ToLower(glowSp.Name))
	} else {
		attire.CeremonialVestment = fmt.Sprintf("ceremonial %s vestments dyed deep %s and embroidered with ancestral emblems", attire.LuxuryMaterial, strings.ToLower(attire.NobleDye.Name))
	}

	attire.SourceSpecies = speciesList
	return attire
}
