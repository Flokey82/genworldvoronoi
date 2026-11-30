package civ2

import (
	"fmt"
	"github.com/Flokey82/genworldvoronoi/geo"
)

// ConstructionBlueprint defines the static properties of a building or feature.
type ConstructionBlueprint struct {
	Name        string
	Description string
	Cost        *ConstructionCost
	Upkeep      *ConstructionCost
	Produces    []ResAmount
	Requires    func(e Constructible, m *Civ) bool
	Effects     func(e Constructible, m *Civ)
}

// ConstructionCost represents the specific or categorical resource requirements.
type ConstructionCost struct {
	ResourceTypes []ResTypeAmount
	Resources     []ResAmount
}

type ResTypeAmount struct {
	Type   geo.ResourceType
	Amount int
}

type ResAmount struct {
	Res    *geo.Resource
	Amount int
}

// Project represents an active construction effort.
type Project struct {
	Blueprint *ConstructionBlueprint
	Progress  float64 // 0.0 to 1.0
}

// Infrastructure tracks completed buildings and modifiers.
type Infrastructure struct {
	Buildings []*ConstructionBlueprint
}

func NewInfrastructure() *Infrastructure {
	return &Infrastructure{
		Buildings: make([]*ConstructionBlueprint, 0),
	}
}

// ConstructionQueue manages active projects.
type ConstructionQueue struct {
	Current *Project
	Pending []*Project
}

func NewConstructionQueue() *ConstructionQueue {
	return &ConstructionQueue{
		Pending: make([]*Project, 0),
	}
}

// Blueprints
var (
	BlueprintHut = &ConstructionBlueprint{
		Name: "Hut",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 10},
			},
		},
		Produces: []ResAmount{
			{Res: ResHousing, Amount: 10},
		},
	}

	BlueprintGranary = &ConstructionBlueprint{
		Name: "Granary",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 50},
				{Type: geo.ResourceTypeStone, Amount: 20},
			},
		},
		Description: "Reduces food spoilage and increases max population limit.",
	}

	BlueprintWalls = &ConstructionBlueprint{
		Name: "Walls",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeStone, Amount: 100},
				{Type: geo.ResourceTypeWood, Amount: 20},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			// Needs at least a size of 1000.
			if e.GetPopulation() < 1000 {
				return false
			}
			// Needs either stone or wood in the region.
			r := e.GetRegionID()
			return m.hasResourceAny(r, geo.ResourceTypeStone) || m.hasResourceAny(r, geo.ResourceTypeWood)
		},
		Effects: func(e Constructible, m *Civ) {
			// Walls bolster garrison defensive power.
			if pt, ok := e.(peopleThing); ok {
				if mil := pt.GetMilitary(); mil != nil {
					mil.Power += 5.0
				}
			}
		},
		Description: "Increases defense significantly.",
	}

	BlueprintAquaeduct = &ConstructionBlueprint{
		Name: "Aquaeduct",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeStone, Amount: 100},
				{Type: geo.ResourceTypeWood, Amount: 20},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			// The city should have access to running water (near a river, lake, etc).
			r := e.GetRegionID()
			if r < 0 || r >= m.SphereMesh.NumRegions {
				return false
			}
			if m.Elevation.GetValues()[r] <= 0 || m.Waterpool[r] > 0 {
				return false
			}
			if m.Flux.GetValues()[r] > 0.01 {
				return true
			}
			out := make([]int, 0, 8)
			for _, nb := range m.SphereMesh.R_circulate_r(out, r) {
				if m.Flux.GetValues()[nb] > 0.01 || m.Elevation.GetValues()[nb] <= 0 || m.Waterpool[nb] > 0 {
					return true
				}
			}
			return false
		},
		Effects: func(e Constructible, m *Civ) {
			// Provides clean water: improves public satisfaction.
			if pt, ok := e.(peopleThing); ok {
				if g := pt.GetGoverningPeople(); g != nil {
					g.Satisfaction.Add(0.01)
				}
			}
		},
		Description: "Provides water to the city. Increases growth and fertility.",
	}

	BlueprintQuarry = &ConstructionBlueprint{
		Name: "Quarry",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 20},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			return m.hasResourceAny(e.GetRegionID(), geo.ResourceTypeStone)
		},
		Produces: []ResAmount{
			{Res: geo.ResStoneMarble, Amount: 1},
		},
		Description: "Extracts stone from the region.",
	}

	BlueprintMine = &ConstructionBlueprint{
		Name: "Mine",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 30},
				{Type: geo.ResourceTypeStone, Amount: 10},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			return m.hasResourceAny(e.GetRegionID(), geo.ResourceTypeMetal)
		},
		Produces: []ResAmount{
			{Res: geo.ResMetalIron, Amount: 1},
		},
		Description: "Extracts metal ores from the region.",
	}

	BlueprintLumberyard = &ConstructionBlueprint{
		Name: "Lumberyard",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 10},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			return m.hasResourceAny(e.GetRegionID(), geo.ResourceTypeWood)
		},
		Produces: []ResAmount{
			{Res: geo.ResWoodsOak, Amount: 1},
		},
		Description: "Processes wood from the region.",
	}

	BlueprintGemMine = &ConstructionBlueprint{
		Name: "Gem Mine",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 40},
				{Type: geo.ResourceTypeStone, Amount: 20},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			return m.hasResourceAny(e.GetRegionID(), geo.ResourceTypeGem)
		},
		Produces: []ResAmount{
			{Res: geo.ResGemsAmethyst, Amount: 1},
		},
		Description: "Extracts precious gems from the region.",
	}

	BlueprintMarket = &ConstructionBlueprint{
		Name: "Market",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 50},
			},
		},
		Effects: func(e Constructible, m *Civ) {
			// Generates commercial tax revenue proportional to population.
			if pt, ok := e.(peopleThing); ok {
				if g := pt.GetGoverningPeople(); g != nil {
					g.Gold += max(1, e.GetPopulation()/200)
				}
			}
		},
		Description: "Increases trade gains and wealth generation.",
	}

	BlueprintLibrary = &ConstructionBlueprint{
		Name: "Library",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 30},
				{Type: geo.ResourceTypeStone, Amount: 10},
			},
		},
		Effects: func(e Constructible, m *Civ) {
			// Elevates civic satisfaction and cultural prestige.
			if pt, ok := e.(peopleThing); ok {
				if g := pt.GetGoverningPeople(); g != nil {
					g.Satisfaction.Add(0.015)
				}
				if cult := pt.GetCulture(); cult != nil {
					cult.Prestige += 0.25
				}
			}
		},
		Description: "Increases research and knowledge accumulation.",
	}

	BlueprintWorkshop = &ConstructionBlueprint{
		Name: "Artisan Workshop",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 40},
				{Type: geo.ResourceTypeStone, Amount: 25},
			},
		},
		Effects: func(e Constructible, m *Civ) {
			if pt, ok := e.(peopleThing); ok {
				if g := pt.GetGoverningPeople(); g != nil {
					g.Gold += max(2, e.GetPopulation()/180)
				}
				if cult := pt.GetCulture(); cult != nil {
					cult.Prestige += 0.35
				}
			}
		},
		Description: "Produces regional appellation crafts, dyed textiles, and masterworks.",
	}

	BlueprintHarbor = &ConstructionBlueprint{
		Name: "Grand Harbor",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 65},
				{Type: geo.ResourceTypeStone, Amount: 40},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			r := e.GetRegionID()
			return r >= 0 && r < len(m.RegCellTypes.Values) && m.RegCellTypes.Values[r] == geo.CellTypeCoastalLand
		},
		Effects: func(e Constructible, m *Civ) {
			if pt, ok := e.(peopleThing); ok {
				if g := pt.GetGoverningPeople(); g != nil {
					g.Gold += max(3, e.GetPopulation()/140)
				}
			}
		},
		Description: "Unlocks long-distance ocean-current maritime trade and naval wealth.",
	}

	BlueprintGrandBazaar = &ConstructionBlueprint{
		Name: "Grand Bazaar",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeWood, Amount: 60},
				{Type: geo.ResourceTypeStone, Amount: 60},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			return e.GetPopulation() >= 1500
		},
		Effects: func(e Constructible, m *Civ) {
			if pt, ok := e.(peopleThing); ok {
				if g := pt.GetGoverningPeople(); g != nil {
					g.Gold += max(5, e.GetPopulation()/110)
					g.Satisfaction.Add(0.01)
				}
				if cult := pt.GetCulture(); cult != nil {
					cult.Prestige += 0.45
				}
			}
		},
		Description: "A bustling emporium of exotic spices, dyes, and merchant guilds.",
	}

	BlueprintArcaneSpire = &ConstructionBlueprint{
		Name: "Arcane Spire",
		Cost: &ConstructionCost{
			ResourceTypes: []ResTypeAmount{
				{Type: geo.ResourceTypeStone, Amount: 80},
				{Type: geo.ResourceTypeMetal, Amount: 20},
			},
		},
		Requires: func(e Constructible, m *Civ) bool {
			r := e.GetRegionID()
			return m.MagicLevel != MagicNone && r >= 0 && r < len(m.LeyIntensity) && m.LeyIntensity[r] >= 0.48
		},
		Effects: func(e Constructible, m *Civ) {
			if pt, ok := e.(peopleThing); ok {
				if cult := pt.GetCulture(); cult != nil {
					cult.Prestige += 0.65
				}
			}
		},
		Description: "Channels tectonic ley energy to ward the city and empower mages.",
	}

	AllBlueprints = []*ConstructionBlueprint{
		BlueprintHut,
		BlueprintGranary,
		BlueprintWalls,
		BlueprintAquaeduct,
		BlueprintQuarry,
		BlueprintMine,
		BlueprintLumberyard,
		BlueprintGemMine,
		BlueprintMarket,
		BlueprintLibrary,
		BlueprintWorkshop,
		BlueprintHarbor,
		BlueprintGrandBazaar,
		BlueprintArcaneSpire,
	}
)

func (p *Project) String() string {
	return fmt.Sprintf("%s (%.1f%%)", p.Blueprint.Name, p.Progress*100)
}
