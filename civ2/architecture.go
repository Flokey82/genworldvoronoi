package civ2

import (
	"fmt"
	"math"
	"math/rand"
	"strings"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/go_gens/genarchitecture"
)

// ClimateClass summarizes the vernacular climate regime of a culture's homeland.
type ClimateClass string

const (
	ClimateHotArid       ClimateClass = "Hot Arid"
	ClimateHotHumid      ClimateClass = "Hot Humid"
	ClimateColdSubpolar  ClimateClass = "Cold Subpolar"
	ClimateContinental   ClimateClass = "Continental"
	ClimateTemperate     ClimateClass = "Temperate"
	ClimateMediterranean ClimateClass = "Mediterranean"
)

// ArchEra tracks the developmental sophistication of a culture's architecture.
type ArchEra string

const (
	ArchEraFolk        ArchEra = "Folk"
	ArchEraCivic       ArchEra = "Civic"
	ArchEraMonumental  ArchEra = "Monumental"
	ArchEraGrandArcane ArchEra = "Grand Arcane"
)

// VernacularArchitecture models a culture's climate-, hazard-, and material-adapted
// architectural tradition, bridging go_gens/genarchitecture with real world fields.
type VernacularArchitecture struct {
	StyleName          string                `json:"style_name"`
	Climate            ClimateClass          `json:"climate"`
	Era                ArchEra               `json:"era"`
	Style              genarchitecture.Style `json:"style"`
	PrimaryWall        string                `json:"primary_wall"`
	RoofSummary        string                `json:"roof_summary"`
	FoundationType     string                `json:"foundation_type"`
	VentilationFeature string                `json:"ventilation_feature"`
	LocalTimber        string                `json:"local_timber,omitempty"`
	AdaptationTraits   []string              `json:"adaptation_traits"`
	HistoryMotifs      []string              `json:"history_motifs,omitempty"`
	WallColorHex       string                `json:"wall_color_hex"`
	RoofColorHex       string                `json:"roof_color_hex"`
	AccentColorHex     string                `json:"accent_color_hex"`
	HasStilts          bool                  `json:"has_stilts"`
	HasWindCatcher     bool                  `json:"has_wind_catcher"`
	HasArcaneSpire     bool                  `json:"has_arcane_spire"`

	// Mechanical resilience modifiers [0.0, 0.45] applied during disasters.
	QuakeResistance   float64 `json:"quake_resistance"`
	FloodResistance   float64 `json:"flood_resistance"`
	StormResistance   float64 `json:"storm_resistance"`
	DroughtResistance float64 `json:"drought_resistance"`
	ColdResistance    float64 `json:"cold_resistance"`
}

// Description returns a rich human-readable summary of the culture's vernacular style.
func (va *VernacularArchitecture) Description() string {
	if va == nil {
		return ""
	}
	var parts []string
	parts = append(parts, fmt.Sprintf("%s (%s %s tradition): %s resting on %s, topped by %s.",
		va.StyleName, va.Era, va.Climate,
		va.Style.OuterWallStyle.Description(),
		va.FoundationType,
		strings.ToLower(va.Style.RoofStyle.Description()),
	))
	if va.VentilationFeature != "" {
		parts = append(parts, fmt.Sprintf("Buildings feature %s.", va.VentilationFeature))
	}
	if len(va.AdaptationTraits) > 0 {
		parts = append(parts, "Key adaptations: "+strings.Join(va.AdaptationTraits, ", ")+".")
	}
	if len(va.HistoryMotifs) > 0 {
		parts = append(parts, "Ornamental friezes commemorate "+strings.Join(va.HistoryMotifs, "; ")+".")
	}
	return strings.Join(parts, " ")
}

// ShortPhrase returns a concise atmospheric phrase suitable for chronicle prose.
func (va *VernacularArchitecture) ShortPhrase() string {
	if va == nil {
		return "weathered stone halls"
	}
	if va.HasStilts {
		return fmt.Sprintf("stilt-raised %s pavilions", va.PrimaryWall)
	}
	if va.HasWindCatcher {
		return fmt.Sprintf("wind-caught %s courtyards", va.PrimaryWall)
	}
	if va.HasArcaneSpire {
		return fmt.Sprintf("ley-spired %s citadels", va.PrimaryWall)
	}
	switch va.Style.RoofStyle.Shape {
	case genarchitecture.RoofShapeFlat:
		return fmt.Sprintf("flat-roofed %s terraces", va.PrimaryWall)
	case genarchitecture.RoofShapeCurved, genarchitecture.RoofShapePyramid:
		return fmt.Sprintf("domed %s halls", va.PrimaryWall)
	default:
		return fmt.Sprintf("steep-gabled %s halls", va.PrimaryWall)
	}
}

// AddHistoryMotif carves a real historical triumph or catastrophe into the culture's architectural decoration.
func (va *VernacularArchitecture) AddHistoryMotif(motif string) {
	if va == nil || motif == "" {
		return
	}
	for _, existing := range va.HistoryMotifs {
		if existing == motif {
			return
		}
	}
	if len(va.HistoryMotifs) >= 4 {
		va.HistoryMotifs = va.HistoryMotifs[1:]
	}
	va.HistoryMotifs = append(va.HistoryMotifs, motif)
	if va.Style.OuterWallStyle.Ornate == nil {
		va.Style.OuterWallStyle.Ornate = &genarchitecture.Decoration{
			Type:       genarchitecture.DecorationTypeCarved,
			Complexity: genarchitecture.ComplexityDetailed,
		}
	}
	va.Style.OuterWallStyle.Ornate.Motif = motif
}

// ClassifyRegionClimate determines the vernacular ClimateClass for a region from geo data.
func (m *Civ) ClassifyRegionClimate(r int) ClimateClass {
	if r < 0 || r >= m.SphereMesh.NumRegions {
		return ClimateTemperate
	}
	temp := m.GetRegTemperature(r)
	maxRain := m.Rainfall.Max
	if maxRain <= 0 {
		maxRain = 1
	}
	rainFrac := m.Rainfall.Values[r] / maxRain
	sun := 0.5
	if r < len(m.EffectiveSunlight) {
		sun = m.EffectiveSunlight[r]
	}
	isCoastal := m.RegCellTypes.Values[r] == geo.CellTypeCoastalLand

	switch {
	case temp < 4.5:
		return ClimateColdSubpolar
	case temp >= 21.0 && rainFrac < 0.28:
		return ClimateHotArid
	case temp >= 20.0 && rainFrac >= 0.42:
		return ClimateHotHumid
	case temp >= 14.0 && rainFrac < 0.42 && (sun > 0.55 || isCoastal):
		return ClimateMediterranean
	case temp < 12.0 && !isCoastal:
		return ClimateContinental
	default:
		return ClimateTemperate
	}
}

// GenerateVernacularArchitecture creates a deterministic, climate- and hazard-adapted
// architecture tradition for culture c using geo fields and local bio timber/reeds.
func (m *Civ) GenerateVernacularArchitecture(c *Culture, regions []int, eco *bio.RegionalEcology) *VernacularArchitecture {
	if len(regions) == 0 {
		regions = []int{c.ID}
	}
	rng := rand.New(rand.NewSource(m.Seed ^ int64(c.ID*7919+131)))
	climate := m.ClassifyRegionClimate(c.ID)

	// Measure local hazards and materials across the culture's regions.
	var avgQuake, avgFlood, avgVolcano, avgLey float64
	var hasStone, hasMetal, hasGems, coastalCount int
	var cycloneRisk bool
	for _, r := range regions {
		if r < 0 || r >= m.SphereMesh.NumRegions {
			continue
		}
		dis := m.disasterFunc(r)
		avgQuake += dis.Earthquake
		avgFlood += dis.Flood
		avgVolcano += dis.Volcano
		if r < len(m.LeyIntensity) {
			avgLey += m.LeyIntensity[r]
		}
		if m.hasResourceAny(r, geo.ResourceTypeStone) {
			hasStone++
		}
		if m.hasResourceAny(r, geo.ResourceTypeMetal) {
			hasMetal++
		}
		if m.hasResourceAny(r, geo.ResourceTypeGem) {
			hasGems++
		}
		if m.RegCellTypes.Values[r] == geo.CellTypeCoastalLand {
			coastalCount++
			lat := math.Abs(m.LatLon[r][0])
			if lat >= 8 && lat <= 32 {
				cycloneRisk = true
			}
		}
	}
	nReg := float64(len(regions))
	if nReg < 1 {
		nReg = 1
	}
	avgQuake /= nReg
	avgFlood /= nReg
	avgVolcano /= nReg
	avgLey /= nReg

	var localTimber string
	if eco != nil && len(eco.Timbers) > 0 {
		localTimber = eco.Timbers[0].Name
	}

	pick := func(opts []string) string {
		if len(opts) == 0 {
			return ""
		}
		return opts[rng.Intn(len(opts))]
	}

	va := &VernacularArchitecture{
		Climate:     climate,
		Era:         ArchEraFolk,
		LocalTimber: localTimber,
	}

	var wallMat, wallFinish, roofShape, roofMat, doorShape, windowShape, floorMat string
	var windowSize int

	switch climate {
	case ClimateHotArid:
		wallMat = pick([]string{genarchitecture.MaterialClay, genarchitecture.MaterialBrick, genarchitecture.MaterialStone})
		wallFinish = genarchitecture.FinishPlastered
		roofShape = pick([]string{genarchitecture.RoofShapeFlat, genarchitecture.RoofShapeCurved})
		roofMat = pick([]string{genarchitecture.RoofMaterialTile, genarchitecture.RoofMaterialStraw})
		doorShape = genarchitecture.ShapeArch
		windowShape = genarchitecture.ShapeArch
		windowSize = genarchitecture.SizeSmall
		floorMat = genarchitecture.MaterialCeramic
		va.PrimaryWall = "lime-plastered adobe"
		if wallMat == genarchitecture.MaterialStone {
			va.PrimaryWall = "pale sandstone"
		}
		va.FoundationType = "deep shaded courtyard plinths with rainwater cisterns"
		va.VentilationFeature = "badgir wind-catchers and carved mashrabiya lattice shutters"
		va.HasWindCatcher = true
		va.WallColorHex = "#e8dcc4"
		va.RoofColorHex = "#c79a6b"
		va.AccentColorHex = "#2e6f8e"
		va.AdaptationTraits = append(va.AdaptationTraits,
			"High thermal-mass pale walls reflect desert heat",
			"Shaded interior courtyards & wind-catcher towers",
			"Flat parapet roofs for cool night sleeping & rainwater capture",
		)
		va.DroughtResistance = 0.25
		va.StyleName = pick([]string{"Courtyard Wind-Tower", "Sun-Plastered Adobe", "Sandstone Archway"})

	case ClimateHotHumid:
		wallMat = genarchitecture.MaterialWood
		wallFinish = genarchitecture.FinishRough
		roofShape = pick([]string{genarchitecture.RoofShapeHip, genarchitecture.RoofShapeDutch, genarchitecture.RoofShapeBonnet})
		roofMat = pick([]string{genarchitecture.RoofMaterialThatch, genarchitecture.RoofMaterialTile, genarchitecture.RoofMaterialWoodShingles})
		doorShape = genarchitecture.ShapeRectangle
		windowShape = genarchitecture.ShapeRectangle
		windowSize = genarchitecture.SizeLarge
		floorMat = genarchitecture.MaterialWood
		if localTimber != "" {
			va.PrimaryWall = strings.ToLower(localTimber)
		} else {
			va.PrimaryWall = "woven timber and bamboo"
		}
		va.FoundationType = "elevated hardwood stilts above damp ground"
		va.VentilationFeature = "slatted cross-breeze screens and deep overhanging verandas"
		va.HasStilts = true
		va.WallColorHex = "#9c7248"
		va.RoofColorHex = "#5e4a32"
		va.AccentColorHex = "#3d8b5c"
		va.AdaptationTraits = append(va.AdaptationTraits,
			"Stilt-raised platforms shed monsoon runoff and pests",
			"Steep double-layered roofs with wide rain-shedding eaves",
			"Open slatted walls for constant humid cross-ventilation",
		)
		va.FloodResistance = 0.28
		va.StormResistance = 0.12
		va.StyleName = pick([]string{"Monsoon Stilt-Hall", "Veranda Canopy", "Elevated Timber Pavilion"})

	case ClimateColdSubpolar:
		wallMat = pick([]string{genarchitecture.MaterialStone, genarchitecture.MaterialWood})
		wallFinish = genarchitecture.FinishRough
		roofShape = pick([]string{genarchitecture.RoofShapeGable, genarchitecture.RoofShapeGambrel, genarchitecture.RoofShapeSaltbox})
		roofMat = pick([]string{genarchitecture.RoofMaterialWoodShingles, genarchitecture.RoofMaterialSlate, genarchitecture.RoofMaterialHide})
		doorShape = genarchitecture.ShapeTrapazoid
		windowShape = genarchitecture.ShapeRectangle
		windowSize = genarchitecture.SizeTiny
		floorMat = genarchitecture.MaterialStone
		if wallMat == genarchitecture.MaterialWood && localTimber != "" {
			va.PrimaryWall = "heavy " + strings.ToLower(localTimber) + " log"
		} else {
			va.PrimaryWall = "dark hearth-stone"
		}
		va.FoundationType = "earth-bermed frost-proof stone footings"
		va.VentilationFeature = "central stone hearth chimneys with draft-baffled entry vestibules"
		va.WallColorHex = "#5a534d"
		va.RoofColorHex = "#3c4a52"
		va.AccentColorHex = "#c4632b"
		va.AdaptationTraits = append(va.AdaptationTraits,
			"Compact heat-retaining footprint with dark exterior mass",
			"Steep snow-shedding roofs and recessed double-shuttered windows",
			"Earth-sheltered walls & central smoke-hearth core",
		)
		va.ColdResistance = 0.32
		va.StormResistance = 0.16
		va.StyleName = pick([]string{"Hearth-Stone Longhouse", "Timber-Bermed Bastion", "Steep-Gable Frosthall"})

	case ClimateMediterranean:
		wallMat = pick([]string{genarchitecture.MaterialStone, genarchitecture.MaterialPlaster, genarchitecture.MaterialMarble})
		wallFinish = genarchitecture.FinishPlastered
		roofShape = pick([]string{genarchitecture.RoofShapeHip, genarchitecture.RoofShapeGable})
		roofMat = genarchitecture.RoofMaterialTile
		doorShape = genarchitecture.ShapeArch
		windowShape = genarchitecture.ShapeArch
		windowSize = genarchitecture.SizeMedium
		floorMat = genarchitecture.MaterialMarble
		va.PrimaryWall = "whitewashed limestone"
		va.FoundationType = "terraced limestone colonnades"
		va.VentilationFeature = "louvered timber shutters and shaded loggias"
		va.WallColorHex = "#f0eadf"
		va.RoofColorHex = "#b85636"
		va.AccentColorHex = "#2e659e"
		va.AdaptationTraits = append(va.AdaptationTraits,
			"Lime-washed masonry walls keep interiors cool in dry summers",
			"Terracotta tiled roofs and breezy arched loggias",
		)
		va.DroughtResistance = 0.16
		va.StyleName = pick([]string{"Terracotta Colonnade", "Sunlit Limestone Villa", "Arched Loggia"})

	case ClimateContinental:
		wallMat = pick([]string{genarchitecture.MaterialWood, genarchitecture.MaterialBrick, genarchitecture.MaterialStone})
		wallFinish = genarchitecture.FinishPainted
		roofShape = pick([]string{genarchitecture.RoofShapeGable, genarchitecture.RoofShapeMansard})
		roofMat = pick([]string{genarchitecture.RoofMaterialWoodShingles, genarchitecture.RoofMaterialSlate, genarchitecture.RoofMaterialTile})
		doorShape = genarchitecture.ShapeRectangle
		windowShape = genarchitecture.ShapeRectangle
		windowSize = genarchitecture.SizeSmall
		floorMat = genarchitecture.MaterialWood
		va.PrimaryWall = "half-timbered brick and oak"
		if localTimber != "" {
			va.PrimaryWall = "timber-framed " + strings.ToLower(localTimber)
		}
		va.FoundationType = "deep frost-line cellar masonry"
		va.VentilationFeature = "masonry tiled stoves and heavy seasonal storm shutters"
		va.WallColorHex = "#d8c8b0"
		va.RoofColorHex = "#6c483c"
		va.AccentColorHex = "#8c3b2b"
		va.AdaptationTraits = append(va.AdaptationTraits,
			"Insulated winter-ready timber framing with deep storage cellars",
			"Dual-season shutters for freezing winters and hot summers",
		)
		va.ColdResistance = 0.22
		va.StyleName = pick([]string{"Half-Timbered Hearth", "Cellar-Built Masonry", "Gabled Steppe-Hall"})

	default: // Temperate
		wallMat = pick([]string{genarchitecture.MaterialStone, genarchitecture.MaterialWood, genarchitecture.MaterialBrick})
		wallFinish = genarchitecture.FinishNone
		roofShape = pick([]string{genarchitecture.RoofShapeGable, genarchitecture.RoofShapeHip, genarchitecture.RoofShapeDormer})
		roofMat = pick([]string{genarchitecture.RoofMaterialSlate, genarchitecture.RoofMaterialTile, genarchitecture.RoofMaterialThatch})
		doorShape = pick([]string{genarchitecture.ShapeArch, genarchitecture.ShapeRectangle})
		windowShape = genarchitecture.ShapeRectangle
		windowSize = genarchitecture.SizeMedium
		floorMat = genarchitecture.MaterialWood
		va.PrimaryWall = "dressed fieldstone and timber"
		if localTimber != "" {
			va.PrimaryWall = "fieldstone and " + strings.ToLower(localTimber)
		}
		va.FoundationType = "cut stone footings with pitched drainage eaves"
		va.VentilationFeature = "casement shutters and broad hearth chimneys"
		va.WallColorHex = "#cfc5b4"
		va.RoofColorHex = "#515a66"
		va.AccentColorHex = "#4f6d4c"
		va.AdaptationTraits = append(va.AdaptationTraits,
			"Balanced thermal mass stone & timber framing",
			"Pitched slate or tile roofs shed steady seasonal rain",
		)
		va.FloodResistance = 0.10
		va.ColdResistance = 0.12
		va.StyleName = pick([]string{"Fieldstone Gable", "Timber-Eaved Hall", "Slate-Roofed Guildhouse"})
	}

	// === Hazard Overrides ===
	if avgQuake > 0.25 || avgVolcano > 0.15 {
		va.AdaptationTraits = append(va.AdaptationTraits, "Flexible mortise-and-tenon seismic timber bracing")
		va.QuakeResistance = math.Min(0.45, va.QuakeResistance+0.32)
		if wallMat == genarchitecture.MaterialStone {
			va.PrimaryWall = "seismic-braced basalt and timber"
		}
	}
	if avgFlood > 0.22 && !va.HasStilts {
		va.HasStilts = true
		va.FoundationType = "raised embankment plinths and flood-stilts"
		va.AdaptationTraits = append(va.AdaptationTraits, "Raised flood-channel foundations & stone levees")
		va.FloodResistance = math.Min(0.45, va.FloodResistance+0.26)
	}
	if cycloneRisk {
		roofShape = genarchitecture.RoofShapeHip
		va.AdaptationTraits = append(va.AdaptationTraits, "Aerodynamic hipped roofs & bolted cyclone shutters")
		va.StormResistance = math.Min(0.45, va.StormResistance+0.28)
	}
	if hasStone > 0 && hasGems > 0 {
		va.AdaptationTraits = append(va.AdaptationTraits, "Inlaid quarry-stone and mineral mosaic lintels")
	}
	if avgLey > 0.55 && m.MagicLevel != MagicNone {
		va.HasArcaneSpire = true
		va.AccentColorHex = "#7c5ce6"
		va.AdaptationTraits = append(va.AdaptationTraits, "Ley-attuned ward-stone spires channel ambient resonance")
		va.QuakeResistance = math.Min(0.45, va.QuakeResistance+0.08)
		va.StormResistance = math.Min(0.45, va.StormResistance+0.08)
	}

	// Build authentic genarchitecture.Style safely (bypassing randomString len-1 bug).
	decType := genarchitecture.DecorationTypeCarved
	if hasMetal > 0 || hasGems > 0 {
		decType = genarchitecture.DecorationTypeInlaid
	} else if climate == ClimateHotArid || climate == ClimateMediterranean {
		decType = genarchitecture.DecorationTypePainted
	}
	initialMotif := "geometric patterns"
	if eco != nil && len(eco.Fruits) > 0 {
		initialMotif = strings.ToLower(eco.Fruits[0].Name) + " vines"
	} else if eco != nil && len(eco.Meats) > 0 {
		initialMotif = "herds of " + strings.ToLower(eco.Meats[0].Name)
	} else if coastalCount > 0 {
		initialMotif = "rolling ocean waves"
	}

	ornate := &genarchitecture.Decoration{
		Type:       decType,
		Complexity: genarchitecture.ComplexityIntricate,
		Motif:      initialMotif,
	}

	glassType := genarchitecture.GlassTypeNone
	if c.HasSkill(SkillGlassblowing) {
		glassType = genarchitecture.GlassTypeClear
		if hasGems > 0 {
			glassType = genarchitecture.GlassTypeStained
		}
	}

	va.Style = genarchitecture.Style{
		OuterWallStyle: genarchitecture.WallStyle{
			Shape:  genarchitecture.ShapeRectangle,
			Height: 2,
			BaseStyle: genarchitecture.BaseStyle{
				Material: wallMat,
				Finish:   wallFinish,
				Ornate:   ornate,
			},
		},
		InnerWallStyle: genarchitecture.WallStyle{
			Shape:  genarchitecture.ShapeRectangle,
			Height: 2,
			BaseStyle: genarchitecture.BaseStyle{
				Material: genarchitecture.MaterialPlaster,
				Finish:   genarchitecture.FinishPlastered,
			},
		},
		RoofStyle: genarchitecture.RoofStyle{
			Shape: roofShape,
			BaseStyle: genarchitecture.BaseStyle{
				Material: roofMat,
				Finish:   genarchitecture.FinishNone,
			},
		},
		OuterDoorStyle: genarchitecture.DoorStyle{
			Shape: doorShape,
			Size:  genarchitecture.SizeMedium,
			BaseStyle: genarchitecture.BaseStyle{
				Material: genarchitecture.MaterialWood,
				Finish:   genarchitecture.FinishPolished,
				Ornate:   ornate,
			},
		},
		InnerDoorStyle: genarchitecture.DoorStyle{
			Shape: doorShape,
			Size:  genarchitecture.SizeSmall,
			BaseStyle: genarchitecture.BaseStyle{
				Material: genarchitecture.MaterialWood,
				Finish:   genarchitecture.FinishNone,
			},
		},
		WindowStyle: genarchitecture.WindowStyle{
			Shape: windowShape,
			Size:  windowSize,
			BaseStyle: genarchitecture.BaseStyle{
				Material: genarchitecture.MaterialWood,
				Finish:   genarchitecture.FinishPainted,
			},
			Glass: genarchitecture.GlassStyle{
				Thickness: 1,
				Color:     "amber",
				Type:      glassType,
				Shape:     windowShape,
			},
			Curtains: genarchitecture.CurtainsStyle{
				Thickness: 1,
				Size:      windowSize,
				Shape:     genarchitecture.ShapeRectangle,
				BaseStyle: genarchitecture.BaseStyle{Material: genarchitecture.FabricTypeLinen},
			},
		},
		FloorStyle: genarchitecture.FloorStyle{
			BaseStyle: genarchitecture.BaseStyle{
				Material: floorMat,
				Finish:   genarchitecture.FinishPolished,
			},
		},
		CeilingStyle: genarchitecture.CeilingStyle{
			BaseStyle: genarchitecture.BaseStyle{
				Material: genarchitecture.MaterialWood,
				Finish:   genarchitecture.FinishNone,
			},
		},
	}

	va.RoofSummary = va.Style.RoofStyle.Description()
	va.UpgradeEraForSkills(c)
	return va
}

// UpgradeEraForSkills advances a culture's architectural era and decoration richness
// as it unlocks masonry, architecture, glassblowing, or arcane lore.
func (va *VernacularArchitecture) UpgradeEraForSkills(c *Culture) {
	if va == nil || c == nil {
		return
	}
	hasMasonry := c.HasSkill(SkillMasonry) || c.HasSkill(SkillArchitecture)
	hasGlass := c.HasSkill(SkillGlassblowing)
	hasArcane := c.HasSkill(SkillArcaneLore) || c.HasSkill(SkillRuneSmithing)

	switch {
	case hasArcane && va.HasArcaneSpire:
		va.Era = ArchEraGrandArcane
		if va.Style.OuterWallStyle.Ornate != nil {
			va.Style.OuterWallStyle.Ornate.Complexity = genarchitecture.ComplexityMasterful
		}
		va.Style.OuterWallStyle.Height = 3
	case hasMasonry && (hasGlass || c.Prestige >= 40):
		va.Era = ArchEraMonumental
		if va.Style.OuterWallStyle.Ornate != nil {
			va.Style.OuterWallStyle.Ornate.Complexity = genarchitecture.ComplexityDetailed
		}
		va.Style.OuterWallStyle.Height = 3
		if hasGlass && va.Style.WindowStyle.Glass.Type == genarchitecture.GlassTypeNone {
			va.Style.WindowStyle.Glass.Type = genarchitecture.GlassTypeStained
		}
	case hasMasonry || c.HasSkill(SkillCarpentry):
		if va.Era == ArchEraFolk {
			va.Era = ArchEraCivic
		}
		if va.Style.OuterWallStyle.Ornate != nil && va.Style.OuterWallStyle.Ornate.Complexity < genarchitecture.ComplexityIntricate {
			va.Style.OuterWallStyle.Ornate.Complexity = genarchitecture.ComplexityIntricate
		}
	}
}

// DisasterMitigation returns a casualty/damage multiplier in [0.55, 1.0] for a disaster.
func (va *VernacularArchitecture) DisasterMitigation(disName string) float64 {
	if va == nil {
		return 1.0
	}
	var res float64
	switch disName {
	case geo.DisEarthquake.Name, geo.DisVolcano.Name, geo.DisRockslide.Name:
		res = va.QuakeResistance
	case geo.DisFlood.Name:
		res = va.FloodResistance
	case geo.DisCyclone.Name, geo.DisStorm.Name:
		res = va.StormResistance
	case geo.DisDrought.Name, geo.DisWildfire.Name, geo.DisSandstorm.Name:
		res = va.DroughtResistance
	case geo.DisBlizzard.Name:
		res = va.ColdResistance
	}
	if res > 0.45 {
		res = 0.45
	}
	return 1.0 - res
}

// RenderFacadeSVG returns a crisp, self-contained SVG illustration of a representative
// building in this culture's vernacular architectural style.
func (va *VernacularArchitecture) RenderFacadeSVG() string {
	if va == nil {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 180"></svg>`
	}
	wall := va.WallColorHex
	if wall == "" {
		wall = "#d4c8b4"
	}
	roof := va.RoofColorHex
	if roof == "" {
		roof = "#6b4c3b"
	}
	accent := va.AccentColorHex
	if accent == "" {
		accent = "#3c6e71"
	}

	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 180" width="240" height="180">`)
	// Sky backdrop subtly reflecting climate.
	skyTop, skyBot := "#1e293b", "#334155"
	switch va.Climate {
	case ClimateHotArid:
		skyTop, skyBot = "#7c3f20", "#d99b52"
	case ClimateHotHumid:
		skyTop, skyBot = "#1e4d40", "#4d8b72"
	case ClimateColdSubpolar:
		skyTop, skyBot = "#1b2a4a", "#5c7a99"
	case ClimateMediterranean:
		skyTop, skyBot = "#1d4e89", "#69a8d8"
	}
	fmt.Fprintf(&b, `<defs><linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient></defs>`, skyTop, skyBot)
	b.WriteString(`<rect width="240" height="180" rx="8" fill="url(#sky)"/>`)
	// Ground band.
	b.WriteString(`<rect x="0" y="146" width="240" height="34" fill="#22272e"/>`)

	bodyY := 76
	bodyH := 70
	if va.HasStilts {
		bodyY = 64
		bodyH = 60
		// Draw stilt pilings.
		for _, sx := range []int{56, 92, 148, 184} {
			fmt.Fprintf(&b, `<rect x="%d" y="124" width="6" height="24" fill="#4a3525"/>`, sx)
		}
		b.WriteString(`<rect x="46" y="122" width="148" height="5" fill="#5e4430"/>`)
	} else {
		// Stone plinth foundation.
		b.WriteString(`<rect x="44" y="138" width="152" height="10" fill="#474d56" stroke="#222" stroke-width="1"/>`)
	}

	// Optional wind-catcher tower (Hot Arid).
	if va.HasWindCatcher {
		fmt.Fprintf(&b, `<rect x="156" y="34" width="28" height="44" fill="%s" stroke="#2a241d" stroke-width="1.5"/>`, wall)
		b.WriteString(`<rect x="160" y="40" width="5" height="16" fill="#2a241d"/>`)
		b.WriteString(`<rect x="168" y="40" width="5" height="16" fill="#2a241d"/>`)
		b.WriteString(`<rect x="176" y="40" width="5" height="16" fill="#2a241d"/>`)
	}

	// Optional arcane ley spire.
	if va.HasArcaneSpire {
		fmt.Fprintf(&b, `<polygon points="120,10 111,48 129,48" fill="%s" stroke="#e2d9ff" stroke-width="1.2"/>`, accent)
		b.WriteString(`<circle cx="120" cy="14" r="4" fill="#d8b4fe"/>`)
	}

	// Main facade walls.
	fmt.Fprintf(&b, `<rect x="50" y="%d" width="140" height="%d" fill="%s" stroke="#1f2328" stroke-width="1.5"/>`, bodyY, bodyH, wall)
	// Decorative frieze band along upper wall.
	fmt.Fprintf(&b, `<rect x="50" y="%d" width="140" height="7" fill="%s" opacity="0.85"/>`, bodyY+4, accent)

	// Roof shape.
	switch va.Style.RoofStyle.Shape {
	case genarchitecture.RoofShapeFlat:
		fmt.Fprintf(&b, `<rect x="46" y="%d" width="148" height="9" fill="%s" stroke="#1f2328" stroke-width="1.5"/>`, bodyY-8, roof)
		// Crenellations / parapet notches.
		for x := 50; x <= 180; x += 22 {
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="10" height="5" fill="%s"/>`, x, bodyY-12, wall)
		}
	case genarchitecture.RoofShapeCurved:
		fmt.Fprintf(&b, `<path d="M 48 %d Q 120 %d 192 %d Z" fill="%s" stroke="#1f2328" stroke-width="1.5"/>`, bodyY, bodyY-46, bodyY, roof)
	case genarchitecture.RoofShapeHip, genarchitecture.RoofShapeDutch, genarchitecture.RoofShapeBonnet:
		fmt.Fprintf(&b, `<polygon points="36,%d 68,%d 172,%d 204,%d" fill="%s" stroke="#1f2328" stroke-width="1.5"/>`, bodyY+4, bodyY-30, bodyY-30, bodyY+4, roof)
	default: // Steep gable / gambrel
		fmt.Fprintf(&b, `<polygon points="38,%d 120,%d 202,%d" fill="%s" stroke="#1f2328" stroke-width="1.5"/>`, bodyY+3, bodyY-40, bodyY+3, roof)
	}

	// Doorway (arched vs rectangular/trapezoid).
	doorY := bodyY + bodyH - 36
	if va.Style.OuterDoorStyle.Shape == genarchitecture.ShapeArch {
		fmt.Fprintf(&b, `<path d="M 106 %d L 106 %d A 14 14 0 0 1 134 %d L 134 %d Z" fill="#3a2a1d" stroke="%s" stroke-width="2"/>`, doorY+36, doorY+14, doorY+14, doorY+36, accent)
	} else {
		fmt.Fprintf(&b, `<rect x="106" y="%d" width="28" height="36" fill="#3a2a1d" stroke="%s" stroke-width="2"/>`, doorY, accent)
	}

	// Windows reflecting size & stained glass.
	winW, winH := 18, 20
	if va.Style.WindowStyle.Size <= genarchitecture.SizeSmall {
		winW, winH = 12, 14
	} else if va.Style.WindowStyle.Size >= genarchitecture.SizeLarge {
		winW, winH = 22, 24
	}
	winFill := "#22303c"
	if va.Style.WindowStyle.Glass.Type == genarchitecture.GlassTypeStained {
		winFill = accent
	}
	winY := bodyY + 20
	for _, wx := range []int{66, 174 - winW} {
		if va.Style.WindowStyle.Shape == genarchitecture.ShapeArch {
			fmt.Fprintf(&b, `<path d="M %d %d L %d %d A %d %d 0 0 1 %d %d L %d %d Z" fill="%s" stroke="#1f2328" stroke-width="1.5"/>`,
				wx, winY+winH, wx, winY+winW/2, winW/2, winW/2, wx+winW, winY+winW/2, wx+winW, winY+winH, winFill)
		} else {
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s" stroke="#1f2328" stroke-width="1.5"/>`, wx, winY, winW, winH, winFill)
			// Lattice/mullion cross.
			fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="1"/>`, wx+winW/2, winY, wx+winW/2, winY+winH, wall)
			fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="1"/>`, wx, winY+winH/2, wx+winW, winY+winH/2, wall)
		}
	}

	// Caption strip at bottom.
	fmt.Fprintf(&b, `<text x="120" y="166" text-anchor="middle" fill="#cbd5e1" font-family="sans-serif" font-size="10">%s · %s</text>`, va.StyleName, va.Era)
	b.WriteString(`</svg>`)
	return b.String()
}
