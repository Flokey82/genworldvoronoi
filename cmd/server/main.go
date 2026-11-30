package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Flokey82/genworldvoronoi"
	"github.com/Flokey82/genworldvoronoi/civ2"
	"github.com/gorilla/mux"
)

var (
	worldmap  *genworldvoronoi.Map
	worldMu   sync.RWMutex
	tileCache = newTilePNGCache(512)
)

type tilePNGCache struct {
	mu      sync.RWMutex
	entries map[string][]byte
	order   []string
	maxSize int
}

func newTilePNGCache(maxSize int) *tilePNGCache {
	return &tilePNGCache{
		entries: make(map[string][]byte, maxSize),
		maxSize: maxSize,
	}
}

func (c *tilePNGCache) get(key string) ([]byte, bool) {
	c.mu.RLock()
	v, ok := c.entries[key]
	c.mu.RUnlock()
	return v, ok
}

func (c *tilePNGCache) put(key string, val []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[key]; exists {
		c.entries[key] = val
		return
	}
	if len(c.order) >= c.maxSize {
		evict := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, evict)
	}
	c.entries[key] = val
	c.order = append(c.order, key)
}

func (c *tilePNGCache) clear() {
	c.mu.Lock()
	c.entries = make(map[string][]byte, c.maxSize)
	c.order = nil
	c.mu.Unlock()
}

var (
	seed                    int64   = 12345
	numPlates               int     = 25
	oceanPlatesFraction     float64 = 0.65
	oceanPlatesAltSelection bool    = true
	numPoints               int     = 400000
	numVolcanoes            int     = 10
	jitter                  float64 = 0.0
	useGlobe                bool    = false
	numCities               int     = 150
	numEmpires              int     = 10
	numCityStates           int     = 150
	numTribes               int     = 30
	numMiningTowns          int     = 60
	numMiningGemsTowns      int     = 60
	numQuarryTowns          int     = 60
	numFarmingTowns         int     = 60
	numTradingTowns         int     = 10
	numDesertOasis          int     = 10
	enableCityAging         bool    = true
	enableOrganizedReligions bool    = true
	migrationOverpopulationExcessPopulationFactor float64 = 1.2
	migrationOverpopulationMinPopulationFactor    float64 = 0.1
	migrationToNClosestCities                     int     = 10
	migrationToNewSettlementWithinNRegions        int     = 10
	migrationFatalityChance                       float64 = 0.02
	seedEntities                            bool    = true
)

func init() {
	flag.Int64Var(&seed, "seed", seed, "the world seed")
	flag.IntVar(&numPlates, "num_plates", numPlates, "number of plates")
	flag.IntVar(&numPoints, "num_points", numPoints, "number of points")
	flag.IntVar(&numVolcanoes, "num_volcanoes", numVolcanoes, "number of volcanoes")
	flag.BoolVar(&useGlobe, "use_globe", useGlobe, "use 3D globe")
	flag.Float64Var(&jitter, "jitter", jitter, "jitter")
	flag.IntVar(&numCities, "num_cities", numCities, "number of cities")
	flag.IntVar(&numEmpires, "num_empires", numEmpires, "number of empires")
	flag.IntVar(&numCityStates, "num_citystates", numCityStates, "number of city states")
	flag.IntVar(&numTribes, "num_tribes", numTribes, "number of tribes")
	flag.IntVar(&numMiningTowns, "num_mining_towns", numMiningTowns, "number of mining towns")
	flag.IntVar(&numMiningGemsTowns, "num_mining_gems_towns", numMiningGemsTowns, "number of mining gems towns")
	flag.IntVar(&numQuarryTowns, "num_quarry_towns", numQuarryTowns, "number of quarry towns")
	flag.IntVar(&numFarmingTowns, "num_farming_towns", numFarmingTowns, "number of farming towns")
	flag.IntVar(&numTradingTowns, "num_trading_towns", numTradingTowns, "number of trading towns")
	flag.IntVar(&numDesertOasis, "num_desert_oasis", numDesertOasis, "number of desert oasis")
	flag.BoolVar(&enableCityAging, "enable_city_aging", enableCityAging, "enable city aging")
	flag.BoolVar(&enableOrganizedReligions, "enable_organized_religions", enableOrganizedReligions, "enable organized religions")
	flag.Float64Var(&migrationOverpopulationExcessPopulationFactor, "migration_excess_factor", migrationOverpopulationExcessPopulationFactor, "migration excess factor")
	flag.Float64Var(&migrationOverpopulationMinPopulationFactor, "migration_min_factor", migrationOverpopulationMinPopulationFactor, "migration min factor")
	flag.IntVar(&migrationToNClosestCities, "migration_n_cities", migrationToNClosestCities, "migration n closest cities")
	flag.IntVar(&migrationToNewSettlementWithinNRegions, "migration_n_regions", migrationToNewSettlementWithinNRegions, "migration n regions")
	flag.Float64Var(&migrationFatalityChance, "migration_fatality_chance", migrationFatalityChance, "migration fatality chance")
	flag.BoolVar(&seedEntities, "seed_entities", seedEntities, "seed entities")
}

func main() {
	flag.Parse()

	// Initialize the config.
	cfg := genworldvoronoi.NewConfig()
	cfg.GeoConfig.NumPlates = numPlates
	cfg.GeoConfig.OceanPlatesFraction = oceanPlatesFraction
	cfg.GeoConfig.OceanPlatesAltSelection = oceanPlatesAltSelection
	cfg.GeoConfig.NumPoints = numPoints
	cfg.GeoConfig.NumVolcanoes = numVolcanoes
	cfg.GeoConfig.Jitter = jitter
	cfg.CivConfig.NumCities = numCities
	cfg.CivConfig.NumEmpires = numEmpires
	cfg.CivConfig.NumCityStates = numCityStates
	cfg.CivConfig.NumTribes = numTribes
	cfg.CivConfig.NumMiningTowns = numMiningTowns
	cfg.CivConfig.NumMiningGemsTowns = numMiningGemsTowns
	cfg.CivConfig.NumQuarryTowns = numQuarryTowns
	cfg.CivConfig.NumFarmingTowns = numFarmingTowns
	cfg.CivConfig.NumTradingTowns = numTradingTowns
	cfg.CivConfig.NumDesertOasis = numDesertOasis
	cfg.CivConfig.EnableCityAging = enableCityAging
	cfg.CivConfig.EnableOrganizedReligions = enableOrganizedReligions
	cfg.CivConfig.MigrationOverpopulationExcessPopulationFactor = migrationOverpopulationExcessPopulationFactor
	cfg.CivConfig.MigrationOverpopulationMinPopulationFactor = migrationOverpopulationMinPopulationFactor
	cfg.CivConfig.MigrationToNClosestCities = migrationToNClosestCities
	cfg.CivConfig.MigrationToNewSettlementWithinNRegions = migrationToNewSettlementWithinNRegions
	cfg.CivConfig.MigrationFatalityChance = migrationFatalityChance
	cfg.CivConfig.SeedEntities = seedEntities

	// Initialize the planet.
	sp, err := genworldvoronoi.NewMapFromConfig(seed, cfg)
	if err != nil {
		log.Fatal(err)
	}
	worldmap = sp

	// Start the server.
	router := mux.NewRouter()
	router.HandleFunc("/tiles/{z}/{x}/{y}", tileHandler)
	router.HandleFunc("/terrain/{z}/{x}/{y}", tileHeightMapHandler)
	router.HandleFunc("/terrain3d/layer.json", tile3dJSONHandler)
	router.HandleFunc("/terrain3d/{z}/{x}/{y}.terrain", tile3dHandler)
	router.HandleFunc("/geojson_cities/{z}/{la1}/{lo1}/{la2}/{lo2}", geoJSONCitiesHandler)
	router.HandleFunc("/geojson_borders/{z}/{la1}/{lo1}/{la2}/{lo2}", geoJSONBorderHandler)
	router.HandleFunc("/set_hour_of_day/{t}", setHourOfDayHandler)
	router.HandleFunc("/tick_century", tickCenturyHandler)
	router.HandleFunc("/tick_year", tickYearHandler)
	router.HandleFunc("/tick_day", tickDayHandler)
	router.HandleFunc("/api/weather", apiWeatherHandler)
	router.HandleFunc("/api/people", apiPeopleHandler)
	router.HandleFunc("/api/people/{id}", apiPersonDetailHandler)
	router.HandleFunc("/api/events", apiEventsHandler)
	if useGlobe {
		router.PathPrefix("/").Handler(http.FileServer(http.Dir("static_cesium")))
	} else {
		router.PathPrefix("/").Handler(http.FileServer(http.Dir("static")))
	}
	srv := &http.Server{
		Addr:              ":3333",
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	log.Println("Listening on http://localhost:3333")
	log.Fatal(srv.ListenAndServe())
}

func parseBoundingBox(req *http.Request) (la1, lo1, la2, lo2 float64, z int, err error) {
	// Get the tile coordinates and zoom level.
	vars := mux.Vars(req)
	la1, err = strconv.ParseFloat(vars["la1"], 64)
	if err != nil {
		return
	}
	la2, err = strconv.ParseFloat(vars["la2"], 64)
	if err != nil {
		return
	}
	lo1, err = strconv.ParseFloat(vars["lo1"], 64)
	if err != nil {
		return
	}
	lo2, err = strconv.ParseFloat(vars["lo2"], 64)
	if err != nil {
		return
	}
	z, err = strconv.Atoi(vars["z"])
	if err != nil {
		return
	}
	return
}

func geoJSONCitiesHandler(res http.ResponseWriter, req *http.Request) {
	tileLa1, tileLo1, tileLa2, tileLo2, tileZ, err := parseBoundingBox(req)
	if err != nil {
		http.Error(res, "invalid bounding box parameters", http.StatusBadRequest)
		return
	}
	worldMu.RLock()
	data, err := worldmap.GetGeoJSONCities(tileLa1, tileLo1, tileLa2, tileLo2, tileZ)
	worldMu.RUnlock()
	if err != nil {
		http.Error(res, "failed to serialize cities", http.StatusInternalServerError)
		return
	}
	res.Header().Set("Content-Type", "application/json")
	res.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = res.Write(data)
}

func geoJSONBorderHandler(res http.ResponseWriter, req *http.Request) {
	d := req.URL.Query().Get("d")
	if d == "" {
		d = "0"
	}
	displayMode, err := strconv.Atoi(d)
	if err != nil {
		http.Error(res, "invalid display mode", http.StatusBadRequest)
		return
	}

	tileLa1, tileLo1, tileLa2, tileLo2, tileZ, err := parseBoundingBox(req)
	if err != nil {
		http.Error(res, "invalid bounding box parameters", http.StatusBadRequest)
		return
	}
	worldMu.RLock()
	data, err := worldmap.GetGeoJSONBorders(tileLa1, tileLo1, tileLa2, tileLo2, tileZ, displayMode)
	worldMu.RUnlock()
	if err != nil {
		http.Error(res, "failed to serialize borders", http.StatusInternalServerError)
		return
	}
	res.Header().Set("Content-Type", "application/json")
	res.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = res.Write(data)
}

func tickCenturyHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.Lock()
	for i := 0; i < 100; i++ {
		worldmap.Tick()
	}
	worldMu.Unlock()
	tileCache.clear()
	log.Println("tickCenturyHandler")
}

func tickYearHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.Lock()
	worldmap.Tick()
	worldMu.Unlock()
	tileCache.clear()
	log.Println("tickYearHandler")
}

func tickDayHandler(res http.ResponseWriter, req *http.Request) {
	days := 1
	if dStr := req.URL.Query().Get("days"); dStr != "" {
		if parsed, err := strconv.Atoi(dStr); err == nil && parsed > 0 {
			days = parsed
			if days > 30 {
				days = 30
			}
		}
	}
	worldMu.Lock()
	for i := 0; i < days; i++ {
		worldmap.Geo.Calendar.Tick()
	}
	if worldmap.Geo.Weather != nil {
		worldmap.Geo.Weather.DayOfYear = worldmap.Geo.Calendar.GetDayOfYear()
		worldmap.Geo.TickWeather(days)
	}
	snap := worldmap.GetWeatherSnapshot()
	worldMu.Unlock()
	tileCache.clear()
	writeJSON(res, snap)
}

func apiWeatherHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	snap := worldmap.GetWeatherSnapshot()
	worldMu.RUnlock()
	writeJSON(res, snap)
}

func tileHandler(res http.ResponseWriter, req *http.Request) {
	d := req.URL.Query().Get("d")
	if d == "" {
		d = "0"
	}
	displayMode, err := strconv.Atoi(d)
	if err != nil {
		http.Error(res, "invalid display mode", http.StatusBadRequest)
		return
	}

	vectors := req.URL.Query().Get("vectors")
	if vectors == "" {
		vectors = "0"
	}
	vectorMode, err := strconv.Atoi(vectors)
	if err != nil {
		http.Error(res, "invalid vector mode", http.StatusBadRequest)
		return
	}

	rivers := req.URL.Query().Get("rivers") == "true"
	trade := req.URL.Query().Get("trade") == "true"
	lakes := req.URL.Query().Get("lakes") == "true"
	shadows := req.URL.Query().Get("shadows") == "true"
	aspectshadows := req.URL.Query().Get("aspectshadows") == "true"

	vars := mux.Vars(req)
	tileX, err := strconv.Atoi(vars["x"])
	if err != nil {
		http.Error(res, "invalid x coordinate", http.StatusBadRequest)
		return
	}
	tileY, err := strconv.Atoi(vars["y"])
	if err != nil {
		http.Error(res, "invalid y coordinate", http.StatusBadRequest)
		return
	}
	tileZ, err := strconv.Atoi(vars["z"])
	if err != nil {
		http.Error(res, "invalid z coordinate", http.StatusBadRequest)
		return
	}

	cacheKey := fmt.Sprintf("%d/%d/%d/%d/%d/%t/%t/%t/%t/%t", tileZ, tileX, tileY, displayMode, vectorMode, rivers, trade, lakes, shadows, aspectshadows)
	if cached, ok := tileCache.get(cacheKey); ok {
		res.Header().Set("Content-Type", "image/png")
		res.Header().Set("Content-Length", strconv.Itoa(len(cached)))
		_, _ = res.Write(cached)
		return
	}

	worldMu.RLock()
	img := worldmap.GetTile(tileX, tileY, tileZ, displayMode, vectorMode, rivers, trade, lakes, shadows, aspectshadows)
	worldMu.RUnlock()

	pngBytes, err := encodePNG(img)
	if err != nil {
		http.Error(res, "failed to encode tile", http.StatusInternalServerError)
		return
	}
	tileCache.put(cacheKey, pngBytes)
	res.Header().Set("Content-Type", "image/png")
	res.Header().Set("Content-Length", strconv.Itoa(len(pngBytes)))
	_, _ = res.Write(pngBytes)
}

func encodePNG(img image.Image) ([]byte, error) {
	buffer := new(bytes.Buffer)
	if err := png.Encode(buffer, img); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

const layerJson = `{
	"tilejson": "2.1.0",
	"name": "genworldvoronoi",
	"description": "Procedural Voronoi planetary terrain",
	"version": "1.1.0",
	"format": "quantized-mesh-1.0",
	"attribution": "",
	"schema": "tms",
	"tiles": [ "{z}/{x}/{y}.terrain?v={version}" ],
	"minzoom": 1,
	"maxzoom": 16,
	"projection": "EPSG:3857",
	"bounds": [ -180.00, -90.00, 180.00, 90.00 ],
	"available" : [
		[
			{
				"startX" : 0,
				"startY" : 0,
				"endX" : 1,
				"endY" : 0
			}
		],
		[
			{
				"startX" : 0,
				"startY" : 0,
				"endX" : 3,
				"endY" : 1
			}
		]
	]
}`

func writeGzippedBinary(res http.ResponseWriter, raw []byte) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write(raw); err != nil {
		http.Error(res, "compression failed", http.StatusInternalServerError)
		return
	}
	if err := w.Close(); err != nil {
		http.Error(res, "compression close failed", http.StatusInternalServerError)
		return
	}
	data := b.Bytes()
	res.Header().Set("Content-Type", "application/octet-stream")
	res.Header().Set("Content-Encoding", "gzip")
	res.Header().Set("Content-Length", strconv.Itoa(len(data)))
	res.Header().Set("Access-Control-Allow-Origin", "*")
	res.Header().Set("Access-Control-Allow-Headers", "Origin, X-Requested-With, Content-Type, Accept")
	res.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	_, _ = res.Write(data)
}

func tile3dJSONHandler(res http.ResponseWriter, req *http.Request) {
	writeGzippedBinary(res, []byte(layerJson))
}

func setHourOfDayHandler(res http.ResponseWriter, req *http.Request) {
	vars := mux.Vars(req)
	t := vars["t"]
	if t == "" {
		t = "12"
	}
	hourOfDay, err := strconv.ParseFloat(t, 64)
	if err != nil {
		http.Error(res, "invalid hour of day", http.StatusBadRequest)
		return
	}
	worldMu.Lock()
	worldmap.Geo.SetHourOfDay(hourOfDay)
	worldMu.Unlock()
	tileCache.clear()
}

func tile3dHandler(res http.ResponseWriter, req *http.Request) {
	vars := mux.Vars(req)
	tileX, err := strconv.Atoi(vars["x"])
	if err != nil {
		http.Error(res, "invalid x coordinate", http.StatusBadRequest)
		return
	}
	tileY, err := strconv.Atoi(vars["y"])
	if err != nil {
		http.Error(res, "invalid y coordinate", http.StatusBadRequest)
		return
	}
	tileZ, err := strconv.Atoi(vars["z"])
	if err != nil {
		http.Error(res, "invalid z coordinate", http.StatusBadRequest)
		return
	}

	worldMu.RLock()
	t3d := worldmap.Get3DTile(tileX, tileY, tileZ)
	worldMu.RUnlock()

	buf := bytes.NewBuffer(nil)
	if err := t3d.Write(buf); err != nil {
		http.Error(res, "failed to serialize 3d tile", http.StatusInternalServerError)
		return
	}
	writeGzippedBinary(res, buf.Bytes())
}

func tileHeightMapHandler(res http.ResponseWriter, req *http.Request) {
	vars := mux.Vars(req)
	tileX, err := strconv.Atoi(vars["x"])
	if err != nil {
		http.Error(res, "invalid x coordinate", http.StatusBadRequest)
		return
	}
	tileY, err := strconv.Atoi(vars["y"])
	if err != nil {
		http.Error(res, "invalid y coordinate", http.StatusBadRequest)
		return
	}
	tileZ, err := strconv.Atoi(vars["z"])
	if err != nil {
		http.Error(res, "invalid z coordinate", http.StatusBadRequest)
		return
	}

	worldMu.RLock()
	dat := worldmap.GetHeightMapTile(tileX, tileY, tileZ)
	worldMu.RUnlock()
	writeGzippedBinary(res, dat)
}

func writeJSON(res http.ResponseWriter, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(res, "json encoding failed", http.StatusInternalServerError)
		return
	}
	res.Header().Set("Content-Type", "application/json")
	res.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = res.Write(data)
}

func apiPeopleHandler(res http.ResponseWriter, req *http.Request) {
	q := civ2.PersonQuery{
		NameContains: req.URL.Query().Get("q"),
		Limit:        100,
	}
	if aliveStr := req.URL.Query().Get("alive"); aliveStr != "" {
		if b, err := strconv.ParseBool(aliveStr); err == nil {
			q.Alive = &b
		}
	}
	if limitStr := req.URL.Query().Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 1000 {
			q.Limit = l
		}
	}
	worldMu.RLock()
	people := worldmap.Archive.SearchPeople(q)
	total, living, deceased, events := worldmap.Archive.Stats()
	worldMu.RUnlock()
	writeJSON(res, map[string]any{
		"stats": map[string]int{
			"total_people": total,
			"living":       living,
			"deceased":     deceased,
			"total_events": events,
		},
		"people": people,
	})
}

func apiPersonDetailHandler(res http.ResponseWriter, req *http.Request) {
	id, err := strconv.Atoi(mux.Vars(req)["id"])
	if err != nil {
		http.Error(res, "invalid person id", http.StatusBadRequest)
		return
	}
	worldMu.RLock()
	bio, ok := worldmap.Archive.GetPersonBiography(id)
	worldMu.RUnlock()
	if !ok {
		http.Error(res, "person not found", http.StatusNotFound)
		return
	}
	writeJSON(res, bio)
}

func apiEventsHandler(res http.ResponseWriter, req *http.Request) {
	q := civ2.EventQuery{
		Type:  req.URL.Query().Get("type"),
		Text:  req.URL.Query().Get("q"),
		Limit: 200,
	}
	if limitStr := req.URL.Query().Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 2000 {
			q.Limit = l
		}
	}
	if yMinStr := req.URL.Query().Get("year_min"); yMinStr != "" {
		if y, err := strconv.ParseInt(yMinStr, 10, 64); err == nil {
			q.YearMin = &y
		}
	}
	if yMaxStr := req.URL.Query().Get("year_max"); yMaxStr != "" {
		if y, err := strconv.ParseInt(yMaxStr, 10, 64); err == nil {
			q.YearMax = &y
		}
	}
	worldMu.RLock()
	events := worldmap.Archive.SearchEvents(q)
	worldMu.RUnlock()
	writeJSON(res, events)
}
