package bio

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Flokey82/genworldvoronoi/geo"
)

// SpeciesTrait is a bitmask describing the practical, culinary, textile,
// medicinal, and arcane yields of a species.
type SpeciesTrait uint64

const (
	TraitNone SpeciesTrait = 0

	// Culinary / Food yields
	TraitGrain        SpeciesTrait = 1 << iota // Cereal grains (wheat, millet, barley equivalents)
	TraitTuber                                 // Starchy roots & tubers
	TraitFruit                                 // Fruits & berries
	TraitNut                                   // Nuts & rich seeds
	TraitLeafyVeg                              // Greens, stalks, shoots
	TraitSpice                                 // Aromatic/pungent spices
	TraitHerb                                  // Culinary herbs
	TraitOilSeed                               // Cooking & lamp oils
	TraitSweetener                             // Honey, sap, sweet nectar
	TraitMeat                                  // Edible meat/game/poultry
	TraitDairy                                 // Milk, cheese, butter, yogurt
	TraitEggs                                  // Edible eggs
	TraitSeafood                               // Fish, shellfish, crustaceans
	TraitEdibleFungus                          // Choice edible mushrooms
	TraitFermenter                             // Brewing yeast, cheese mold, koji

	// Clothing, Textile, Architecture & Craft materials
	TraitPlantFiber      // Flax, cotton, hemp, reed, barkcloth
	TraitWool            // Shearable fleece/wool
	TraitFur             // Insulating pelt/fur
	TraitHide            // Leather/tannable hide
	TraitSilk            // Spun silk thread
	TraitMyceliumLeather // Tough fibrous bracket-fungus felt/leather
	TraitTimber          // Structural wood/bamboo/reed
	TraitDye             // Natural pigment source

	// Medicine, Poison, Ritual & Arcane
	TraitMedicinal      // Healing salves & poultices
	TraitPoisonous      // Toxic / assassin-grade alkaloids
	TraitNarcotic       // Ritual incense / trance brews
	TraitBioluminescent // Naturally glowing
	TraitArcane         // Ley-touched magical properties
)

// Has reports whether all bits in t are present on the receiver.
func (st SpeciesTrait) Has(t SpeciesTrait) bool {
	return st&t == t
}

// TraitNames returns human-readable labels for all active traits.
func (st SpeciesTrait) TraitNames() []string {
	type pair struct {
		bit  SpeciesTrait
		name string
	}
	all := []pair{
		{TraitGrain, "grain"},
		{TraitTuber, "tuber"},
		{TraitFruit, "fruit"},
		{TraitNut, "nut"},
		{TraitLeafyVeg, "vegetable"},
		{TraitSpice, "spice"},
		{TraitHerb, "herb"},
		{TraitOilSeed, "oil"},
		{TraitSweetener, "sweetener"},
		{TraitMeat, "meat"},
		{TraitDairy, "dairy"},
		{TraitEggs, "eggs"},
		{TraitSeafood, "seafood"},
		{TraitEdibleFungus, "edible mushroom"},
		{TraitFermenter, "fermenter"},
		{TraitPlantFiber, "plant fiber"},
		{TraitWool, "wool"},
		{TraitFur, "fur"},
		{TraitHide, "hide"},
		{TraitSilk, "silk"},
		{TraitMyceliumLeather, "mycelium leather"},
		{TraitTimber, "timber"},
		{TraitDye, "natural dye"},
		{TraitMedicinal, "medicinal"},
		{TraitPoisonous, "poisonous"},
		{TraitNarcotic, "ritual incense"},
		{TraitBioluminescent, "bioluminescent"},
		{TraitArcane, "ley-touched"},
	}
	var out []string
	for _, p := range all {
		if st.Has(p.bit) {
			out = append(out, p.name)
		}
	}
	return out
}

// SpeciesUseProfile holds the sensory, material, and utility attributes of a species
// consumed by civilization systems (clothing, cuisine, architecture, trade, storytelling).
type SpeciesUseProfile struct {
	Traits         SpeciesTrait `json:"traits"`
	Archetype      string       `json:"archetype,omitempty"`
	PartName       string       `json:"part_name,omitempty"`
	MaterialName   string       `json:"material_name,omitempty"`
	FlavorProfile  string       `json:"flavor_profile,omitempty"`
	TextureProfile string       `json:"texture_profile,omitempty"`
	DyeColor       string       `json:"dye_color,omitempty"`
	DyeHex         string       `json:"dye_hex,omitempty"`
	Domesticable   bool         `json:"domesticable,omitempty"`
	Procedural     bool         `json:"procedural,omitempty"`
	HabitatCount   int          `json:"habitat_count,omitempty"`
}

// RegionalEcology summarizes the available flora, fauna, and fungi within a
// set of regions (e.g., a culture's territory plus adjacent coastal waters),
// ordered from most abundant to least abundant.
type RegionalEcology struct {
	Grains           []*Species
	Tubers           []*Species
	Fruits           []*Species
	Nuts             []*Species
	Vegetables       []*Species
	Spices           []*Species
	Herbs            []*Species
	Oils             []*Species
	Sweeteners       []*Species
	Meats            []*Species
	Dairy            []*Species
	Eggs             []*Species
	Seafood          []*Species
	EdibleFungi      []*Species
	Fermenters       []*Species
	PlantFibers      []*Species
	Wools            []*Species
	Furs             []*Species
	Hides            []*Species
	Silks            []*Species
	MyceliumLeathers []*Species
	Timbers          []*Species
	Dyes             []*Species
	Medicinals       []*Species
	Poisons          []*Species
	ArcaneSpecies    []*Species
}

// SpeciesSummary is a JSON-friendly snapshot of a species for the UI Field Guide.
type SpeciesSummary struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	Kingdom        string   `json:"kingdom"`
	Family         string   `json:"family"`
	Archetype      string   `json:"archetype"`
	Ecosphere      string   `json:"ecosphere"`
	Traits         []string `json:"traits"`
	FlavorProfile  string   `json:"flavor_profile,omitempty"`
	TextureProfile string   `json:"texture_profile,omitempty"`
	MaterialName   string   `json:"material_name,omitempty"`
	DyeColor       string   `json:"dye_color,omitempty"`
	DyeHex         string   `json:"dye_hex,omitempty"`
	Domesticable   bool     `json:"domesticable"`
	Procedural     bool     `json:"procedural"`
	HabitatCount   int      `json:"habitat_count"`
	OriginRegion   int      `json:"origin_region"`
	OriginLat      float64  `json:"origin_lat"`
	OriginLon      float64  `json:"origin_lon"`
}

type dyeSwatch struct {
	name string
	hex  string
}

var (
	floraDyes = []dyeSwatch{
		{"Saffron Gold", "#d4a017"},
		{"Woad Indigo", "#2b4c7e"},
		{"Madder Crimson", "#9b2335"},
		{"Weld Ochre", "#c88a2b"},
		{"Moss Verdigris", "#3f704d"},
		{"Sun-Marigold", "#e07a24"},
		{"Heather Plum", "#6d3b6e"},
		{"Bark Russet", "#7c4728"},
	}
	marineDyes = []dyeSwatch{
		{"Murex Tyrian Purple", "#5c1a4a"},
		{"Reef Vermilion", "#b8332a"},
		{"Abyssal Cobalt", "#1d4e89"},
		{"Kelp Teal", "#1f6f78"},
		{"Sepia Ink", "#3d2c2e"},
	}
	fungiDyes = []dyeSwatch{
		{"Amber-Spore Ochre", "#c47d2b"},
		{"Charcoal-Cap Slate", "#3b424c"},
		{"Glow-Spore Violet", "#6b4c9a"},
		{"Blood-Gill Scarlet", "#8e1b2d"},
		{"Lichen Sage", "#5c7a62"},
		{"Cinder Umber", "#5e4332"},
	}
)

type ecologyNiche struct {
	archetype    string
	kingdom      SpeciesKingdom
	family       SpeciesFamily
	size         SpeciesSize
	digestion    DigestiveSystem
	ecosphere    EcosphereType
	traits       SpeciesTrait
	domesticable bool
	minTemp      float64
	maxTemp      float64
	minRainFrac  float64 // fraction of MaxPrecipitation
	maxRainFrac  float64
	minElev      float64 // 0..1 for land, -1..0 for ocean
	maxElev      float64
	coastalOnly  bool
	arcaneOnly   bool
	prefixes     []string
	roots        []string
	partName     string
	materialKind string
	flavors      []string
	textures     []string
}

var proceduralNiches = []ecologyNiche{
	// === FLORA: Staple Grains & Tubers ===
	{
		archetype: "cold_grain", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyGrass,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitGrain, domesticable: true,
		minTemp: -6, maxTemp: 14, minRainFrac: 0.12, maxRainFrac: 0.75, minElev: 0.0, maxElev: 0.65,
		prefixes: []string{"Frost", "Winter", "Silver", "Highland", "Bearded", "Iron"},
		roots:    []string{"Barley", "Rye", "Oat", "Spelt", "Brome"},
		partName: "grain",
		flavors: []string{"nutty", "earthy", "malty"}, textures: []string{"hearty", "chewy"},
	},
	{
		archetype: "temperate_grain", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyGrass,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitGrain | TraitOilSeed, domesticable: true,
		minTemp: 6, maxTemp: 24, minRainFrac: 0.18, maxRainFrac: 0.75, minElev: 0.0, maxElev: 0.50,
		prefixes: []string{"Golden", "Meadow", "Amber", "Sun", "Crested", "Valley"},
		roots:    []string{"Wheat", "Emmer", "Einkorn", "Millet", "Grain"},
		partName: "grain",
		flavors: []string{"sweet", "nutty", "mild"}, textures: []string{"soft", "fluffy"},
	},
	{
		archetype: "wet_grain", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyReed,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand | EcosphereTypeRiver,
		traits: TraitGrain, domesticable: true,
		minTemp: 15, maxTemp: 38, minRainFrac: 0.40, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.35,
		prefixes: []string{"River", "Monsoon", "Jade", "Pearl", "Marsh", "Delta"},
		roots:    []string{"Rice", "Sedge-Grain", "Reed-Millet", "Paddy-Corn"},
		partName: "grain",
		flavors: []string{"delicate", "fragrant", "sweet"}, textures: []string{"sticky", "tender"},
	},
	{
		archetype: "arid_grain", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyGrass,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitGrain | TraitSweetener, domesticable: true,
		minTemp: 18, maxTemp: 42, minRainFrac: 0.02, maxRainFrac: 0.32, minElev: 0.0, maxElev: 0.55,
		prefixes: []string{"Dune", "Red", "Sun", "Ochre", "Dryland", "Steppe"},
		roots:    []string{"Sorghum", "Teff", "Millet", "Amaranth"},
		partName: "grain", materialKind: "arid stalk",
		flavors: []string{"toasty", "nutty", "earthy"}, textures: []string{"crisp", "dense"},
	},
	{
		archetype: "root_tuber", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyHerb,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitTuber | TraitLeafyVeg, domesticable: true,
		minTemp: -4, maxTemp: 28, minRainFrac: 0.12, maxRainFrac: 0.85, minElev: 0.0, maxElev: 0.75,
		prefixes: []string{"Crag", "Earth", "Copper", "Purple", "Hearth", "Cloud"},
		roots:    []string{"Yam", "Tuber", "Taro", "Parsnip", "Cassava", "Turnip"},
		partName: "root",
		flavors: []string{"starchy", "sweet", "earthy"}, textures: []string{"creamy", "firm"},
	},

	// === FLORA: Fruits, Nuts, Vegetables ===
	{
		archetype: "orchard_fruit", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyTree,
		size: SpeciesSizeMedium, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitFruit | TraitTimber | TraitSweetener, domesticable: true,
		minTemp: 4, maxTemp: 30, minRainFrac: 0.20, maxRainFrac: 0.90, minElev: 0.0, maxElev: 0.55,
		prefixes: []string{"Honey", "Crimson", "Sun", "Frost", "Orchard", "Gilded"},
		roots:    []string{"Plum", "Fig", "Pear", "Apricot", "Quince", "Pomegranate", "Date-Palm"},
		partName: "fruit", materialKind: "fruitwood",
		flavors: []string{"sweet", "tart", "floral"}, textures: []string{"juicy", "crisp"},
	},
	{
		archetype: "wild_berry", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyShrub,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitFruit | TraitDye | TraitMedicinal, domesticable: false,
		minTemp: -10, maxTemp: 24, minRainFrac: 0.15, maxRainFrac: 0.90, minElev: 0.0, maxElev: 0.70,
		prefixes: []string{"Ash", "Frost", "Thorn", "Mist", "Briar", "Cinder"},
		roots:    []string{"Berry", "Currant", "Bramble", "Elder", "Juniper"},
		partName: "berry",
		flavors: []string{"tart", "aromatic", "bright"}, textures: []string{"juicy", "bursting"},
	},
	{
		archetype: "nut_oil_tree", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyTree,
		size: SpeciesSizeLarge, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitNut | TraitOilSeed | TraitTimber, domesticable: true,
		minTemp: 6, maxTemp: 32, minRainFrac: 0.12, maxRainFrac: 0.75, minElev: 0.0, maxElev: 0.55,
		prefixes: []string{"Silver", "Hill", "Iron", "Olive", "Amber", "Stone"},
		roots:    []string{"Walnut", "Chestnut", "Olive", "Almond", "Hazel", "Pistachio"},
		partName: "nut", materialKind: "hardwood",
		flavors: []string{"rich", "buttery", "savory"}, textures: []string{"crunchy", "oily"},
	},

	// === FLORA: Textile Fibers, Dyes, Spices, Herbs & Timber ===
	{
		archetype: "temperate_fiber", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyHerb,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitPlantFiber | TraitOilSeed, domesticable: true,
		minTemp: 2, maxTemp: 22, minRainFrac: 0.20, maxRainFrac: 0.80, minElev: 0.0, maxElev: 0.55,
		prefixes: []string{"Blue", "Dew", "Valley", "Loom", "Pale", "Silver"},
		roots:    []string{"Flax", "Hemp", "Nettle", "Bast"},
		partName: "fiber", materialKind: "linen",
		flavors: []string{"nutty", "mild"}, textures: []string{"crisp", "fine"},
	},
	{
		archetype: "warm_fiber", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyShrub,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitPlantFiber | TraitOilSeed, domesticable: true,
		minTemp: 18, maxTemp: 40, minRainFrac: 0.10, maxRainFrac: 0.70, minElev: 0.0, maxElev: 0.45,
		prefixes: []string{"Sun", "Cloud", "Ivory", "Silk", "Desert", "Monsoon"},
		roots:    []string{"Cotton", "Kapok", "Agave", "Ramie"},
		partName: "boll", materialKind: "cotton",
		flavors: []string{"mild", "earthy"}, textures: []string{"soft", "airy"},
	},
	{
		archetype: "wet_timber_fiber", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyReed,
		size: SpeciesSizeLarge, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand | EcosphereTypeRiver,
		traits: TraitTimber | TraitPlantFiber | TraitLeafyVeg, domesticable: true,
		minTemp: 14, maxTemp: 38, minRainFrac: 0.45, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.45,
		prefixes: []string{"Giant", "Jade", "River", "Whispering", "Emerald", "Golden"},
		roots:    []string{"Bamboo", "Cane", "Palm-Reed", "Papyrus"},
		partName: "shoot", materialKind: "woven cane",
		flavors: []string{"fresh", "mild", "green"}, textures: []string{"crisp", "tender"},
	},
	{
		archetype: "spice_plant", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyVine,
		size: SpeciesSizeSmall, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitSpice | TraitMedicinal | TraitDye, domesticable: true,
		minTemp: 16, maxTemp: 40, minRainFrac: 0.15, maxRainFrac: 0.95, minElev: 0.0, maxElev: 0.55,
		prefixes: []string{"Dusk", "Ember", "Crimson", "Star", "Saffron", "Volcanic"},
		roots:    []string{"Pepper", "Cardamom", "Clove", "Cinnamon", "Ginger", "Saffron"},
		partName: "pod",
		flavors: []string{"spicy", "aromatic", "pungent", "warm"}, textures: []string{"crisp", "fragrant"},
	},
	{
		archetype: "culinary_herb", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyHerb,
		size: SpeciesSizeTiny, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitHerb | TraitMedicinal | TraitLeafyVeg, domesticable: true,
		minTemp: -2, maxTemp: 32, minRainFrac: 0.08, maxRainFrac: 0.85, minElev: 0.0, maxElev: 0.70,
		prefixes: []string{"Wild", "Mountain", "Sea", "Silver", "Sweet", "Bitter"},
		roots:    []string{"Sage", "Thyme", "Mint", "Fennel", "Sorrel", "Rosemary", "Garlic"},
		partName: "leaf",
		flavors: []string{"aromatic", "herbal", "pungent", "savory"}, textures: []string{"tender", "crisp"},
	},
	{
		archetype: "dye_bloom", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyFlower,
		size: SpeciesSizeTiny, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitDye | TraitHerb | TraitSweetener, domesticable: true,
		minTemp: 2, maxTemp: 36, minRainFrac: 0.10, maxRainFrac: 0.85, minElev: 0.0, maxElev: 0.65,
		prefixes: []string{"Royal", "Dawn", "Indigo", "Scarlet", "Ochre", "Velvet"},
		roots:    []string{"Woad", "Madder", "Lotus", "Safflower", "Hibiscus", "Iris"},
		partName: "blossom",
		flavors: []string{"floral", "sweet", "bitter"}, textures: []string{"delicate", "silky"},
	},
	{
		archetype: "timber_giant", kingdom: SpeciesKingdomFlora, family: SpeciesFamilyTree,
		size: SpeciesSizeHuge, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitTimber | TraitSweetener | TraitPlantFiber, domesticable: false,
		minTemp: -12, maxTemp: 30, minRainFrac: 0.25, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.68,
		prefixes: []string{"Ironbark", "Redwood", "Storm", "Silver", "Amber", "Highland"},
		roots:    []string{"Cedar", "Oak", "Pine", "Teak", "Cypress", "Birch"},
		partName: "bark", materialKind: "barkcloth",
		flavors: []string{"resinous", "sweet", "woody"}, textures: []string{"firm", "fibrous"},
	},
	{
		archetype: "desert_succulent", kingdom: SpeciesKingdomFlora, family: SpeciesFamilySucculent,
		size: SpeciesSizeMedium, digestion: DigestivePhotosynthetic, ecosphere: EcosphereTypeLand,
		traits: TraitFruit | TraitPlantFiber | TraitMedicinal | TraitSweetener, domesticable: false,
		minTemp: 16, maxTemp: 45, minRainFrac: 0.0, maxRainFrac: 0.22, minElev: 0.0, maxElev: 0.55,
		prefixes: []string{"Sun", "Glass", "Red", "Spine", "Mirage", "Canyon"},
		roots:    []string{"Aloe", "Prickly-Pear", "Agave", "Saguaro", "Yucca"},
		partName: "pad", materialKind: "agave cord",
		flavors: []string{"sweet", "tart", "cool"}, textures: []string{"juicy", "crisp"},
	},

	// === FAUNA: Pastoral Wool/Milk/Hide/Fur, Silk, Game & Seafood ===
	{
		archetype: "cold_herd", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyMammal,
		size: SpeciesSizeLarge, digestion: DigestiveSystemHerbivore, ecosphere: EcosphereTypeLand,
		traits: TraitMeat | TraitDairy | TraitWool | TraitFur | TraitHide, domesticable: true,
		minTemp: -24, maxTemp: 10, minRainFrac: 0.05, maxRainFrac: 0.75, minElev: 0.0, maxElev: 0.85,
		prefixes: []string{"Silverback", "Frost", "Tundra", "Glacier", "Shaggy", "Highland"},
		roots:    []string{"Yak", "Caribou", "Musk-Ox", "Snow-Ram", "Elk"},
		partName: "fleece", materialKind: "heavy wool & fur",
		flavors: []string{"rich", "gamey", "savory"}, textures: []string{"tender", "hearty"},
	},
	{
		archetype: "temperate_herd", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyMammal,
		size: SpeciesSizeLarge, digestion: DigestiveSystemHerbivore, ecosphere: EcosphereTypeLand,
		traits: TraitMeat | TraitDairy | TraitWool | TraitHide, domesticable: true,
		minTemp: 2, maxTemp: 26, minRainFrac: 0.12, maxRainFrac: 0.80, minElev: 0.0, maxElev: 0.65,
		prefixes: []string{"Meadow", "Horned", "Amber", "Steppe", "Valley", "Golden"},
		roots:    []string{"Aurochs", "Ram", "Goat", "Steed", "Ibex", "Hart"},
		partName: "fleece", materialKind: "woven wool",
		flavors: []string{"savory", "rich", "mild"}, textures: []string{"tender", "juicy"},
	},
	{
		archetype: "arid_herd", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyMammal,
		size: SpeciesSizeLarge, digestion: DigestiveSystemHerbivore, ecosphere: EcosphereTypeLand,
		traits: TraitMeat | TraitDairy | TraitWool | TraitHide, domesticable: true,
		minTemp: 16, maxTemp: 44, minRainFrac: 0.0, maxRainFrac: 0.28, minElev: 0.0, maxElev: 0.55,
		prefixes: []string{"Dune", "Ochre", "Long-Strider", "Sun", "Sands", "Nomad"},
		roots:    []string{"Dromedary", "Oryx", "Sand-Goat", "Gazelle", "Camelid"},
		partName: "hair", materialKind: "fine camel-hair",
		flavors: []string{"savory", "lean", "earthy"}, textures: []string{"firm", "tender"},
	},
	{
		archetype: "fur_bearer", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyRodent,
		size: SpeciesSizeSmall, digestion: DigestiveSystemHerbivore, ecosphere: EcosphereTypeLand,
		traits: TraitFur | TraitMeat | TraitHide, domesticable: false,
		minTemp: -20, maxTemp: 18, minRainFrac: 0.15, maxRainFrac: 0.90, minElev: 0.0, maxElev: 0.75,
		prefixes: []string{"Sable", "Snow", "Pine", "River", "Ash", "Ermine"},
		roots:    []string{"Marten", "Beaver", "Fox", "Hare", "Mink", "Chinchilla"},
		partName: "pelt", materialKind: "soft fur",
		flavors: []string{"savory", "lean"}, textures: []string{"tender", "delicate"},
	},
	{
		archetype: "game_fowl", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyBird,
		size: SpeciesSizeSmall, digestion: DigestiveSystemOmnivore, ecosphere: EcosphereTypeLand,
		traits: TraitMeat | TraitEggs, domesticable: true,
		minTemp: -8, maxTemp: 38, minRainFrac: 0.08, maxRainFrac: 0.95, minElev: 0.0, maxElev: 0.70,
		prefixes: []string{"Crested", "Copper", "Marsh", "Golden", "Heath", "Storm"},
		roots:    []string{"Pheasant", "Goose", "Quail", "Bustard", "Duck", "Grouse"},
		partName: "breast",
		flavors: []string{"savory", "rich", "mild"}, textures: []string{"juicy", "tender"},
	},
	{
		archetype: "silk_spinner", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyInsect,
		size: SpeciesSizeTiny, digestion: DigestiveSystemHerbivore, ecosphere: EcosphereTypeLand,
		traits: TraitSilk | TraitDye, domesticable: true,
		minTemp: 10, maxTemp: 36, minRainFrac: 0.22, maxRainFrac: 0.95, minElev: 0.0, maxElev: 0.45,
		prefixes: []string{"Moon", "Golden", "Mulberry", "Velvet", "Spindle", "Cloud"},
		roots:    []string{"Silkmoth", "Weaver-Moth", "Loom-Spider", "Silk-Beetle"},
		partName: "cocoon", materialKind: "spun silk",
		flavors: []string{"nutty"}, textures: []string{"crisp"},
	},
	{
		archetype: "honey_insect", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyInsect,
		size: SpeciesSizeTiny, digestion: DigestiveSystemHerbivore, ecosphere: EcosphereTypeLand,
		traits: TraitSweetener | TraitMedicinal, domesticable: true,
		minTemp: 2, maxTemp: 36, minRainFrac: 0.12, maxRainFrac: 0.85, minElev: 0.0, maxElev: 0.60,
		prefixes: []string{"Amber", "Clover", "Heather", "Sun", "Wild", "Orchard"},
		roots:    []string{"Honeybee", "Nectar-Bee", "Comb-Wasp"},
		partName: "honey",
		flavors: []string{"sweet", "floral", "rich"}, textures: []string{"silky", "sticky"},
	},
	{
		archetype: "coastal_fish", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyFish,
		size: SpeciesSizeMedium, digestion: DigestiveSystemOmnivore, ecosphere: EcosphereTypeOcean,
		traits: TraitSeafood | TraitOilSeed, domesticable: false,
		minTemp: -6, maxTemp: 34, minRainFrac: 0.0, maxRainFrac: 1.0, minElev: -0.45, maxElev: 0.0,
		coastalOnly: true,
		prefixes:    []string{"Silver", "Tide", "Azure", "Cold-Current", "Reef", "Spotted"},
		roots:       []string{"Salmon", "Herring", "Cod", "Mackerel", "Tuna", "Bream"},
		partName:    "fillet",
		flavors:     []string{"briny", "savory", "rich"}, textures: []string{"flaky", "tender"},
	},
	{
		archetype: "river_fish", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyFish,
		size: SpeciesSizeSmall, digestion: DigestiveSystemOmnivore, ecosphere: EcosphereTypeRiver | EcosphereTypeLake,
		traits: TraitSeafood | TraitEggs, domesticable: false,
		minTemp: -4, maxTemp: 34, minRainFrac: 0.10, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.65,
		prefixes: []string{"Speckled", "Brook", "Amber", "Glass", "Jade", "Swift"},
		roots:    []string{"Trout", "Sturgeon", "Carp", "Perch", "Eel", "Catfish"},
		partName: "fillet",
		flavors:  []string{"sweet", "delicate", "savory"}, textures: []string{"flaky", "soft"},
	},
	{
		archetype: "dye_shellfish", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyMollusk,
		size: SpeciesSizeSmall, digestion: DigestiveSystemHerbivore, ecosphere: EcosphereTypeOcean,
		traits: TraitSeafood | TraitDye | TraitSilk, domesticable: false,
		minTemp: 4, maxTemp: 34, minRainFrac: 0.0, maxRainFrac: 1.0, minElev: -0.35, maxElev: 0.0,
		coastalOnly: true,
		prefixes:    []string{"Scarlet", "Royal", "Pearl", "Tide", "Deep", "Gilded"},
		roots:       []string{"Murex", "Whelk", "Oyster", "Mussel", "Abalone", "Conch"},
		partName:    "shell", materialKind: "sea-silk",
		flavors:     []string{"briny", "sweet", "savory"}, textures: []string{"tender", "chewy"},
	},
	{
		archetype: "coastal_crustacean", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyCrustacean,
		size: SpeciesSizeSmall, digestion: DigestiveSystemOmnivore, ecosphere: EcosphereTypeOcean,
		traits: TraitSeafood, domesticable: false,
		minTemp: -2, maxTemp: 34, minRainFrac: 0.0, maxRainFrac: 1.0, minElev: -0.35, maxElev: 0.0,
		coastalOnly: true,
		prefixes:    []string{"Red", "King", "Rock", "Kelp", "Spiny", "Blue"},
		roots:       []string{"Crab", "Lobster", "Prawn", "Langoustine"},
		partName:    "claw",
		flavors:     []string{"sweet", "briny", "buttery"}, textures: []string{"firm", "succulent"},
	},
	{
		archetype: "venom_reptile", kingdom: SpeciesKingdomFauna, family: SpeciesFamilyReptileSerpent,
		size: SpeciesSizeSmall, digestion: DigestiveSystemCarnivore, ecosphere: EcosphereTypeLand,
		traits: TraitPoisonous | TraitHide | TraitMedicinal, domesticable: false,
		minTemp: 12, maxTemp: 44, minRainFrac: 0.0, maxRainFrac: 0.90, minElev: 0.0, maxElev: 0.55,
		prefixes: []string{"Ash", "Emerald", "Sand", "Horned", "Black", "Cinder"},
		roots:    []string{"Viper", "Adder", "Cobra", "Krait", "Basilisk-Lizard"},
		partName: "scales", materialKind: "scaled hide",
		flavors:  []string{"bitter", "sharp"}, textures: []string{"firm"},
	},

	// === FUNGI / MUSHROOMS: Edible, Fermenting, Mycelium-Leather, Medicinal, Poisonous & Arcane ===
	{
		archetype: "edible_mushroom", kingdom: SpeciesKingdomFunga, family: SpeciesFamilyMushroom,
		size: SpeciesSizeSmall, digestion: DigestiveDecomposer, ecosphere: EcosphereTypeLand,
		traits: TraitEdibleFungus | TraitSpice, domesticable: true,
		minTemp: -6, maxTemp: 28, minRainFrac: 0.25, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.72,
		prefixes: []string{"Amber-Cap", "Golden", "Velvet", "Moss", "Pine", "Honey", "Cloud-Ear"},
		roots:    []string{"Chanterelle", "Morel", "Truffle", "Bolete", "Mushroom", "Puffball"},
		partName: "cap",
		flavors:  []string{"savory", "earthy", "nutty", "woodsy", "umami"}, textures: []string{"velvety", "meaty", "tender"},
	},
	{
		archetype: "ferment_fungus", kingdom: SpeciesKingdomFunga, family: SpeciesFamilyMold,
		size: SpeciesSizeTiny, digestion: DigestiveDecomposer, ecosphere: EcosphereTypeLand,
		traits: TraitFermenter | TraitMedicinal, domesticable: true,
		minTemp: -8, maxTemp: 34, minRainFrac: 0.10, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.75,
		prefixes: []string{"Cellar", "Golden", "Frost", "Orchard", "Amber", "Wild"},
		roots:    []string{"Koji", "Brew-Yeast", "Cask-Mold", "Rind-Bloom", "Starter-Spore"},
		partName: "culture",
		flavors:  []string{"tangy", "complex", "malty", "savory"}, textures: []string{"creamy", "velvety"},
	},
	{
		archetype: "leather_fungus", kingdom: SpeciesKingdomFunga, family: SpeciesFamilyMushroom,
		size: SpeciesSizeMedium, digestion: DigestiveDecomposer, ecosphere: EcosphereTypeLand,
		traits: TraitMyceliumLeather | TraitDye, domesticable: true,
		minTemp: -4, maxTemp: 30, minRainFrac: 0.30, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.65,
		prefixes: []string{"Iron-Shelf", "Tinder", "Bark", "Shadow", "Rain", "Oak-Plate"},
		roots:    []string{"Polypore", "Bracket-Cap", "Amadou", "Shelf-Fungus"},
		partName: "mycelium", materialKind: "mycelium leather",
		flavors:  []string{"woody", "bitter"}, textures: []string{"supple", "tough"},
	},
	{
		archetype: "medicinal_mushroom", kingdom: SpeciesKingdomFunga, family: SpeciesFamilyMushroom,
		size: SpeciesSizeSmall, digestion: DigestiveDecomposer, ecosphere: EcosphereTypeLand,
		traits: TraitMedicinal | TraitEdibleFungus | TraitDye, domesticable: false,
		minTemp: -10, maxTemp: 30, minRainFrac: 0.22, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.80,
		prefixes: []string{"Silver-Gill", "Heartwood", "Dew", "Cloud", "Sage", "Lichen"},
		roots:    []string{"Reishi", "Lion-Mane", "Birch-Cap", "Balm-Fungus"},
		partName: "cap",
		flavors:  []string{"earthy", "bitter", "aromatic"}, textures: []string{"firm", "velvety"},
	},
	{
		archetype: "venom_toadstool", kingdom: SpeciesKingdomFunga, family: SpeciesFamilyMushroom,
		size: SpeciesSizeSmall, digestion: DigestiveDecomposer, ecosphere: EcosphereTypeLand,
		traits: TraitPoisonous | TraitDye | TraitNarcotic, domesticable: false,
		minTemp: -6, maxTemp: 32, minRainFrac: 0.20, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.72,
		prefixes: []string{"Pale-Veil", "Widow", "Crimson-Spot", "Whisper", "Night-Dew", "Grave"},
		roots:    []string{"Toadstool", "Angel-Cap", "Nightcap", "Death-Gill", "Spore-Bell"},
		partName: "cap",
		flavors:  []string{"deceptively sweet", "odorless", "acrid"}, textures: []string{"silky", "delicate"},
	},
	{
		archetype: "ley_mushroom", kingdom: SpeciesKingdomFunga, family: SpeciesFamilyMushroom,
		size: SpeciesSizeSmall, digestion: DigestiveDecomposer, ecosphere: EcosphereTypeLand,
		traits: TraitEdibleFungus | TraitBioluminescent | TraitArcane | TraitDye | TraitMedicinal, domesticable: false,
		minTemp: -15, maxTemp: 38, minRainFrac: 0.15, maxRainFrac: 1.0, minElev: 0.0, maxElev: 0.85,
		arcaneOnly: true,
		prefixes:   []string{"Starlight", "Glimmer", "Aether", "Moon-Spore", "Ley-Crown", "Lantern"},
		roots:      []string{"Glow-Cap", "Veil-Mushroom", "Lumen-Morel", "Spore-Lantern"},
		partName:   "glow-cap",
		flavors:    []string{"luminous", "tingling", "honeyed"}, textures: []string{"delicate", "crystalline"},
	},
}

// GenerateProceduralEcology creates biome- and climate-adapted flora, fauna, and fungi
// across the planet's land, rivers, and coastal oceans, ensuring every habitable
// climate has realistic food, textile, dye, timber, medicinal, and fungal species.
func (b *Bio) GenerateProceduralEcology(targetCount int) {
	if targetCount <= 0 {
		targetCount = 72
	}

	elevs := b.Elevation.GetValues()
	rains := b.Rainfall.GetValues()
	maxRain := b.Rainfall.Max
	if maxRain <= 0 {
		maxRain = 1
	}
	maxElev := b.Elevation.Max
	if maxElev <= 0 {
		maxElev = 1
	}
	minElev := b.Elevation.Min
	if minElev >= 0 {
		minElev = -1
	}

	// Precompute coastal ocean regions (ocean cells bordering land) for coastal fisheries & dye mollusks.
	isCoastalOcean := make([]bool, b.SphereMesh.NumRegions)
	outNb := make([]int, 0, 8)
	for r := 0; r < b.SphereMesh.NumRegions; r++ {
		if elevs[r] > 0 {
			continue
		}
		for _, nb := range b.SphereMesh.R_circulate_r(outNb, r) {
			if elevs[nb] > 0 {
				isCoastalOcean[r] = true
				break
			}
		}
	}

	// Check whether tectonic ley lines exist on geo (populated when magic is enabled).
	hasLey := len(b.Geo.LeyIntensity) == b.SphereMesh.NumRegions
	var maxLey float64
	if hasLey {
		for _, v := range b.Geo.LeyIntensity {
			if v > maxLey {
				maxLey = v
			}
		}
	}
	leyActive := hasLey && maxLey > 0.35

	// Filter active niches.
	activeNiches := make([]ecologyNiche, 0, len(proceduralNiches))
	for _, n := range proceduralNiches {
		if n.arcaneOnly && !leyActive {
			continue
		}
		activeNiches = append(activeNiches, n)
	}
	if len(activeNiches) == 0 {
		return
	}

	usedNames := make(map[string]bool)
	for _, s := range b.Species.Objects {
		usedNames[strings.ToLower(s.Name)] = true
	}

	// Track existing origins per archetype so multiple species of the same archetype
	// spread onto different continents/climates rather than stacking in one spot.
	archetypeOrigins := make(map[string][]int)

	// Place at least one species for every active niche, then fill up to targetCount.
	placed := 0
	for i := 0; i < targetCount; i++ {
		niche := activeNiches[i%len(activeNiches)]
		origin := b.pickNicheOrigin(niche, elevs, rains, maxRain, maxElev, minElev, isCoastalOcean, archetypeOrigins[niche.archetype])
		if origin < 0 {
			continue
		}

		sp := b.buildProceduralSpecies(origin, niche, elevs, rains, maxRain, maxElev, minElev, usedNames)
		b.Species.PlaceObjectAt(sp, origin)
		archetypeOrigins[niche.archetype] = append(archetypeOrigins[niche.archetype], origin)
		placed++
	}
	_ = placed
}

func (b *Bio) pickNicheOrigin(
	niche ecologyNiche,
	elevs, rains []float64,
	maxRain, maxElev, minElev float64,
	isCoastalOcean []bool,
	existingOrigins []int,
) int {
	n := b.SphereMesh.NumRegions
	// Sample up to 600 candidate regions deterministically for O(1) speed even on 400k meshes.
	step := 1
	if n > 600 {
		step = n / 600
	}
	offset := b.rand.Intn(step)

	bestRegion := -1
	bestScore := -1.0

	for r := offset; r < n; r += step {
		eco := b.GetEcosphere(r)
		if !niche.ecosphere.isSet(eco) {
			continue
		}
		if niche.coastalOnly && !isCoastalOcean[r] {
			continue
		}

		temp := b.GetRegTemperature(r)
		if temp < niche.minTemp-4 || temp > niche.maxTemp+4 {
			continue
		}

		rainFrac := rains[r] / maxRain
		if eco == EcosphereTypeLand && (rainFrac < niche.minRainFrac-0.08 || rainFrac > niche.maxRainFrac+0.12) {
			continue
		}

		var elevNorm float64
		if elevs[r] >= 0 {
			elevNorm = elevs[r] / maxElev
		} else {
			elevNorm = -elevs[r] / minElev // negative -1..0
		}
		if elevNorm < niche.minElev-0.1 || elevNorm > niche.maxElev+0.1 {
			continue
		}

		// Center-of-niche fitness.
		tempMid := 0.5 * (niche.minTemp + niche.maxTemp)
		tempSpan := math.Max(6.0, 0.5*(niche.maxTemp-niche.minTemp))
		tempFit := math.Max(0, 1.0-math.Abs(temp-tempMid)/(tempSpan*1.5))

		rainMid := 0.5 * (niche.minRainFrac + niche.maxRainFrac)
		rainSpan := math.Max(0.2, 0.5*(niche.maxRainFrac-niche.minRainFrac))
		rainFit := math.Max(0, 1.0-math.Abs(rainFrac-rainMid)/(rainSpan*1.6))

		score := 0.55*tempFit + 0.35*rainFit + 0.10*b.rand.Float64()

		// Bonus for ley-touched niches near ley lines.
		if niche.arcaneOnly && r < len(b.Geo.LeyIntensity) {
			ley := b.Geo.LeyIntensity[r]
			if ley < 0.35 {
				continue
			}
			score += ley * 1.5
		}

		// Encourage geographic diversity from already-placed species of the same archetype.
		if len(existingOrigins) > 0 {
			minDist := math.MaxFloat64
			rLat, rLon := b.LatLon[r][0], b.LatLon[r][1]
			for _, o := range existingOrigins {
				d := math.Hypot(rLat-b.LatLon[o][0], rLon-b.LatLon[o][1])
				if d < minDist {
					minDist = d
				}
			}
			if minDist < 12.0 {
				score *= 0.25
			} else {
				score += math.Min(0.6, minDist/90.0)
			}
		}

		if score > bestScore {
			bestScore = score
			bestRegion = r
		}
	}

	return bestRegion
}

func (b *Bio) buildProceduralSpecies(
	origin int,
	niche ecologyNiche,
	elevs, rains []float64,
	maxRain, maxElev, minElev float64,
	usedNames map[string]bool,
) *Species {
	temp := b.GetRegTemperature(origin)
	rainVal := geo.MaxPrecipitation * rains[origin] / maxRain
	moists := b.Moisture.GetValues()
	maxHum := b.Moisture.Max
	if maxHum <= 0 {
		maxHum = 1
	}
	hum := moists[origin] / maxHum

	// Realistic habitat spans so species form natural continental/regional ranges.
	tempHalf := 9.0 + b.rand.Float64()*7.0
	humHalf := 0.22 + b.rand.Float64()*0.18
	rainHalf := (0.22 + b.rand.Float64()*0.20) * geo.MaxPrecipitation

	var elevRange [2]float64
	if niche.ecosphere == EcosphereTypeOcean {
		elevRange = [2]float64{math.Max(minElev, elevs[origin]-0.35*math.Abs(minElev)), 0}
	} else {
		elevSpan := 0.30 * maxElev
		elevRange = [2]float64{
			math.Max(0, elevs[origin]-elevSpan),
			math.Min(maxElev, elevs[origin]+elevSpan),
		}
	}

	name := b.pickUniqueNicheName(niche, usedNames)

	profile := SpeciesUseProfile{
		Traits:       niche.traits,
		Archetype:    niche.archetype,
		PartName:     niche.partName,
		Domesticable: niche.domesticable,
		Procedural:   true,
	}
	if len(niche.flavors) > 0 {
		profile.FlavorProfile = niche.flavors[b.rand.Intn(len(niche.flavors))]
	}
	if len(niche.textures) > 0 {
		profile.TextureProfile = niche.textures[b.rand.Intn(len(niche.textures))]
	}
	if niche.materialKind != "" {
		low := strings.ToLower(name)
		dupWord := false
		for _, w := range strings.Fields(niche.materialKind) {
			if len(w) >= 3 && strings.Contains(low, w) {
				dupWord = true
				break
			}
		}
		if dupWord {
			profile.MaterialName = low + " cloth"
		} else {
			profile.MaterialName = fmt.Sprintf("%s %s", low, niche.materialKind)
		}
	}
	if niche.traits.Has(TraitDye) {
		var palette []dyeSwatch
		switch {
		case niche.ecosphere == EcosphereTypeOcean:
			palette = marineDyes
		case niche.kingdom == SpeciesKingdomFunga:
			palette = fungiDyes
		default:
			palette = floraDyes
		}
		sw := palette[b.rand.Intn(len(palette))]
		profile.DyeColor = sw.name
		profile.DyeHex = sw.hex
	}

	// Ley-adjacent bonus: even non-ley niches originating on a strong ley nexus can
	// pick up rare bioluminescence or arcane resonance.
	if len(b.Geo.LeyIntensity) == b.SphereMesh.NumRegions && b.Geo.LeyIntensity[origin] > 0.72 {
		profile.Traits |= TraitArcane
		if niche.kingdom == SpeciesKingdomFunga || niche.family == SpeciesFamilyFlower {
			profile.Traits |= TraitBioluminescent
		}
	}

	return &Species{
		ID:     getNextSpeciesID(),
		Name:   name,
		Origin: origin,
		SpeciesProperties: SpeciesProperties{
			Kingdom:    niche.kingdom,
			Family:     niche.family,
			Digestion:  niche.digestion,
			Size:       niche.size,
			Locomotion: niche.family.Locomotion(),
		},
		SpeciesTolerances: SpeciesTolerances{
			Ecosphere:  niche.ecosphere,
			TempRange:  [2]float64{math.Max(float64(geo.MinTemp), temp-tempHalf), math.Min(float64(geo.MaxTemp), temp+tempHalf)},
			HumRange:   [2]float64{math.Max(0, hum-humHalf), math.Min(1, hum+humHalf)},
			RainRange:  [2]float64{math.Max(0, rainVal-rainHalf), math.Min(geo.MaxPrecipitation, rainVal+rainHalf)},
			ElevRange:  elevRange,
			SteepRange: [2]float64{0, 0.92},
		},
		SpeciesUseProfile: profile,
	}
}

func (b *Bio) pickUniqueNicheName(niche ecologyNiche, used map[string]bool) string {
	extraPrefixes := []string{
		"Greater", "Lesser", "Wild", "Northern", "Southern", "Highland",
		"Coastal", "Dusk", "Dawn", "Pale", "Spotted", "Striped", "Golden", "Crimson",
	}
	for attempt := 0; attempt < 24; attempt++ {
		var p string
		if attempt < 12 && len(niche.prefixes) > 0 {
			p = niche.prefixes[b.rand.Intn(len(niche.prefixes))]
		} else {
			p = extraPrefixes[b.rand.Intn(len(extraPrefixes))]
		}
		r := niche.roots[b.rand.Intn(len(niche.roots))]
		cand := p + " " + r
		key := strings.ToLower(cand)
		if !used[key] {
			used[key] = true
			return cand
		}
	}
	// Deterministic fallback.
	base := niche.prefixes[0] + " " + niche.roots[0]
	for idx := 2; ; idx++ {
		cand := fmt.Sprintf("%s %d", base, idx)
		key := strings.ToLower(cand)
		if !used[key] {
			used[key] = true
			return cand
		}
	}
}

// enrichPredefinedSpeciesTraits assigns practical culinary/textile/material traits
// to predefined Earth-like species so they integrate cleanly with clothing & cuisine.
func (b *Bio) enrichPredefinedSpeciesTraits() {
	for _, s := range b.Species.Objects {
		if s.Procedural || s.Traits != TraitNone {
			continue
		}
		low := strings.ToLower(s.Name)
		switch {
		case strings.Contains(low, "wheat") || strings.Contains(low, "rice") || strings.Contains(low, "barley") || strings.Contains(low, "corn") || strings.Contains(low, "oat") || strings.Contains(low, "rye"):
			s.Traits |= TraitGrain
			s.Archetype = "grain"
			s.PartName = "grain"
			s.FlavorProfile = "nutty"
			s.TextureProfile = "hearty"
			s.Domesticable = true
		case strings.Contains(low, "oak") || strings.Contains(low, "pine") || strings.Contains(low, "spruce") || strings.Contains(low, "birch") || strings.Contains(low, "cedar") || s.Family == SpeciesFamilyTree:
			s.Traits |= TraitTimber
			s.Archetype = "timber"
			s.MaterialName = low + " timber"
		case strings.Contains(low, "salmon") || strings.Contains(low, "trout") || strings.Contains(low, "tuna") || strings.Contains(low, "cod") || s.Family == SpeciesFamilyFish:
			s.Traits |= TraitSeafood
			s.Archetype = "fish"
			s.PartName = "fillet"
			s.FlavorProfile = "savory"
			s.TextureProfile = "flaky"
		case strings.Contains(low, "crab") || strings.Contains(low, "lobster") || s.Family == SpeciesFamilyCrustacean:
			s.Traits |= TraitSeafood
			s.Archetype = "crustacean"
			s.FlavorProfile = "sweet"
			s.TextureProfile = "tender"
		case s.Family == SpeciesFamilyMollusk || s.Family == SpeciesFamilyMolluskClam:
			s.Traits |= TraitSeafood | TraitDye
			s.Archetype = "mollusk"
			s.DyeColor = "Shell Crimson"
			s.DyeHex = "#9b2335"
		case s.Kingdom == SpeciesKingdomFunga:
			if strings.Contains(low, "amanita") || strings.Contains(low, "death") || strings.Contains(low, "fly") {
				s.Traits |= TraitPoisonous | TraitDye
				s.Archetype = "venom_toadstool"
				s.DyeColor = "Spotted Scarlet"
				s.DyeHex = "#a62639"
			} else {
				s.Traits |= TraitEdibleFungus
				s.Archetype = "edible_mushroom"
				s.PartName = "cap"
				s.FlavorProfile = "earthy"
				s.TextureProfile = "velvety"
			}
		case s.Family == SpeciesFamilyMammal:
			isTinyPest := strings.Contains(low, "mouse") || strings.Contains(low, "rat") || strings.Contains(low, "hamster") || strings.Contains(low, "guinea") || strings.Contains(low, "gopher") || strings.Contains(low, "chipmunk") || strings.Contains(low, "squirrel") || strings.Contains(low, "dog") || strings.Contains(low, "cat")
			if s.Digestion == DigestiveSystemHerbivore && !isTinyPest {
				s.Traits |= TraitMeat | TraitHide | TraitFur
				s.Archetype = "herbivore"
				s.MaterialName = low + " hide"
				s.FlavorProfile = "savory"
				s.TextureProfile = "tender"
			} else if !isTinyPest {
				s.Traits |= TraitFur | TraitHide
				s.Archetype = "predator"
				s.MaterialName = low + " fur"
			}
		case s.Family == SpeciesFamilyBird:
			s.Traits |= TraitMeat | TraitEggs
			s.Archetype = "fowl"
			s.FlavorProfile = "savory"
			s.TextureProfile = "tender"
		case s.Family == SpeciesFamilyGrass || s.Family == SpeciesFamilyReed:
			s.Traits |= TraitPlantFiber
			s.Archetype = "fiber"
			s.MaterialName = low + " weave"
		case s.Family == SpeciesFamilyFlower || s.Family == SpeciesFamilyHerb:
			s.Traits |= TraitHerb | TraitDye
			s.Archetype = "herb"
			s.FlavorProfile = "aromatic"
			s.DyeColor = "Meadow Ochre"
			s.DyeHex = "#c88a2b"
		}
	}
}

// computeSpeciesHabitatCounts records how many regions each species occupies.
func (b *Bio) computeSpeciesHabitatCounts() {
	for _, s := range b.Species.Objects {
		s.HabitatCount = 0
	}
	for r := 0; r < b.SphereMesh.NumRegions; r++ {
		for _, s := range b.Species.GetAt(r) {
			s.HabitatCount++
		}
	}
}

// GetRegionalEcology collects and ranks all flora, fauna, and fungi accessible
// from the given regions (plus immediately adjacent coastal ocean cells).
func (b *Bio) GetRegionalEcology(regions []int) *RegionalEcology {
	eco := &RegionalEcology{}
	if b == nil || len(regions) == 0 {
		return eco
	}

	counts := make(map[*Species]int)
	visited := make(map[int]bool, len(regions)*2)
	outNb := make([]int, 0, 8)
	elevs := b.Elevation.GetValues()

	recordRegion := func(r int, weight int) {
		if r < 0 || r >= b.SphereMesh.NumRegions {
			return
		}
		for _, sp := range b.Species.GetAt(r) {
			counts[sp] += weight
		}
	}

	for _, r := range regions {
		if r < 0 || r >= b.SphereMesh.NumRegions {
			continue
		}
		if !visited[r] {
			visited[r] = true
			recordRegion(r, 2)
		}
		// Include immediately adjacent regions (especially coastal ocean & nearby forest/hills)
		// so coastal cultures harvest fish/mollusks and highland villages forage nearby slopes.
		for _, nb := range b.SphereMesh.R_circulate_r(outNb, r) {
			if visited[nb] {
				continue
			}
			visited[nb] = true
			if elevs[nb] <= 0 {
				recordRegion(nb, 2) // Coastal waters are prime fishing/shellfish grounds.
			} else {
				recordRegion(nb, 1)
			}
		}
	}

	// Sort species deterministically: prefer procedural & domesticable local species,
	// then abundance desc, then ID asc.
	type spCount struct {
		sp *Species
		n  int
	}
	ranked := make([]spCount, 0, len(counts))
	for sp, n := range counts {
		score := n
		if sp.Procedural {
			score += 8
		}
		if sp.Domesticable {
			score += 4
		}
		ranked = append(ranked, spCount{sp: sp, n: score})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].n != ranked[j].n {
			return ranked[i].n > ranked[j].n
		}
		return ranked[i].sp.ID < ranked[j].sp.ID
	})

	for _, item := range ranked {
		sp := item.sp
		t := sp.Traits
		if t.Has(TraitGrain) {
			eco.Grains = append(eco.Grains, sp)
		}
		if t.Has(TraitTuber) {
			eco.Tubers = append(eco.Tubers, sp)
		}
		if t.Has(TraitFruit) {
			eco.Fruits = append(eco.Fruits, sp)
		}
		if t.Has(TraitNut) {
			eco.Nuts = append(eco.Nuts, sp)
		}
		if t.Has(TraitLeafyVeg) {
			eco.Vegetables = append(eco.Vegetables, sp)
		}
		if t.Has(TraitSpice) {
			eco.Spices = append(eco.Spices, sp)
		}
		if t.Has(TraitHerb) {
			eco.Herbs = append(eco.Herbs, sp)
		}
		if t.Has(TraitOilSeed) {
			eco.Oils = append(eco.Oils, sp)
		}
		if t.Has(TraitSweetener) {
			eco.Sweeteners = append(eco.Sweeteners, sp)
		}
		if t.Has(TraitMeat) {
			eco.Meats = append(eco.Meats, sp)
		}
		if t.Has(TraitDairy) {
			eco.Dairy = append(eco.Dairy, sp)
		}
		if t.Has(TraitEggs) {
			eco.Eggs = append(eco.Eggs, sp)
		}
		if t.Has(TraitSeafood) {
			eco.Seafood = append(eco.Seafood, sp)
		}
		if t.Has(TraitEdibleFungus) {
			eco.EdibleFungi = append(eco.EdibleFungi, sp)
		}
		if t.Has(TraitFermenter) {
			eco.Fermenters = append(eco.Fermenters, sp)
		}
		if t.Has(TraitPlantFiber) {
			eco.PlantFibers = append(eco.PlantFibers, sp)
		}
		if t.Has(TraitWool) {
			eco.Wools = append(eco.Wools, sp)
		}
		if t.Has(TraitFur) {
			eco.Furs = append(eco.Furs, sp)
		}
		if t.Has(TraitHide) {
			eco.Hides = append(eco.Hides, sp)
		}
		if t.Has(TraitSilk) {
			eco.Silks = append(eco.Silks, sp)
		}
		if t.Has(TraitMyceliumLeather) {
			eco.MyceliumLeathers = append(eco.MyceliumLeathers, sp)
		}
		if t.Has(TraitTimber) {
			eco.Timbers = append(eco.Timbers, sp)
		}
		if t.Has(TraitDye) {
			eco.Dyes = append(eco.Dyes, sp)
		}
		if t.Has(TraitMedicinal) {
			eco.Medicinals = append(eco.Medicinals, sp)
		}
		if t.Has(TraitPoisonous) {
			eco.Poisons = append(eco.Poisons, sp)
		}
		if t.Has(TraitArcane) || t.Has(TraitBioluminescent) {
			eco.ArcaneSpecies = append(eco.ArcaneSpecies, sp)
		}
	}

	return eco
}

// GetSpeciesSummaries returns JSON-serializable metadata for all species in the world,
// optionally filtered by kingdom ("flora", "fauna", "funga", or ""/"all").
func (b *Bio) GetSpeciesSummaries(kingdomFilter string) []SpeciesSummary {
	if b == nil {
		return nil
	}
	kf := strings.ToLower(strings.TrimSpace(kingdomFilter))
	if kf == "all" {
		kf = ""
	}
	out := make([]SpeciesSummary, 0, len(b.Species.Objects))
	for _, s := range b.Species.Objects {
		if kf != "" && strings.ToLower(s.Kingdom.String()) != kf {
			continue
		}
		var lat, lon float64
		if s.Origin >= 0 && s.Origin < len(b.LatLon) {
			lat, lon = b.LatLon[s.Origin][0], b.LatLon[s.Origin][1]
		}
		out = append(out, SpeciesSummary{
			ID:             s.ID,
			Name:           s.Name,
			Kingdom:        s.Kingdom.String(),
			Family:         s.Family.String(),
			Archetype:      s.Archetype,
			Ecosphere:      s.Ecosphere.String(),
			Traits:         s.Traits.TraitNames(),
			FlavorProfile:  s.FlavorProfile,
			TextureProfile: s.TextureProfile,
			MaterialName:   s.MaterialName,
			DyeColor:       s.DyeColor,
			DyeHex:         s.DyeHex,
			Domesticable:   s.Domesticable,
			Procedural:     s.Procedural,
			HabitatCount:   s.HabitatCount,
			OriginRegion:   s.Origin,
			OriginLat:      lat,
			OriginLon:      lon,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HabitatCount != out[j].HabitatCount {
			return out[i].HabitatCount > out[j].HabitatCount
		}
		return out[i].Name < out[j].Name
	})
	return out
}
