package civ2

import (
	"fmt"
	"strings"

	"github.com/Flokey82/genworldvoronoi/geo"
)

const (
	minPopCity    = 10000
	minPopTown    = 1000
	minPopVillage = 100
)

// GenerateCityFlavorText generates rich, living flavor text for a city or settlement
// combining terrain, climate, live local weather conditions, vernacular architecture,
// traditional clothing & dyes, local cuisine & beverages, procedural wildlife/fungi,
// and landmarks/magic.
func (m *Civ) GenerateCityFlavorText(c peopleThing) string {
	regionID := c.GetRegionID()
	p := m.GetRegPropertyFunc()(regionID)
	pop := c.GetPopulation()
	name := entityCleanName(c)

	var b strings.Builder
	b.WriteString(name + " is a ")
	if pop == 0 {
		b.WriteString("deserted settlement")
	} else if pop < minPopVillage {
		b.WriteString("small village")
	} else if pop < minPopTown {
		b.WriteString("small town")
	} else if pop < minPopCity {
		b.WriteString("large town")
	} else {
		b.WriteString("large city")
	}

	if p.IsValley && p.DistanceToCoast > 3 {
		b.WriteString(" nestled in a valley")
	} else if p.Steepness > 0.5 {
		if p.Elevation > 0.5 {
			b.WriteString(" perched high on a mountain")
		} else if p.DistanceToCoast <= 1 {
			b.WriteString(" perched atop a coastal cliff")
		} else {
			b.WriteString(" terraced along a hillside")
		}
	} else if p.DistanceToCoast <= 1 {
		b.WriteString(" along the coast")
	}
	b.WriteString(".\n\n")

	// 1. Climate, ocean currents, sunlight/clouds, winds, and live weather conditions.
	if clim := m.GenerateClimateAndWeatherDescription(regionID); clim != "" {
		b.WriteString(clim + "\n\n")
	}

	// 2. Vernacular material culture (architecture, clothing & natural dyes, cuisine & drinks).
	if cult := c.GetCulture(); cult != nil {
		var cultBits []string
		if cult.Architecture != nil {
			cultBits = append(cultBits, fmt.Sprintf("Its skyline is shaped by %s (%s %s style), built of %s resting on %s.",
				cult.Architecture.ShortPhrase(), cult.Architecture.Era, cult.Architecture.Climate,
				cult.Architecture.PrimaryWall, cult.Architecture.FoundationType))
		}
		if cult.Attire != nil {
			cultBits = append(cultBits, fmt.Sprintf("Locals wear %s, while nobles favor %s.",
				cult.Attire.EverydayDress, cult.Attire.NobleRegalia))
		}
		if cult.Cuisine != nil {
			cultBits = append(cultBits, fmt.Sprintf("Hearths and taverns carry the aroma of %s served alongside %s.",
				cult.Cuisine.FeastDish(), cult.Cuisine.SignatureDrinkName()))
		}
		if len(cultBits) > 0 {
			b.WriteString(strings.Join(cultBits, " ") + "\n\n")
		}
	}

	// 3. Local procedural flora, fauna & mushrooms from bio.
	if m.Bio != nil {
		eco := m.Bio.GetRegionalEcology([]int{regionID})
		var notable []string
		if len(eco.EdibleFungi) > 0 {
			notable = append(notable, eco.EdibleFungi[0].Name)
		}
		if len(eco.Meats) > 0 {
			notable = append(notable, eco.Meats[0].Name)
		} else if len(eco.Seafood) > 0 {
			notable = append(notable, eco.Seafood[0].Name)
		}
		if len(eco.Spices) > 0 {
			notable = append(notable, eco.Spices[0].Name)
		} else if len(eco.Fruits) > 0 {
			notable = append(notable, eco.Fruits[0].Name)
		}
		if len(eco.ArcaneSpecies) > 0 && m.MagicLevel != MagicNone {
			notable = append(notable, eco.ArcaneSpecies[0].Name)
		}
		if len(notable) > 0 {
			b.WriteString("The surrounding wilds are known for " + strings.Join(notable, ", ") + ".\n\n")
		}
	}

	// 4. Local Wonders, Trade Leagues, or Tectonic Ley resonance.
	for _, w := range m.Wonders {
		if w.CityID == regionID {
			fmt.Fprintf(&b, "Landmark: %s — %s\n", w.Name, w.Description)
		}
	}
	if m.MagicLevel != MagicNone && regionID >= 0 && regionID < len(m.LeyIntensity) && m.LeyIntensity[regionID] >= 0.62 {
		b.WriteString("A palpable hum of tectonic ley energy lingers over the town.\n")
	}

	// 5. Regional terrain hazards & biome mood.
	b.WriteString(m.GenerateRegPropertyDescription(p))
	b.WriteString(geo.GenerateFlavorTextForBiome(int64(regionID), p.Biome))
	return b.String()
}
