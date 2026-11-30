package civ2

import (
	"log"

	"github.com/Flokey82/genworldvoronoi/bio"
	"github.com/Flokey82/genworldvoronoi/contentpacks"
	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/go_gens/genlanguage"
)

const (
	HistoryEventConstruction = "construction"
	HistoryEventDisaster     = "disaster"
	HistoryEventLeadership   = "leadership"
	HistoryEventFounding     = "founding"
	HistoryEventTakeover     = "takeover"
	HistoryEventUprising     = "uprising"
	HistoryEventElection     = "election"
	HistoryEventFaction      = "faction"
	HistoryEventDiplomacy    = "diplomacy"
	HistoryEventMilitary     = "military"
	HistoryEventWeather      = "weather"

	CurrencyCopper   = 0.01
	CurrencySilver   = 0.1
	CurrencyGold     = 1.0
	CurrencyPlatinum = 10.0
)

// DisasterRecord tracks recent natural and weather catastrophes so emergent
// storylets and patient conspiracies can react to earthquakes, storms, and floods.
type DisasterRecord struct {
	Kind     string `json:"kind"`
	RegionID int    `json:"region_id"`
	Year     int64  `json:"year"`
}

type Civ struct {
	*geo.Geo
	Bio            *bio.Bio // Optional biological layer (procedural flora, fauna & fungi)
	SoilExhaustion []float64
	arableLandFunc func(int) float64
	climateFunc    func(int) float64
	cultureFunc    func(int) CultureType

	Settlements   *geo.SoloReferences[Settlement] // (political) Settlements
	Tribes        *geo.SoloReferences[Tribe]      // (political) Tribes
	Cities        *geo.SoloReferences[City]       // (political) City seed points / regions
	Empires       *geo.References[Empire]         // (political) Empires
	CityStates    *geo.References[CityState]      // (political) City states
	Cultures      *geo.References[Culture]        // (cultural) Cultures
	Religions     *geo.References[Religion]       // (cultural) Religion seed points / regions
	Population    []int
	Settled       []int64
	Suitability   []float64
	*CivConfig
	navCache      *NavCache
	nextPersonID   int
	nextFactionID  int
	nextArtifactID int
	People         []*Person // People in the world
	TradeRoutes    []*TradeRoute
	TradeLeagues   []*TradeLeague
	Embargoes      []*TradeEmbargo
	Wonders        []*Wonder
	ArcaneOrders   []*ArcaneOrder
	MythicThreats  []*MythicThreat
	Artifacts      []*Artifact
	Wars           []*War
	Secrets        []*Secret
	Hooks          []*Hook
	Rumors         []*Rumor
	Schemes        []*Scheme
	Houses         []*DynasticHouse
	HouseFeuds     []*HouseFeud
	CreationMyths  []*CreationMyth
	Ballads        []*FolkBallad
	Prophecies     []*Prophecy
	Ruins          []*Ruin
	Expeditions    []*Expedition
	Plagues         []*Plague
	Festivals       []*Festival
	RecentDisasters []DisasterRecord
	GOAPArcs        []*GOAPArc // Dynamic Goal-Oriented Action Planning character schemes & quests
	nextGOAPArcID   int
	lastCultExpYr   int64
	lastCultCount  int
	Relationships  map[ObjectReference]map[ObjectReference]int
	disasterFunc   func(int) geo.GeoDisasterChance

	*History
	Archive          *Archive              // Persistent indexed archive of all people (living & dead) and events
	Packs            *contentpacks.Manager // Layered YAML/JSON content & event packs (embedded core + drop-ins)
	Storylets        *StoryletRuntime      // Runtime state for declarative storylets & follow-up chains
	customPredicates map[string]PredicateFunc
	customEffects    map[string]EffectFunc
}

func NewCiv(g *geo.Geo, cfg *CivConfig) *Civ {
	if cfg == nil {
		cfg = NewCivConfig()
	}
	archive := NewArchive()
	hist := NewHistory(g.Calendar)
	hist.OnEvent = archive.RecordEvent
	packMgr, err := contentpacks.Load(cfg.PackDirs, cfg.DisabledPacks)
	if err != nil {
		log.Printf("warning: contentpacks load failed: %v", err)
	}
	c := &Civ{
		Geo:              g,
		CivConfig:        cfg,
		SoilExhaustion:   make([]float64, g.SphereMesh.NumRegions),
		Tribes:           geo.NewSoloReferences[Tribe](g.SphereMesh.NumRegions),
		Settlements:      geo.NewSoloReferences[Settlement](g.SphereMesh.NumRegions),
		Cities:           geo.NewSoloReferences[City](g.SphereMesh.NumRegions),
		Empires:          geo.NewReferences[Empire](g.SphereMesh.NumRegions),
		CityStates:       geo.NewReferences[CityState](g.SphereMesh.NumRegions),
		Cultures:         geo.NewReferences[Culture](g.SphereMesh.NumRegions),
		Religions:        geo.NewReferences[Religion](g.SphereMesh.NumRegions),
		Population:       make([]int, g.SphereMesh.NumRegions),
		Settled:          make([]int64, g.SphereMesh.NumRegions),
		Suitability:      make([]float64, g.SphereMesh.NumRegions),
		History:          hist,
		Archive:          archive,
		Packs:            packMgr,
		Storylets:        NewStoryletRuntime(),
		customPredicates: make(map[string]PredicateFunc),
		customEffects:    make(map[string]EffectFunc),
		TradeRoutes:      []*TradeRoute{},
		Relationships:    make(map[ObjectReference]map[ObjectReference]int),
		disasterFunc:     g.GetGeoDisasterFunc(),
	}
	c.navCache = NewNavCache(g, func(from, to *NavTile, cost float64) (float64, bool) {
		if c.Tribes.GetIDAt(to.ID) != -1 {
			return 0, false
		}
		return cost, true
	})
	return c
}

// SetBio attaches the planetary biosphere so cultures, clothing, cuisine, trade,
// and stories can draw directly from local procedural flora, fauna, and fungi.
func (m *Civ) SetBio(b *bio.Bio) {
	m.Bio = b
}

func (m *Civ) GenerateCivilization() {
	// HACK: Initialize the fitness functions.
	// We need to do that since the cached values are not available yet when NewCiv is called.
	m.arableLandFunc = m.GetFitnessArableLand()
	m.climateFunc = m.GetFitnessClimate()
	m.cultureFunc = GetRegionCultureTypeFunc(m.Geo)

	useBiomes := false

	// Find the best places for the cradle of civilization.
	// Since we only have one species for now (humans), we will just start
	// with a 'steppe' region, and then expand from there incrementally.
	// Now we pick a suitable region to start with (steppe/grassland).
	bestRegions := m.pickNCradlesOfCivilization(m.NumTribes, useBiomes)

	// Initial population.
	const initialPopulation = 100
	const initialCityPopulation = 1000
	const initialSettlementPopulation = 500

	// Wrap all seeding and floodfill logic in the Legacy toggle.
	if m.SeedEntities {
		// 0. Pre-seed cultures if requested.
		if m.NumCultures > 0 {
			m.placeNCultures(m.NumCultures)
			log.Printf("Placed %d cultures", len(m.Cultures.Objects))
		}


		if m.NumCities > 0 {
			cityRegions := m.pickNCradlesOfCivilization(m.NumCities, useBiomes)
			for _, r := range cityRegions {
				// Find a culture for the city or create a new one.
				culture := m.GetCulture(r)
				if culture == nil {
					lang := genlanguage.GenLanguage(int64(m.getNextFactionID()))
					culture = m.newCulture(r, lang, m.cultureFunc(r))
				}
				m.NewCity(r, initialCityPopulation, culture)
			}
			log.Printf("Placed %d cities", len(m.Cities.Objects))
		}

		// 1b. Pre-seed specialized cities if requested.
		m.placeSpecializedCities(initialCityPopulation)

		// 2. Pre-seed empires if requested.
		if m.NumEmpires > 0 {
			// Pick existing cities as capitals for empires.
			cities := m.Cities.Objects
			for i := 0; i < m.NumEmpires && i < len(cities); i++ {
				m.NewEmpire(cities[i])
			}
			log.Printf("Placed %d empires", len(m.Empires.Objects))
		}

		// 3. Pre-seed city states if requested.
		if m.NumCityStates > 0 {
			// Pick existing cities as capitals for city states.
			cities := m.Cities.Objects
			placed := 0
			for _, c := range cities {
				if placed >= m.NumCityStates {
					break
				}
				if m.Empires.GetIDAt(c.ID) == -1 {
					m.NewCityState(c)
					placed++
				}
			}
			log.Printf("Placed %d city states", len(m.CityStates.Objects))
		}

		// 3b. Pre-seed organized religions if requested.
		if m.EnableOrganizedReligions && m.NumOrganizedReligions > 0 {
			m.placeNOrganizedReligions(m.NumOrganizedReligions)
			log.Printf("Placed %d organized religions", len(m.Religions.Objects))
		}

		// --- Legacy Mode: Flood fill all pre-seeded entities! ---
		log.Printf("Legacy Seeding Mode: Flood-filling territories...")
		
		// Map cultures across regions immediately.
		seeds := make([]int, 0, len(m.Cultures.Objects))
		for _, c := range m.Cultures.Objects {
			seeds = append(seeds, c.ID)
		}
		m.expandCultures(seeds)
		m.refreshAllCultureMaterials()

		// Flood-fill city-state territories in a single O(N log N) multi-source Dijkstra pass.
		csSeeds := make([]int, 0, len(m.CityStates.Objects))
		for _, cs := range m.CityStates.Objects {
			csSeeds = append(csSeeds, cs.ID)
		}
		if len(csSeeds) > 0 {
			m.CityStates.ResetRegions()
			weightFunc := m.getTerritoryWeightFunc()
			m.CityStates.Regions = m.regPlaceNTerritoriesCustom(m.CityStates.Regions, csSeeds, func(o, u, v int) float64 {
				return weightFunc(o, u, v)
			})
			for r, csID := range m.CityStates.Regions {
				if csID >= 0 {
					if cs := m.CityStates.Get(csID); cs != nil {
						cs.AddRegion(r)
					}
				}
			}
		}

		// Force Empire expansion out via sweeping up City States
		m.legacyExpandEmpires()

		// Lastly, flood-fill religions since their bounds depend on Culture/State borders
		m.ExpandReligions()
		m.initMagicWorld()

		log.Printf("Legacy Seeding Mode: Flood-fill completed.")
	}

	// 4. Start with some nomadic tribes.
	bestRegions = m.pickNCradlesOfCivilization(m.NumTribes, useBiomes)
	for _, bestRegion := range bestRegions {
		if m.Cities.GetAt(bestRegion) != nil || m.Settlements.GetAt(bestRegion) != nil {
			continue // Already a city or settlement.
		}
		// Start with one tribe.
		m.NewTribe(bestRegion, initialPopulation)
	}
	log.Printf("Placed %d tribes", len(m.Tribes.Objects))

	// 4b. Seed ancient Pre-History Ruins & initial Creation Myths.
	m.seedPreHistoryRuins()
	m.ensureCreationMyths()

	// 5. Tick the simulation 200 years to allow the world to evolve organically (Cradle Mode only).
	if !m.SeedEntities {
		log.Printf("Cradle Mode: Ticking simulation 200 years for organic growth...")
		for i := 0; i < 200; i++ {
			m.Tick()
			m.Geo.Calendar.TickYear()
		}
	}
}

func (m *Civ) Tick() {
	nDays := 365

	// Advance synoptic weather through the year (cyclones, blizzards, droughts, ENSO).
	weatherSummary := m.Geo.SimulateYearWeather()

	// Update the tribes.
	m.tickTribes(nDays)

	// Update the settlements.
	m.tickSettlements(nDays)

	// Update the cities.
	m.tickCities(nDays)

	// Resolve weather catastrophes (landfalling cyclones, blizzards, severe droughts).
	m.tickWeatherDisasters(weatherSummary)

	// Update the city states.
	m.tickCityStates(nDays)

	// Update the empires.
	m.tickEmpires(nDays)

	// Update religions.
	m.tickReligions(nDays)

	// Update cultures.
	m.tickCultures(nDays)

	// Update people.
	m.tickPeople(nDays)

	// Update trade & economic powerhouses (Trade Leagues, Embargoes, Wonders).
	m.tickTrade(nDays)
	m.tickEconomicPowers()

	// Update configurable fantasy & magic layer (Arcane Orders, Ley Talent, Mythic Beasts).
	m.tickMagic()

	// Update Dwarf-Fortress personal arcs (Fey Moods, Feasts/Poisonings, Forbidden Loves, Vows).
	m.tickDrama()

	// Update Royal Courts / Tribal Councils and Crusader Kings-style Intrigue (Stress, Secrets, Rumors, Schemes).
	m.tickCourts()
	m.tickIntrigue()

	// Update Living Legends (Dynastic Houses & Blood Feuds, Ruins & Expeditions, Plagues, Festivals, Folklore & Prophecies).
	m.tickDynasties()
	m.tickRuinsAndExpeditions()
	m.tickPlagues()
	m.tickFestivals()
	m.tickFolklore()

	// Run declarative data-driven Storylets and dynamic GOAP character plan graphs!
	m.tickStorylets()
	m.tickGOAP()

	// Keep Archive world registries synchronized.
	m.Archive.SyncWorldState(m)

	// Sync the global population map.
	m.syncPopulation()
}

func (m *Civ) syncPopulation() {
	for i := range m.Population {
		m.Population[i] = 0
	}
	for _, t := range m.Tribes.Objects {
		m.Population[t.RegionID] += t.Population
	}
	for _, s := range m.Settlements.Objects {
		m.Population[s.ID] += s.Population
	}
	for _, c := range m.Cities.Objects {
		m.Population[c.ID] += c.Population
	}
}

func (m *Civ) getNextPersonID() int {
	m.nextPersonID++
	return m.nextPersonID
}

func (m *Civ) getNextFactionID() int {
	m.nextFactionID++
	return m.nextFactionID
}

func (m *Civ) getNextArtifactID() int {
	m.nextArtifactID++
	return m.nextArtifactID
}

// getTerritoryNeighbors returns a list of territories neighboring the
// territory with the ID 'terrID' based on the provided slice of len NumRegions
// which maps the index (region id) to their respective territory ID.
// 'regions' is the list of regions controlled by the territory.
func (m *Civ) getTerritoryNeighbors(terrID int, regions []int, r_terr []int) []int {
	var res []int
	seenTerritories := make(map[int]bool)
	outReg := make([]int, 0, 8)
	for _, r := range regions {
		for _, nb := range m.SphereMesh.R_circulate_r(outReg, r) {
			// Determine territory ID.
			nbTerrID := r_terr[nb]
			if nbTerrID < 0 || nbTerrID == terrID || seenTerritories[nbTerrID] {
				continue
			}
			seenTerritories[nbTerrID] = true
			res = append(res, nbTerrID)
		}
	}
	return res
}

func (m *Civ) hasResourceAny(r int, rType geo.ResourceType) bool {
	return m.ResourceLocations.HasType(r, rType)
}
