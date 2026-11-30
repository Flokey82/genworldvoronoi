package civ2

// MagicLevel controls the prevalence of ley lines, arcane traditions, and mythic threats.
type MagicLevel int

const (
	MagicNone   MagicLevel = iota // Purely historical/mundane world
	MagicSubtle                   // Low/subtle fantasy (rare ley nexuses, occasional archmages & beasts)
	MagicMythic                   // High/mythic fantasy (prominent arcane orders, ley architecture, wyrms)
)

func (ml MagicLevel) String() string {
	switch ml {
	case MagicNone:
		return "None"
	case MagicSubtle:
		return "Subtle"
	case MagicMythic:
		return "Mythic"
	default:
		return "Subtle"
	}
}

// CivConfig is a struct that holds all configuration options for civilization generation.
type CivConfig struct {
	NumCultures              int  // (Min) Number of generated cultures
	NumOrganizedReligions    int  // (Min) Number of generated religions
	NumEmpires               int  // Number of generated territories
	NumCities                int  // Number of generated cities (regions)
	NumCityStates            int  // Number of generated city states
	NumMiningTowns           int  // Number of generated mining towns
	NumMiningGemsTowns       int  // Number of generated (gem) mining towns
	NumQuarryTowns           int  // Number of generated quarry towns
	NumFarmingTowns          int  // Number of generated farming towns
	NumTradingTowns          int  // Number of generated trading towns
	NumDesertOasis           int  // Number of generated desert oases
	NumTribes                int  // Number of generated tribes
	EnableCityAging          bool // Enable city aging
	EnableOrganizedReligions bool // Enable organized religion generation

	// In case of disaster, overpopulation, etc. a percentage of the population might migrate to a new location.
	MigrationOverpopulationExcessPopulationFactor float64 // Factor of excess population to migrate in case of overpopulation.
	MigrationOverpopulationMinPopulationFactor    float64 // Minimum factor of total population to migrate in case of overpopulation.
	MigrationToNClosestCities                     int     // Number of the N closest cities to migrate to (in case of disaster)
	MigrationToNewSettlementWithinNRegions        int     // Depth of graph traversal for finding a suitable new settlement location.
	MigrationFatalityChance                       float64 // Chance of death during migration per region traversed.
	SeedEntities                            bool       // Enable legacy pre-seeding of cities, empires, etc. If false, turns on Cradle of Civilization mode.
	MagicLevel                              MagicLevel // Configurable fantasy/magic intensity (default: MagicSubtle)
	PackDirs                                []string   // Optional directories to auto-discover drop-in content packs
	DisabledPacks                           []string   // Optional list of pack IDs to start disabled
}

// NewCivConfig returns a new config for civilization generation.
func NewCivConfig() *CivConfig {
	return &CivConfig{
		NumCultures:              30,
		NumOrganizedReligions:    20,
		NumEmpires:               10,
		NumCities:                150,
		NumCityStates:            150,
		NumMiningTowns:           60,
		NumMiningGemsTowns:       60,
		NumQuarryTowns:           60,
		NumFarmingTowns:          60,
		NumTradingTowns:          10,
		NumDesertOasis:           10,
		NumTribes:                30,
		EnableCityAging:          true,
		EnableOrganizedReligions: true,
		MigrationOverpopulationExcessPopulationFactor: 1.2,
		MigrationOverpopulationMinPopulationFactor:    0.1,
		MigrationToNClosestCities:                     10,
		MigrationToNewSettlementWithinNRegions:        10,
		MigrationFatalityChance:                       0.02,
		SeedEntities:                            true,
		MagicLevel:                              MagicSubtle,
		PackDirs:                                []string{"packs"},
	}
}
