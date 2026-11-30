package civ2

// TradeRoute represents an established land or ocean-current maritime trade path between two entities.
type TradeRoute struct {
	Source        peopleThing
	Destination   peopleThing
	Path          []int       // List of region IDs
	Exp           []ResAmount // Resources exported from Source to Destination
	Imp           []ResAmount // Resources imported from Destination to Source
	IsMaritime    bool        // True when routed between coastal ports over sea
	CurrentBonus  float64     // Profit multiplier [1.0, 1.55] from favorable ocean currents
	SpecialtyGood string      // Optional signature cultural export traded along this lane
	Active        bool
}
