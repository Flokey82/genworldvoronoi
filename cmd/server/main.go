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
	"strings"
	"sync"
	"time"

	"github.com/Flokey82/genworldvoronoi"
	"github.com/Flokey82/genworldvoronoi/civ2"
	"github.com/gorilla/mux"
)

var (
	worldmap       *genworldvoronoi.Map
	worldMu        sync.RWMutex
	tileCache      = newTilePNGCache(4096)
	fastPNGEncoder = png.Encoder{CompressionLevel: png.BestSpeed}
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
	numPoints               int     = 1000000
	numVolcanoes            int     = 10
	jitter                  float64 = 0.0
	useGlobe                bool    = false
	useEarth                bool    = false
	enableIceAge            bool    = true
	earthTopoPath           string  = ""
	earthBathyPath          string  = ""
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
	seedEntities                                  bool    = true
	magicMode                                     string  = "subtle"
	packDirsFlag                                  string  = "../../packs,packs"
)

func init() {
	flag.Int64Var(&seed, "seed", seed, "the world seed")
	flag.IntVar(&numPlates, "num_plates", numPlates, "number of plates")
	flag.IntVar(&numPoints, "num_points", numPoints, "number of points")
	flag.IntVar(&numVolcanoes, "num_volcanoes", numVolcanoes, "number of volcanoes")
	flag.BoolVar(&useGlobe, "use_globe", useGlobe, "use 3D globe")
	flag.BoolVar(&useEarth, "earth", useEarth, "use Earth topography instead of procedural plate tectonics")
	flag.BoolVar(&enableIceAge, "ice_age", enableIceAge, "enable Pleistocene Ice Age glacial carving, fjords & moraines on procedural worlds")
	flag.StringVar(&earthTopoPath, "earth_topo", earthTopoPath, "equirectangular Earth topography PNG/JPEG (e.g. NASA GEBCO)")
	flag.StringVar(&earthBathyPath, "earth_bathy", earthBathyPath, "equirectangular Earth bathymetry PNG/JPEG paired with -earth_topo")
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
	flag.StringVar(&magicMode, "magic", magicMode, "magic intensity: none, subtle, mythic")
	flag.StringVar(&packDirsFlag, "packs", packDirsFlag, "comma-separated directories for drop-in content packs")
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
	cfg.GeoConfig.UseEarth = useEarth
	cfg.GeoConfig.EnableIceAge = enableIceAge
	cfg.GeoConfig.EarthTopoPath = earthTopoPath
	cfg.GeoConfig.EarthBathyPath = earthBathyPath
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
	switch strings.ToLower(strings.TrimSpace(magicMode)) {
	case "none":
		cfg.CivConfig.MagicLevel = civ2.MagicNone
	case "mythic":
		cfg.CivConfig.MagicLevel = civ2.MagicMythic
	default:
		cfg.CivConfig.MagicLevel = civ2.MagicSubtle
	}
	if packDirsFlag != "" {
		cfg.CivConfig.PackDirs = strings.Split(packDirsFlag, ",")
	}

	// Initialize the planet.
	sp, err := genworldvoronoi.NewMapFromConfig(seed, cfg)
	if err != nil {
		log.Fatal(err)
	}
	tWarm := time.Now()
	sp.WarmTileCaches()
	log.Println("Warmed tile caches in ", time.Since(tWarm).String())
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
	router.HandleFunc("/tick_century_stream", tickCenturyStreamHandler)
	router.HandleFunc("/tick_year", tickYearHandler)
	router.HandleFunc("/tick_day", tickDayHandler)
	router.HandleFunc("/api/weather", apiWeatherHandler)
	router.HandleFunc("/api/people", apiPeopleHandler)
	router.HandleFunc("/api/people/{id}", apiPersonDetailHandler)
	router.HandleFunc("/api/events", apiEventsHandler)
	router.HandleFunc("/api/stories", apiStoriesHandler)
	router.HandleFunc("/api/chronicle", apiChronicleHandler)
	router.HandleFunc("/api/eras", apiErasHandler)
	router.HandleFunc("/api/cultures", apiCulturesHandler)
	router.HandleFunc("/api/cultures/{id}/arch.svg", apiCultureArchSVGHandler)
	router.HandleFunc("/api/ecology", apiEcologyHandler)
	router.HandleFunc("/api/wars", apiWarsHandler)
	router.HandleFunc("/api/artifacts", apiArtifactsHandler)
	router.HandleFunc("/api/magic", apiMagicHandler)
	router.HandleFunc("/api/intrigue", apiIntrigueHandler)
	router.HandleFunc("/api/houses", apiHousesHandler)
	router.HandleFunc("/api/houses/{id}/crest.svg", apiHouseCrestSVGHandler)
	router.HandleFunc("/api/folklore", apiFolkloreHandler)
	router.HandleFunc("/api/world_events", apiWorldEventsHandler)
	router.HandleFunc("/api/chronicle.md", apiChronicleMarkdownHandler)
	router.HandleFunc("/api/chronicle.json", apiChronicleJSONDownloadHandler)
	router.HandleFunc("/api/packs", apiPacksHandler)
	router.HandleFunc("/api/packs/toggle", apiPacksToggleHandler)
	router.HandleFunc("/api/packs/reload", apiPacksReloadHandler)
	router.HandleFunc("/api/packs/preview", apiPacksPreviewHandler)
	router.HandleFunc("/api/hud", apiHudHandler)
	router.HandleFunc("/api/city_detail", apiCityDetailHandler)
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
		WriteTimeout:      300 * time.Second,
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
		worldmap.Geo.Calendar.TickYear()
	}
	year := worldmap.Geo.Calendar.GetYear()
	worldMu.Unlock()
	tileCache.clear()
	log.Printf("tickCenturyHandler -> Year %d", year)
	writeJSON(res, map[string]any{"year": year})
}

func tickCenturyStreamHandler(res http.ResponseWriter, req *http.Request) {
	totalYears := 100
	if yStr := req.URL.Query().Get("years"); yStr != "" {
		if parsed, err := strconv.Atoi(yStr); err == nil && parsed > 0 {
			totalYears = parsed
			if totalYears > 500 {
				totalYears = 500
			}
		}
	}

	flusher, ok := res.(http.Flusher)
	if !ok {
		http.Error(res, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	res.Header().Set("Content-Type", "text/event-stream")
	res.Header().Set("Cache-Control", "no-cache")
	res.Header().Set("Connection", "keep-alive")
	res.Header().Set("X-Accel-Buffering", "no")

	sendEvent := func(done int, finished bool) bool {
		worldMu.RLock()
		payload := buildHudPayloadLocked()
		worldMu.RUnlock()
		payload["done"] = done
		payload["total"] = totalYears
		payload["finished"] = finished
		data, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(res, "data: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	// Send immediate initial progress event (0/100) so the UI progress bar activates instantly.
	if !sendEvent(0, false) {
		return
	}

	const batchSize = 2
	for done := 0; done < totalYears; {
		if req.Context().Err() != nil {
			tileCache.clear()
			return
		}
		step := batchSize
		if done+step > totalYears {
			step = totalYears - done
		}
		worldMu.Lock()
		for i := 0; i < step; i++ {
			worldmap.Tick()
			worldmap.Geo.Calendar.TickYear()
		}
		worldMu.Unlock()
		done += step

		finished := done >= totalYears
		if finished {
			tileCache.clear()
		}
		if !sendEvent(done, finished) {
			return
		}
	}
}

func tickYearHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.Lock()
	worldmap.Tick()
	worldmap.Geo.Calendar.TickYear()
	year := worldmap.Geo.Calendar.GetYear()
	worldMu.Unlock()
	tileCache.clear()
	log.Printf("tickYearHandler -> Year %d", year)
	writeJSON(res, map[string]any{"year": year})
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
		res.Header().Set("Cache-Control", "public, max-age=300")
		res.Header().Set("Content-Length", strconv.Itoa(len(cached)))
		_, _ = res.Write(cached)
		return
	}

	// Skip rendering if the browser already canceled this off-screen tile during fast panning.
	if req.Context().Err() != nil {
		return
	}

	worldMu.RLock()
	img := worldmap.GetTile(tileX, tileY, tileZ, displayMode, vectorMode, rivers, trade, lakes, shadows, aspectshadows)
	worldMu.RUnlock()

	if req.Context().Err() != nil {
		return
	}

	pngBytes, err := encodePNG(img)
	if err != nil {
		http.Error(res, "failed to encode tile", http.StatusInternalServerError)
		return
	}
	tileCache.put(cacheKey, pngBytes)
	res.Header().Set("Content-Type", "image/png")
	res.Header().Set("Cache-Control", "public, max-age=300")
	res.Header().Set("Content-Length", strconv.Itoa(len(pngBytes)))
	_, _ = res.Write(pngBytes)
}

func encodePNG(img image.Image) ([]byte, error) {
	buffer := bytes.NewBuffer(make([]byte, 0, 64*1024))
	if err := fastPNGEncoder.Encode(buffer, img); err != nil {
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

func apiStoriesHandler(res http.ResponseWriter, req *http.Request) {
	tone := req.URL.Query().Get("tone")
	limit := 25
	if lStr := req.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.Atoi(lStr); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}
	worldMu.RLock()
	stories := worldmap.Civ.ExtractStories(tone, limit)
	year := worldmap.Geo.Calendar.GetYear()
	worldMu.RUnlock()
	writeJSON(res, map[string]any{
		"year":    year,
		"stories": stories,
	})
}

func apiChronicleHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	bundle := worldmap.Civ.BuildStoryBundle(30)
	worldMu.RUnlock()
	writeJSON(res, bundle)
}

func apiErasHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	eras := worldmap.Civ.ComputeEras()
	worldMu.RUnlock()
	writeJSON(res, eras)
}

func apiCulturesHandler(res http.ResponseWriter, req *http.Request) {
	type cultureDTO struct {
		ID             int                          `json:"id"`
		Name           string                       `json:"name"`
		Type           string                       `json:"type"`
		OriginLat      float64                      `json:"origin_lat"`
		OriginLon      float64                      `json:"origin_lon"`
		Prestige       float64                      `json:"prestige"`
		GoldenAgeYears int                          `json:"golden_age_years"`
		ArcaneSchool   string                       `json:"arcane_school,omitempty"`
		Skills         []string                     `json:"skills"`
		Ethos          []civ2.CultureTradition      `json:"ethos,omitempty"`
		Specialties    []*civ2.RegionalGood         `json:"specialties,omitempty"`
		Architecture   *civ2.VernacularArchitecture `json:"architecture,omitempty"`
		ArchDesc       string                       `json:"arch_description,omitempty"`
		Attire         *civ2.CulturalAttire         `json:"attire,omitempty"`
		Cuisine        *civ2.CulturalCuisine        `json:"cuisine,omitempty"`
	}
	worldMu.RLock()
	list := make([]cultureDTO, 0, len(worldmap.Civ.Cultures.Objects))
	for _, c := range worldmap.Civ.Cultures.Objects {
		var lat, lon float64
		if c.ID >= 0 && c.ID < len(worldmap.Geo.LatLon) {
			lat, lon = worldmap.Geo.LatLon[c.ID][0], worldmap.Geo.LatLon[c.ID][1]
		}
		skills := make([]string, 0, len(c.Skills))
		for _, sk := range c.Skills {
			skills = append(skills, sk.Name)
		}
		dto := cultureDTO{
			ID:             c.ID,
			Name:           c.Name,
			Type:           c.Type.String(),
			OriginLat:      lat,
			OriginLon:      lon,
			Prestige:       c.Prestige,
			GoldenAgeYears: c.GoldenAgeYears,
			ArcaneSchool:   c.ArcaneSchool,
			Skills:         skills,
			Ethos:          c.Ethos,
			Specialties:    c.Specialties,
			Architecture:   c.Architecture,
			Attire:         c.Attire,
			Cuisine:        c.Cuisine,
		}
		if c.Architecture != nil {
			dto.ArchDesc = c.Architecture.Description()
		}
		list = append(list, dto)
	}
	worldMu.RUnlock()
	writeJSON(res, list)
}

func apiCultureArchSVGHandler(res http.ResponseWriter, req *http.Request) {
	id, err := strconv.Atoi(mux.Vars(req)["id"])
	if err != nil {
		http.Error(res, "invalid culture id", http.StatusBadRequest)
		return
	}
	worldMu.RLock()
	c := worldmap.Civ.GetCulture(id)
	var svg string
	if c != nil && c.Architecture != nil {
		svg = c.Architecture.RenderFacadeSVG()
	}
	worldMu.RUnlock()
	if svg == "" {
		http.Error(res, "culture architecture not found", http.StatusNotFound)
		return
	}
	res.Header().Set("Content-Type", "image/svg+xml")
	_, _ = res.Write([]byte(svg))
}

func apiEcologyHandler(res http.ResponseWriter, req *http.Request) {
	kingdom := req.URL.Query().Get("kingdom")
	worldMu.RLock()
	species := worldmap.Bio.GetSpeciesSummaries(kingdom)
	worldMu.RUnlock()
	writeJSON(res, species)
}

func apiWarsHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	wars := append([]*civ2.War(nil), worldmap.Civ.Wars...)
	worldMu.RUnlock()
	writeJSON(res, wars)
}

func apiArtifactsHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	arts := append([]*civ2.Artifact(nil), worldmap.Civ.Artifacts...)
	worldMu.RUnlock()
	writeJSON(res, arts)
}

func apiMagicHandler(res http.ResponseWriter, req *http.Request) {
	type nexusDTO struct {
		RegionID int     `json:"region_id"`
		Lat      float64 `json:"lat"`
		Lon      float64 `json:"lon"`
		Strength float64 `json:"strength"`
	}
	worldMu.RLock()
	nexRegs := worldmap.Geo.GetLeyNexuses(0.68, 10)
	nexuses := make([]nexusDTO, 0, len(nexRegs))
	for _, r := range nexRegs {
		nexuses = append(nexuses, nexusDTO{
			RegionID: r,
			Lat:      worldmap.Geo.LatLon[r][0],
			Lon:      worldmap.Geo.LatLon[r][1],
			Strength: worldmap.Geo.LeyIntensity[r],
		})
	}
	payload := map[string]any{
		"magic_level":   worldmap.Civ.MagicLevel.String(),
		"ley_nexuses":   nexuses,
		"arcane_orders": worldmap.Civ.ArcaneOrders,
		"mythic_beasts": worldmap.Civ.MythicThreats,
		"wonders":       worldmap.Civ.Wonders,
		"trade_leagues": worldmap.Civ.TradeLeagues,
	}
	worldMu.RUnlock()
	writeJSON(res, payload)
}

func apiIntrigueHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	payload := map[string]any{
		"courts":    worldmap.Civ.GetCourtSummaries(25),
		"schemes":   append([]*civ2.Scheme(nil), worldmap.Civ.Schemes...),
		"goap_arcs": append([]*civ2.GOAPArc(nil), worldmap.Civ.GOAPArcs...),
		"secrets":   append([]*civ2.Secret(nil), worldmap.Civ.Secrets...),
		"hooks":     append([]*civ2.Hook(nil), worldmap.Civ.Hooks...),
		"rumors":    append([]*civ2.Rumor(nil), worldmap.Civ.Rumors...),
	}
	worldMu.RUnlock()
	writeJSON(res, payload)
}

func apiHousesHandler(res http.ResponseWriter, req *http.Request) {
	type houseDTO struct {
		*civ2.DynasticHouse
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
	}
	worldMu.RLock()
	houses := make([]houseDTO, 0, len(worldmap.Civ.Houses))
	for _, h := range worldmap.Civ.Houses {
		var lat, lon float64
		if h.RegionID >= 0 && h.RegionID < len(worldmap.Geo.LatLon) {
			lat, lon = worldmap.Geo.LatLon[h.RegionID][0], worldmap.Geo.LatLon[h.RegionID][1]
		}
		houses = append(houses, houseDTO{DynasticHouse: h, Lat: lat, Lon: lon})
	}
	feuds := append([]*civ2.HouseFeud(nil), worldmap.Civ.HouseFeuds...)
	worldMu.RUnlock()
	writeJSON(res, map[string]any{
		"houses": houses,
		"feuds":  feuds,
	})
}

func apiHouseCrestSVGHandler(res http.ResponseWriter, req *http.Request) {
	id, err := strconv.Atoi(mux.Vars(req)["id"])
	if err != nil {
		http.Error(res, "invalid house id", http.StatusBadRequest)
		return
	}
	worldMu.RLock()
	var svg string
	for _, h := range worldmap.Civ.Houses {
		if h.ID == id {
			svg = h.RenderCrestSVG()
			break
		}
	}
	worldMu.RUnlock()
	if svg == "" {
		http.Error(res, "house not found", http.StatusNotFound)
		return
	}
	res.Header().Set("Content-Type", "image/svg+xml")
	_, _ = res.Write([]byte(svg))
}

func apiFolkloreHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	payload := map[string]any{
		"creation_myths": append([]*civ2.CreationMyth(nil), worldmap.Civ.CreationMyths...),
		"ballads":        append([]*civ2.FolkBallad(nil), worldmap.Civ.Ballads...),
		"prophecies":     append([]*civ2.Prophecy(nil), worldmap.Civ.Prophecies...),
	}
	worldMu.RUnlock()
	writeJSON(res, payload)
}

func apiWorldEventsHandler(res http.ResponseWriter, req *http.Request) {
	type landmarkDTO struct {
		Kind     string  `json:"kind"` // "wonder", "ruin", "mythic", "plague"
		Name     string  `json:"name"`
		Subtitle string  `json:"subtitle"`
		Lat      float64 `json:"lat"`
		Lon      float64 `json:"lon"`
		Active   bool    `json:"active"`
	}
	worldMu.RLock()
	var landmarks []landmarkDTO
	for _, w := range worldmap.Civ.Wonders {
		if w.RegionID >= 0 && w.RegionID < len(worldmap.Geo.LatLon) {
			landmarks = append(landmarks, landmarkDTO{
				Kind:     "wonder",
				Name:     w.Name,
				Subtitle: fmt.Sprintf("Wonder of %s (%s, Yr %d)", w.CityName, w.CultureName, w.BuiltYear),
				Lat:      worldmap.Geo.LatLon[w.RegionID][0],
				Lon:      worldmap.Geo.LatLon[w.RegionID][1],
				Active:   true,
			})
		}
	}
	for _, ru := range worldmap.Civ.Ruins {
		sub := fmt.Sprintf("%s · %s", ru.AgeKind, ru.ArchStyle)
		if ru.Explored {
			sub += fmt.Sprintf(" (Explored Yr %d by %s)", ru.ExploredYear, ru.ExplorerName)
		}
		landmarks = append(landmarks, landmarkDTO{
			Kind:     "ruin",
			Name:     ru.Name,
			Subtitle: sub,
			Lat:      ru.Lat,
			Lon:      ru.Lon,
			Active:   !ru.Explored,
		})
	}
	for _, mt := range worldmap.Civ.MythicThreats {
		if mt.RegionID >= 0 && mt.RegionID < len(worldmap.Geo.LatLon) {
			sub := fmt.Sprintf("%s · Awakened Yr %d", mt.Kind, mt.AwakenedYear)
			if !mt.Active {
				sub = fmt.Sprintf("Slain Yr %d by %s", mt.SlainYear, mt.SlayerName)
			}
			landmarks = append(landmarks, landmarkDTO{
				Kind:     "mythic",
				Name:     mt.Name,
				Subtitle: sub,
				Lat:      worldmap.Geo.LatLon[mt.RegionID][0],
				Lon:      worldmap.Geo.LatLon[mt.RegionID][1],
				Active:   mt.Active,
			})
		}
	}
	for _, pl := range worldmap.Civ.Plagues {
		if pl.Active {
			for idx, cid := range pl.InfectedCityIDs {
				if cid >= 0 && cid < len(worldmap.Geo.LatLon) {
					cname := pl.OriginCityName
					if idx < len(pl.InfectedCityNames) {
						cname = pl.InfectedCityNames[idx]
					}
					landmarks = append(landmarks, landmarkDTO{
						Kind:     "plague",
						Name:     pl.Name,
						Subtitle: fmt.Sprintf("%s active in %s (%d fallen)", pl.Strain, cname, pl.TotalDeaths),
						Lat:      worldmap.Geo.LatLon[cid][0],
						Lon:      worldmap.Geo.LatLon[cid][1],
						Active:   true,
					})
				}
			}
		}
	}
	payload := map[string]any{
		"ruins":       append([]*civ2.Ruin(nil), worldmap.Civ.Ruins...),
		"expeditions": append([]*civ2.Expedition(nil), worldmap.Civ.Expeditions...),
		"plagues":     append([]*civ2.Plague(nil), worldmap.Civ.Plagues...),
		"festivals":   append([]*civ2.Festival(nil), worldmap.Civ.Festivals...),
		"landmarks":   landmarks,
	}
	worldMu.RUnlock()
	writeJSON(res, payload)
}

func apiChronicleMarkdownHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	md := worldmap.Civ.ExportChronicleMarkdown(40)
	worldMu.RUnlock()
	res.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	res.Header().Set("Content-Disposition", `attachment; filename="world_chronicle.md"`)
	_, _ = res.Write([]byte(md))
}

func apiChronicleJSONDownloadHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	data, err := worldmap.Civ.ExportChronicleJSON(40)
	worldMu.RUnlock()
	if err != nil {
		http.Error(res, "failed to encode chronicle json", http.StatusInternalServerError)
		return
	}
	res.Header().Set("Content-Type", "application/json; charset=utf-8")
	res.Header().Set("Content-Disposition", `attachment; filename="world_chronicle.json"`)
	_, _ = res.Write(data)
}

func apiPacksHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	var summaries any = []any{}
	var issues any = []any{}
	var phraseKeys []string
	var recent []civ2.FiredStoryletRecord
	if worldmap.Civ.Packs != nil {
		summaries = worldmap.Civ.Packs.Summaries()
		issues = worldmap.Civ.Packs.LintIssues()
		if b := worldmap.Civ.Packs.Bundle(); b != nil && b.Phrases != nil {
			for _, g := range b.Phrases.GeneratorNames() {
				phraseKeys = append(phraseKeys, "gen:"+g)
			}
			phraseKeys = append(phraseKeys, b.Phrases.Keys()...)
		}
	}
	if worldmap.Civ.Storylets != nil {
		recent = append([]civ2.FiredStoryletRecord(nil), worldmap.Civ.Storylets.RecentFired...)
	}
	worldMu.RUnlock()
	writeJSON(res, map[string]any{
		"packs":            summaries,
		"lint_issues":      issues,
		"phrase_keys":      phraseKeys,
		"recent_storylets": recent,
	})
}

func apiPacksToggleHandler(res http.ResponseWriter, req *http.Request) {
	id := req.URL.Query().Get("id")
	enabled := req.URL.Query().Get("enabled") == "true"
	if id == "" {
		http.Error(res, "missing pack id", http.StatusBadRequest)
		return
	}
	worldMu.Lock()
	ok := false
	if worldmap.Civ.Packs != nil {
		ok = worldmap.Civ.Packs.SetPackEnabled(id, enabled)
	}
	worldMu.Unlock()
	if !ok {
		http.Error(res, "pack not found", http.StatusNotFound)
		return
	}
	apiPacksHandler(res, req)
}

func apiPacksReloadHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.Lock()
	var reloadErr error
	if worldmap.Civ.Packs != nil {
		reloadErr = worldmap.Civ.Packs.Reload()
	}
	worldMu.Unlock()
	if reloadErr != nil {
		http.Error(res, "pack reload failed: "+reloadErr.Error(), http.StatusInternalServerError)
		return
	}
	apiPacksHandler(res, req)
}

func apiPacksPreviewHandler(res http.ResponseWriter, req *http.Request) {
	key := req.URL.Query().Get("key")
	if key == "" {
		key = "chronicle.ending.tragic"
	}
	worldMu.RLock()
	var samples []string
	if b := worldmap.Civ.PackBundle(); b != nil && b.Phrases != nil {
		sampleVars := map[string]string{
			"year":               fmt.Sprintf("%d", worldmap.Geo.Calendar.GetYear()),
			"weather.atmosphere": "wind-swept",
			"culture.name":       "Vaelor",
			"culture.arch":       "steep-gabled cedar halls",
			"culture.attire":     "indigo-dyed highland wool",
			"culture.dish":       "Spiced Elk Stew",
			"culture.drink":      "Wild Berry Mead",
			"city.name":          "Oakhaven",
			"place":              "Oakhaven",
			"totem":              "Glacier Elk",
			"actor.name":         "Alden Vance",
			"actor.last_name":    "Vance",
			"target.name":        "Mira Thorne",
			"first_msg":          "A secret pact was sealed at midnight.",
			"last_msg":           "The conspiracy collapsed in open court.",
		}
		sampleTags := map[string]string{
			"climate": "Cold Subpolar",
			"magic":   worldmap.Civ.MagicLevel.String(),
			"coastal": "true",
		}
		for i := 0; i < 3; i++ {
			if strings.HasPrefix(key, "gen:") {
				gName := strings.TrimPrefix(key, "gen:")
				assigned := map[string]string{"owner": "Alden", "[owner]": "Alden"}
				if s, ok := b.Phrases.RenderGenerator(gName, sampleVars, sampleTags, assigned, worldmap.Civ.Rand); ok {
					samples = append(samples, s)
				}
			} else if s, ok := b.Phrases.Render(key, sampleVars, sampleTags, worldmap.Civ.Rand); ok {
				samples = append(samples, s)
			}
		}
	}
	worldMu.RUnlock()
	writeJSON(res, map[string]any{
		"key":     key,
		"samples": samples,
	})
}

func buildHudPayloadLocked() map[string]any {
	snap := worldmap.GetWeatherSnapshot()
	eras := worldmap.Civ.ComputeEras()
	curEra := "Age of First Hearths"
	if len(eras) > 0 {
		curEra = eras[len(eras)-1].Name
	}
	activeWars := 0
	for _, w := range worldmap.Civ.Wars {
		if w.Active {
			activeWars++
		}
	}
	activePlagues := 0
	for _, pl := range worldmap.Civ.Plagues {
		if pl.Active {
			activePlagues++
		}
	}
	enabledPacks := 0
	if worldmap.Civ.Packs != nil {
		for _, s := range worldmap.Civ.Packs.Summaries() {
			if s.Enabled {
				enabledPacks++
			}
		}
	}
	totalP, livingP, _, totalEv := worldmap.Archive.Stats()
	season := "Spring"
	switch {
	case snap.DayOfYear >= 80 && snap.DayOfYear < 172:
		season = "Spring"
	case snap.DayOfYear >= 172 && snap.DayOfYear < 265:
		season = "Summer"
	case snap.DayOfYear >= 265 && snap.DayOfYear < 355:
		season = "Autumn"
	default:
		season = "Winter"
	}
	enso := "Neutral"
	if snap.ClimateAnomaly > 0.35 {
		enso = "El Niño (Warm)"
	} else if snap.ClimateAnomaly < -0.35 {
		enso = "La Niña (Cool)"
	}
	return map[string]any{
		"year":            snap.Year,
		"day_of_year":     snap.DayOfYear,
		"season":          season,
		"current_era":     curEra,
		"magic_level":     worldmap.Civ.MagicLevel.String(),
		"enso":            enso,
		"active_storms":   len(snap.Storms),
		"active_droughts": len(snap.Droughts),
		"active_wars":     activeWars,
		"active_plagues":  activePlagues,
		"cities":          len(worldmap.Civ.Cities.Objects),
		"cultures":        len(worldmap.Civ.Cultures.Objects),
		"houses":          len(worldmap.Civ.Houses),
		"wonders":         len(worldmap.Civ.Wonders),
		"living_people":   livingP,
		"total_people":    totalP,
		"total_events":    totalEv,
		"enabled_packs":   enabledPacks,
	}
}

func apiHudHandler(res http.ResponseWriter, req *http.Request) {
	worldMu.RLock()
	payload := buildHudPayloadLocked()
	worldMu.RUnlock()
	writeJSON(res, payload)
}

func apiCityDetailHandler(res http.ResponseWriter, req *http.Request) {
	name := strings.TrimSpace(req.URL.Query().Get("name"))
	cleanName := strings.TrimSuffix(name, " (settlement)")
	idStr := strings.TrimSpace(req.URL.Query().Get("id"))
	reqID := -1
	if idStr != "" {
		if parsed, err := strconv.Atoi(idStr); err == nil {
			reqID = parsed
		}
	}

	worldMu.RLock()
	var targetCity *civ2.City
	var targetSettle *civ2.Settlement

	if reqID >= 0 {
		targetCity = worldmap.Civ.Cities.GetAt(reqID)
		if targetCity == nil {
			targetSettle = worldmap.Civ.Settlements.GetAt(reqID)
		}
	}
	if targetCity == nil && targetSettle == nil && name != "" {
		for _, c := range worldmap.Civ.Cities.Objects {
			if strings.EqualFold(c.Name, name) || strings.EqualFold(c.Name, cleanName) {
				targetCity = c
				break
			}
		}
	}
	if targetCity == nil && targetSettle == nil && name != "" {
		for _, s := range worldmap.Civ.Settlements.Objects {
			if strings.EqualFold(s.Name, name) || strings.EqualFold(s.Name, cleanName) {
				targetSettle = s
				break
			}
		}
	}

	if targetCity == nil && targetSettle == nil {
		worldMu.RUnlock()
		http.Error(res, "location not found", http.StatusNotFound)
		return
	}

	var (
		regionID      int
		locName       string
		entityKind    string
		population    int
		founded       int64
		abandonedYear int64
		abandonCause  string
		culture       *civ2.Culture
		gov           *civ2.GoverningPeople
		flavorText    string
	)
	if targetCity != nil {
		regionID = targetCity.ID
		locName = targetCity.Name
		entityKind = "city"
		population = targetCity.Population
		founded = targetCity.Founded
		culture = targetCity.Culture
		gov = targetCity.GoverningPeople
		flavorText = worldmap.Civ.GenerateCityFlavorText(targetCity)
	} else {
		regionID = targetSettle.ID
		locName = targetSettle.Name
		entityKind = "settlement"
		population = targetSettle.Population
		founded = targetSettle.Founded
		abandonedYear = targetSettle.AbandonedYear
		abandonCause = targetSettle.AbandonCause
		culture = targetSettle.Culture
		gov = targetSettle.GoverningPeople
		flavorText = worldmap.Civ.GenerateCityFlavorText(targetSettle)
	}
	abandoned := population == 0 || strings.Contains(strings.ToLower(locName), "(abandoned)")

	var lat, lon float64
	if regionID >= 0 && regionID < len(worldmap.Geo.LatLon) {
		lat, lon = worldmap.Geo.LatLon[regionID][0], worldmap.Geo.LatLon[regionID][1]
	}
	ley := 0.0
	if regionID >= 0 && regionID < len(worldmap.Geo.LeyIntensity) {
		ley = worldmap.Geo.LeyIntensity[regionID]
	}

	payload := map[string]any{
		"id":             regionID,
		"name":           locName,
		"entity_kind":    entityKind,
		"population":     population,
		"founded":        founded,
		"abandoned":      abandoned,
		"abandoned_year": abandonedYear,
		"abandon_cause":  abandonCause,
		"lat":            lat,
		"lon":            lon,
		"climate":        string(worldmap.Civ.ClassifyRegionClimate(regionID)),
		"weather":        worldmap.Geo.WeatherAtmospherePhrase(regionID),
		"flavor_text":    flavorText,
		"ley":            ley,
	}

	if culture != nil {
		c := culture
		payload["culture_id"] = c.ID
		payload["culture_name"] = c.Name
		if c.Architecture != nil {
			payload["arch_style"] = c.Architecture.StyleName
			payload["arch_desc"] = c.Architecture.Description()
		}
		if c.Attire != nil {
			payload["dyes"] = []civ2.DyeSwatch{c.Attire.PrimaryDye, c.Attire.AccentDye, c.Attire.NobleDye}
			payload["everyday_dress"] = c.Attire.EverydayDress
		}
		if c.Cuisine != nil {
			payload["feast_dish"] = c.Cuisine.FeastDish()
			payload["signature_drink"] = c.Cuisine.SignatureDrinkName()
		}
	}

	// Ruler & Court advisors for this city or settlement!
	if gov != nil {
		if gov.Leadership != nil && gov.Leadership.Leader != nil {
			ldr := gov.Leadership.Leader
			payload["ruler"] = map[string]any{
				"id":    ldr.ID,
				"name":  ldr.Name(),
				"title": ldr.Title,
				"alive": !ldr.Dead(),
			}
		}
		if gov.Court != nil {
			type cmDTO struct {
				PersonID int    `json:"person_id"`
				Name     string `json:"name"`
				Title    string `json:"title"`
				Role     string `json:"role"`
				Agenda   string `json:"agenda"`
			}
			var advisors []cmDTO
			for _, cm := range gov.Court.Members {
				if cm != nil && cm.Person != nil && !cm.Person.Dead() {
					advisors = append(advisors, cmDTO{
						PersonID: cm.Person.ID,
						Name:     cm.Person.Name(),
						Title:    cm.Title,
						Role:     string(cm.Role),
						Agenda:   string(cm.Agenda),
					})
				}
			}
			payload["court"] = advisors
		}
	}

	var wonders []string
	for _, w := range worldmap.Civ.Wonders {
		if w.RegionID == regionID {
			wonders = append(wonders, w.Name)
		}
	}
	payload["wonders"] = wonders

	var activePlagues []string
	for _, pl := range worldmap.Civ.Plagues {
		if pl.Active {
			for _, cid := range pl.InfectedCityIDs {
				if cid == regionID {
					activePlagues = append(activePlagues, pl.Name)
					break
				}
			}
		}
	}
	payload["active_plagues"] = activePlagues

	// Attach any matching Ruin record at this region (for abandoned settlements / fallen cities).
	for _, ru := range worldmap.Civ.Ruins {
		if ru.RegionID == regionID {
			payload["ruin"] = map[string]any{
				"name":              ru.Name,
				"age_kind":          ru.AgeKind,
				"former_city_name":  ru.FormerCityName,
				"fall_cause":        ru.CauseOfFall,
				"fall_year":         ru.FallYear,
				"lore":              ru.Lore,
				"buried_relic_name": ru.BuriedRelicName,
				"explored":          ru.Explored,
				"explorer_name":     ru.ExplorerName,
				"discovery_summary": ru.DiscoverySummary,
			}
			if abandonCause == "" && ru.CauseOfFall != "" {
				payload["abandon_cause"] = ru.CauseOfFall
			}
			if abandonedYear == 0 && ru.FallYear != 0 {
				payload["abandoned_year"] = ru.FallYear
			}
			break
		}
	}

	// Collect full chronological location history (founding, resettlements, disasters, abandonment, leaders, trade, etc.).
	type histDTO struct {
		Year int64    `json:"year"`
		Type string   `json:"type"`
		Msg  string   `json:"msg"`
		Tags []string `json:"tags,omitempty"`
	}
	locEvents := worldmap.Civ.History.GetLocationHistory(regionID)
	// Cap to the most recent 60 events while keeping chronological order (and always preserving the founding event).
	if len(locEvents) > 60 {
		trimmed := make([]*civ2.Event, 0, 60)
		trimmed = append(trimmed, locEvents[0])
		trimmed = append(trimmed, locEvents[len(locEvents)-59:]...)
		locEvents = trimmed
	}
	histList := make([]histDTO, 0, len(locEvents))
	for _, ev := range locEvents {
		histList = append(histList, histDTO{
			Year: ev.Year,
			Type: ev.Type,
			Msg:  ev.Msg,
			Tags: ev.Tags,
		})
	}
	payload["history"] = histList

	worldMu.RUnlock()
	writeJSON(res, payload)
}
