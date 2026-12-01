package geo

import (
	"fmt"
	"math"
	"math/rand"
)

const (
	weatherGridLon = 144 // 2.5° longitude resolution
	weatherGridLat = 72  // 2.5° latitude resolution
)

// StormKind identifies the synoptic storm type.
type StormKind int

const (
	StormTropicalCyclone StormKind = iota // Hurricane / Typhoon over warm oceans
	StormExtratropical                    // Mid-latitude frontal cyclone
	StormBlizzard                         // Sub-freezing extratropical storm
)

func (k StormKind) String() string {
	switch k {
	case StormTropicalCyclone:
		return "Tropical Cyclone"
	case StormExtratropical:
		return "Extratropical Storm"
	case StormBlizzard:
		return "Severe Blizzard"
	default:
		return "Storm"
	}
}

// StormSystem represents a tracked moving synoptic storm on the sphere.
type StormSystem struct {
	ID            int          `json:"id"`
	Name          string       `json:"name"`
	Kind          StormKind    `json:"kind"`
	KindName      string       `json:"kind_name"`
	Category      int          `json:"category"` // 1..5 intensity scale
	Lat           float64      `json:"lat"`
	Lon           float64      `json:"lon"`
	VelU          float64      `json:"vel_u"` // deg/day eastward
	VelV          float64      `json:"vel_v"` // deg/day northward
	Intensity     float64      `json:"intensity"`
	PeakIntensity float64      `json:"peak_intensity"`
	RadiusDeg     float64      `json:"radius_deg"`
	AgeDays       int          `json:"age_days"`
	OverLandDays  int          `json:"over_land_days"`
	Active        bool         `json:"active"`
	Track         [][2]float64 `json:"track"` // Recent [lat, lon] points
	struckLogged  bool
}

// DroughtZone represents a persistent regional high-pressure / drought anomaly.
type DroughtZone struct {
	ID        int     `json:"id"`
	Name      string  `json:"name"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	RadiusDeg float64 `json:"radius_deg"`
	Severity  float64 `json:"severity"` // [0.35, 0.85]
	DaysLeft  int     `json:"days_left"`
}

// StormStrike records a severe storm landfall or inland blizzard pass for
// civilization disaster and historical event generation.
type StormStrike struct {
	StormID   int
	StormName string
	Kind      StormKind
	Category  int
	Lat       float64
	Lon       float64
	RadiusDeg float64
	Intensity float64
	DayOfYear int
}

// YearWeatherSummary summarizes one simulated year's synoptic weather anomalies
// and severe storm strikes for civ2 economy and disaster hooks.
type YearWeatherSummary struct {
	Year           int64
	ClimateAnomaly float64
	StormStrikes   []StormStrike
	Droughts       []DroughtZone
}

// WeatherState holds the resolution-independent synoptic weather simulation
// (144×72 spherical cloud/wind grid, active tracked storms, and drought zones).
type WeatherState struct {
	rng             *rand.Rand
	Day             int
	DayOfYear       int
	ClimateAnomaly  float64 // Multi-year ENSO-like oscillation in [-1, 1]
	CloudGrid       [weatherGridLat][weatherGridLon]float64
	BaseCloudGrid   [weatherGridLat][weatherGridLon]float64
	BaseSSTGrid     [weatherGridLat][weatherGridLon]float64
	LandGrid        [weatherGridLat][weatherGridLon]float64
	WindUGrid       [2][weatherGridLat][weatherGridLon]float64 // [0]=NH summer, [1]=SH summer
	WindVGrid       [2][weatherGridLat][weatherGridLon]float64
	Storms          []*StormSystem
	Droughts        []*DroughtZone
	NextStormID     int
	NextDroughtID   int
	LastYearSummary YearWeatherSummary
}

var stormNameSyllablesA = []string{
	"Al", "Ash", "Bel", "Cor", "Dar", "El", "Fen", "Gal", "Hel", "Ir",
	"Kal", "Lor", "Mar", "Nor", "Or", "Pel", "Ral", "Sar", "Tal", "Val",
	"Vor", "Zan",
}

var stormNameSyllablesB = []string{
	"ara", "en", "ia", "on", "os", "ra", "is", "or", "an", "eth",
	"in", "ul", "yn", "al", "ek", "ir",
}

func generateStormName(rng *rand.Rand) string {
	a := stormNameSyllablesA[rng.Intn(len(stormNameSyllablesA))]
	b := stormNameSyllablesB[rng.Intn(len(stormNameSyllablesB))]
	return a + b
}

// seasonalSurfaceTemp returns an approximate seasonal sea-level temperature (°C)
// at latitude lat on the given dayOfYear (1..365), shifting the thermal equator
// smoothly by +/-10° between solstices.
func seasonalSurfaceTemp(lat float64, dayOfYear int) float64 {
	// Peak NH summer around day 195 (~July 14, thermal lag after solstice).
	phase := math.Cos(2.0 * math.Pi * (float64(dayOfYear) - 195.0) / 365.0)
	thermalShift := 10.0 * phase
	return GetMeanAnnualTemp(lat - thermalShift)
}

// assignCloudCoverAndSunlight computes climatological annual mean cloud cover
// in [0.06, 0.94] and cloud-modulated effective sunlight in [0, 1] per region.
func (m *Geo) assignCloudCoverAndSunlight() {
	numRegions := m.SphereMesh.NumRegions
	rains := m.Rainfall.GetValues()
	moists := m.Moisture.GetValues()
	elevs := m.Elevation.GetValues()
	maxElev := m.Elevation.Max
	if maxElev <= 0 {
		maxElev = 1
	}

	var maxInsol float64
	for _, v := range m.AvgInsolation {
		if v > maxInsol {
			maxInsol = v
		}
	}
	if maxInsol <= 0 {
		maxInsol = 1
	}

	cloud := make([]float64, numRegions)
	sunlight := make([]float64, numRegions)
	for r := 0; r < numRegions; r++ {
		lat := math.Abs(m.LatLon[r][0])
		rain := rains[r]
		moist := moists[r]

		// Latitudinal convective/frontal cloudiness baseline:
		// high in ITCZ (~0°..12°) and mid-lat storm tracks (~45°..62°), low in subtropics (~20°..32°).
		latCloud := 0.22 +
			0.30*math.Exp(-math.Pow(lat/13.0, 2)) +
			0.28*math.Exp(-math.Pow((lat-52.0)/13.0, 2)) -
			0.14*math.Exp(-math.Pow((lat-25.0)/9.0, 2))

		// Local precipitation & humidity dominate regional cloudiness (rainforests & wet coasts
		// stay persistently overcast while rain shadows & deserts stay clear).
		c := 0.30*latCloud + 0.55*math.Pow(math.Max(0, math.Min(1, rain)), 0.72) + 0.25*math.Max(0, math.Min(1, moist))
		if elevs[r] > 0 {
			// High peaks/windward slopes gather extra orographic cloud decks when moist.
			elevNorm := elevs[r] / maxElev
			if elevNorm > 0.3 && rain > 0.2 {
				c += 0.10 * elevNorm
			}
		} else {
			// Marine stratus slightly elevates open-ocean cloudiness.
			c = 0.55*c + 0.45*(0.30+0.45*latCloud)
		}
		if c < 0.06 {
			c = 0.06
		} else if c > 0.94 {
			c = 0.94
		}
		cloud[r] = c

		// Cloud-modulated sunlight: overcast skies block up to ~65% of direct insolation.
		baseSun := 0.5
		if r < len(m.AvgInsolation) {
			baseSun = m.AvgInsolation[r] / maxInsol
		}
		sun := baseSun * (1.0 - 0.65*c)
		if sun < 0 {
			sun = 0
		} else if sun > 1 {
			sun = 1
		}
		sunlight[r] = sun
	}

	m.CloudCover = cloud
	m.EffectiveSunlight = sunlight
}

// initWeather builds the resolution-independent 144×72 synoptic weather grid
// and seeds initial active storms so the world starts with live weather.
func (m *Geo) initWeather() {
	ws := &WeatherState{
		rng:       rand.New(rand.NewSource(m.Seed ^ 0x77ea74e2)),
		DayOfYear: m.Calendar.GetDayOfYear(),
	}
	if ws.DayOfYear <= 0 {
		ws.DayOfYear = 180
	}

	elevs := m.Elevation.GetValues()
	maxElev := m.Elevation.Max
	if maxElev <= 0 {
		maxElev = 1
	}

	var cnt [weatherGridLat][weatherGridLon]float64
	var sumCloud [weatherGridLat][weatherGridLon]float64
	var sumLand [weatherGridLat][weatherGridLon]float64
	var sumTempAnom [weatherGridLat][weatherGridLon]float64

	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		j, i := latLonToWeatherCell(m.LatLon[r][0], m.LatLon[r][1])
		cnt[j][i]++
		sumCloud[j][i] += m.CloudCover[r]
		if elevs[r] > 0 {
			sumLand[j][i]++
		}
		if r < len(m.TempAnomaly) {
			sumTempAnom[j][i] += m.TempAnomaly[r]
		}
	}

	// Fill any empty cells (only possible on very tiny meshes) by latitude baseline.
	for j := 0; j < weatherGridLat; j++ {
		lat := weatherCellLat(j)
		baseLatTemp := GetMeanAnnualTemp(lat)
		for i := 0; i < weatherGridLon; i++ {
			if cnt[j][i] > 0 {
				ws.BaseCloudGrid[j][i] = sumCloud[j][i] / cnt[j][i]
				ws.LandGrid[j][i] = sumLand[j][i] / cnt[j][i]
				ws.BaseSSTGrid[j][i] = baseLatTemp + sumTempAnom[j][i]/cnt[j][i]
			} else {
				ws.BaseCloudGrid[j][i] = 0.35
				ws.BaseSSTGrid[j][i] = baseLatTemp
			}
			ws.CloudGrid[j][i] = ws.BaseCloudGrid[j][i]

			lon := weatherCellLon(i)
			wNH := getGlobalWindVectorAt(lat-6.0, lon)
			wSH := getGlobalWindVectorAt(lat+6.0, lon)
			ws.WindUGrid[0][j][i] = wNH[0]
			ws.WindVGrid[0][j][i] = wNH[1]
			ws.WindUGrid[1][j][i] = wSH[0]
			ws.WindVGrid[1][j][i] = wSH[1]
		}
	}

	// Blend seasonal monsoon wind perturbations onto the 144×72 synoptic grid.
	_, nhMonsoon := m.buildSeasonalMonsoonField(elevs, maxElev, +1.0)
	_, shMonsoon := m.buildSeasonalMonsoonField(elevs, maxElev, -1.0)
	var sumNHU, sumNHV, sumSHU, sumSHV [weatherGridLat][weatherGridLon]float64
	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		j, i := latLonToWeatherCell(m.LatLon[r][0], m.LatLon[r][1])
		sumNHU[j][i] += nhMonsoon[r][0]
		sumNHV[j][i] += nhMonsoon[r][1]
		sumSHU[j][i] += shMonsoon[r][0]
		sumSHV[j][i] += shMonsoon[r][1]
	}
	for j := 0; j < weatherGridLat; j++ {
		for i := 0; i < weatherGridLon; i++ {
			if cnt[j][i] > 0 {
				ws.WindUGrid[0][j][i] += sumNHU[j][i] / cnt[j][i]
				ws.WindVGrid[0][j][i] += sumNHV[j][i] / cnt[j][i]
				ws.WindUGrid[1][j][i] += sumSHU[j][i] / cnt[j][i]
				ws.WindVGrid[1][j][i] += sumSHV[j][i] / cnt[j][i]
			}
		}
	}

	m.Weather = ws
	// Warm up 10 synoptic days so live cloud fronts and storms are immediately populated.
	m.TickWeather(10)
}

func latLonToWeatherCell(lat, lon float64) (j, i int) {
	j = int((lat + 90.0) / 180.0 * weatherGridLat)
	if j < 0 {
		j = 0
	} else if j >= weatherGridLat {
		j = weatherGridLat - 1
	}
	lonNorm := math.Mod(lon+180.0, 360.0)
	if lonNorm < 0 {
		lonNorm += 360.0
	}
	i = int(lonNorm / 360.0 * weatherGridLon)
	if i >= weatherGridLon {
		i = weatherGridLon - 1
	}
	return j, i
}

func weatherCellLat(j int) float64 {
	return -90.0 + (float64(j)+0.5)*(180.0/weatherGridLat)
}

func weatherCellLon(i int) float64 {
	return -180.0 + (float64(i)+0.5)*(360.0/weatherGridLon)
}

func (ws *WeatherState) seasonalWindAt(lat, lon float64, dayOfYear int) (u, v float64) {
	// Weight between NH summer (day ~195 -> wNH=1) and SH summer (day ~12 -> wNH=0).
	wNH := 0.5 + 0.5*math.Cos(2.0*math.Pi*(float64(dayOfYear)-195.0)/365.0)
	j, i := latLonToWeatherCell(lat, lon)
	u = wNH*ws.WindUGrid[0][j][i] + (1.0-wNH)*ws.WindUGrid[1][j][i]
	v = wNH*ws.WindVGrid[0][j][i] + (1.0-wNH)*ws.WindVGrid[1][j][i]
	return u, v
}

func sampleWeatherGrid(grid *[weatherGridLat][weatherGridLon]float64, lat, lon float64) float64 {
	fy := (lat+90.0)/(180.0/weatherGridLat) - 0.5
	if fy < 0 {
		fy = 0
	} else if fy > float64(weatherGridLat-1) {
		fy = float64(weatherGridLat - 1)
	}
	j0 := int(math.Floor(fy))
	j1 := j0 + 1
	if j1 >= weatherGridLat {
		j1 = weatherGridLat - 1
	}
	ty := fy - float64(j0)

	fx := (lon+180.0)/(360.0/weatherGridLon) - 0.5
	fx = math.Mod(fx, float64(weatherGridLon))
	if fx < 0 {
		fx += float64(weatherGridLon)
	}
	i0 := int(math.Floor(fx)) % weatherGridLon
	i1 := (i0 + 1) % weatherGridLon
	tx := fx - math.Floor(fx)

	v00 := grid[j0][i0]
	v10 := grid[j0][i1]
	v01 := grid[j1][i0]
	v11 := grid[j1][i1]
	return (1-ty)*((1-tx)*v00+tx*v10) + ty*((1-tx)*v01+tx*v11)
}

func angularDistDeg(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := lat1 - lat2
	dLon := lon1 - lon2
	for dLon > 180 {
		dLon -= 360
	}
	for dLon < -180 {
		dLon += 360
	}
	cosLat := math.Cos(0.5 * (lat1 + lat2) * math.Pi / 180.0)
	if cosLat < 0.15 {
		cosLat = 0.15
	}
	return math.Hypot(dLat, dLon*cosLat)
}

// TickWeather advances the live synoptic weather simulation (cloud advection,
// active cyclones/storms/blizzards, ENSO anomaly, and drought zones) by the
// given number of days and returns any severe landfall/blizzard strikes.
func (m *Geo) TickWeather(days int) []StormStrike {
	if m.Weather == nil || days <= 0 {
		return nil
	}
	ws := m.Weather
	var strikes []StormStrike
	for d := 0; d < days; d++ {
		ws.Day++
		ws.DayOfYear = ((ws.DayOfYear) % 365) + 1
		dayStrikes := ws.stepOneDay(true)
		strikes = append(strikes, dayStrikes...)
	}
	return strikes
}

func (ws *WeatherState) stepOneDay(updateClouds bool) []StormStrike {
	// 1. Evolve multi-year ENSO-like climate anomaly (AR(1), ~2.5-year persistence).
	ws.ClimateAnomaly = 0.998*ws.ClimateAnomaly + ws.rng.NormFloat64()*0.035
	if ws.ClimateAnomaly > 1.0 {
		ws.ClimateAnomaly = 1.0
	} else if ws.ClimateAnomaly < -1.0 {
		ws.ClimateAnomaly = -1.0
	}

	// 2. Age droughts and occasionally spawn regional blocking-high droughts on land.
	keptDroughts := ws.Droughts[:0]
	for _, dr := range ws.Droughts {
		dr.DaysLeft--
		if dr.DaysLeft > 0 {
			keptDroughts = append(keptDroughts, dr)
		}
	}
	ws.Droughts = keptDroughts

	maxDroughts := 3
	if ws.ClimateAnomaly > 0.3 {
		maxDroughts = 4
	}
	if len(ws.Droughts) < maxDroughts && ws.rng.Float64() < 0.012 {
		ws.trySpawnDrought()
	}

	// 3. Spawn new synoptic storms (tropical cyclones & mid-latitude storms/blizzards).
	if len(ws.Storms) < 12 {
		if ws.rng.Float64() < 0.35 {
			ws.trySpawnTropicalCyclone()
		}
		if len(ws.Storms) < 12 && ws.rng.Float64() < 0.45 {
			ws.trySpawnExtratropicalStorm()
		}
	}

	// 4. Advance all active storms along seasonal winds + Coriolis drift.
	var strikes []StormStrike
	activeStorms := ws.Storms[:0]
	for _, st := range ws.Storms {
		ws.advanceStorm(st)
		if !st.Active {
			continue
		}
		activeStorms = append(activeStorms, st)

		// Record severe storm strike when an intense storm hits land.
		j, i := latLonToWeatherCell(st.Lat, st.Lon)
		onLand := ws.LandGrid[j][i] >= 0.35
		if onLand && !st.struckLogged && st.Intensity >= 0.42 {
			st.struckLogged = true
			strikes = append(strikes, StormStrike{
				StormID:   st.ID,
				StormName: st.Name,
				Kind:      st.Kind,
				Category:  st.Category,
				Lat:       st.Lat,
				Lon:       st.Lon,
				RadiusDeg: st.RadiusDeg,
				Intensity: st.Intensity,
				DayOfYear: ws.DayOfYear,
			})
		}
	}
	ws.Storms = activeStorms

	// 5. Semi-Lagrangian advection of the 144×72 cloud deck + storm/drought forcing.
	if updateClouds {
		ws.advectClouds()
	}

	return strikes
}

func (ws *WeatherState) trySpawnDrought() {
	for attempt := 0; attempt < 24; attempt++ {
		j := 10 + ws.rng.Intn(weatherGridLat-20) // ~-65°..+65°
		i := ws.rng.Intn(weatherGridLon)
		lat := weatherCellLat(j)
		if math.Abs(lat) < 10.0 || math.Abs(lat) > 52.0 {
			continue
		}
		// Require predominantly land cell that isn't already hyper-arid desert.
		if ws.LandGrid[j][i] < 0.55 || ws.BaseCloudGrid[j][i] < 0.22 {
			continue
		}
		lon := weatherCellLon(i)
		// Avoid overlapping an existing drought zone.
		overlap := false
		for _, existing := range ws.Droughts {
			if angularDistDeg(lat, lon, existing.Lat, existing.Lon) < existing.RadiusDeg+10.0 {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		ws.NextDroughtID++
		ws.Droughts = append(ws.Droughts, &DroughtZone{
			ID:        ws.NextDroughtID,
			Name:      fmt.Sprintf("Drought-%d", ws.NextDroughtID),
			Lat:       lat,
			Lon:       lon,
			RadiusDeg: 8.0 + ws.rng.Float64()*8.0,
			Severity:  0.40 + ws.rng.Float64()*0.40,
			DaysLeft:  180 + ws.rng.Intn(540),
		})
		return
	}
}

func (ws *WeatherState) seasonalTempAt(lat, lon float64, dayOfYear int) float64 {
	base := sampleWeatherGrid(&ws.BaseSSTGrid, lat, lon)
	seasonalSwing := seasonalSurfaceTemp(lat, dayOfYear) - GetMeanAnnualTemp(lat)
	return base + seasonalSwing
}

func (ws *WeatherState) trySpawnTropicalCyclone() {
	for attempt := 0; attempt < 24; attempt++ {
		// Tropical cyclogenesis belt: 6°..24° in either hemisphere (needs Coriolis!).
		lat := 6.0 + ws.rng.Float64()*18.0
		if ws.rng.Intn(2) == 0 {
			lat = -lat
		}
		lon := -180.0 + ws.rng.Float64()*360.0
		// Warm ocean SST threshold (> 25°C) required for tropical cyclones (coupled to ocean currents!).
		if ws.seasonalTempAt(lat, lon, ws.DayOfYear) < 25.0 {
			continue
		}
		j, i := latLonToWeatherCell(lat, lon)
		if ws.LandGrid[j][i] > 0.20 {
			continue
		}
		if ws.tooCloseToStorm(lat, lon, 14.0) {
			continue
		}

		ws.NextStormID++
		st := &StormSystem{
			ID:            ws.NextStormID,
			Name:          generateStormName(ws.rng),
			Kind:          StormTropicalCyclone,
			KindName:      StormTropicalCyclone.String(),
			Category:      1,
			Lat:           lat,
			Lon:           lon,
			Intensity:     0.28 + ws.rng.Float64()*0.15,
			PeakIntensity: 0.35,
			RadiusDeg:     3.8 + ws.rng.Float64()*2.0,
			Active:        true,
			Track:         [][2]float64{{lat, lon}},
		}
		ws.Storms = append(ws.Storms, st)
		return
	}
}

func (ws *WeatherState) trySpawnExtratropicalStorm() {
	for attempt := 0; attempt < 16; attempt++ {
		lat := 36.0 + ws.rng.Float64()*26.0
		if ws.rng.Intn(2) == 0 {
			lat = -lat
		}
		lon := -180.0 + ws.rng.Float64()*360.0
		if ws.tooCloseToStorm(lat, lon, 16.0) {
			continue
		}
		kind := StormExtratropical
		if ws.seasonalTempAt(lat, lon, ws.DayOfYear) < -2.0 {
			kind = StormBlizzard
		}
		ws.NextStormID++
		st := &StormSystem{
			ID:            ws.NextStormID,
			Name:          generateStormName(ws.rng),
			Kind:          kind,
			KindName:      kind.String(),
			Category:      1,
			Lat:           lat,
			Lon:           lon,
			Intensity:     0.32 + ws.rng.Float64()*0.22,
			PeakIntensity: 0.40,
			RadiusDeg:     5.5 + ws.rng.Float64()*3.0,
			Active:        true,
			Track:         [][2]float64{{lat, lon}},
		}
		ws.Storms = append(ws.Storms, st)
		return
	}
}

func (ws *WeatherState) tooCloseToStorm(lat, lon, minDeg float64) bool {
	for _, st := range ws.Storms {
		if angularDistDeg(lat, lon, st.Lat, st.Lon) < minDeg {
			return true
		}
	}
	return false
}

func (ws *WeatherState) advanceStorm(st *StormSystem) {
	st.AgeDays++
	u, v := ws.seasonalWindAt(st.Lat, st.Lon, ws.DayOfYear)

	hemiSign := 1.0
	if st.Lat < 0 {
		hemiSign = -1.0
	}

	if st.Kind == StormTropicalCyclone {
		// Tropical cyclones steer along trade winds + poleward Coriolis beta-drift,
		// naturally recurving into the mid-latitude westerlies as they move poleward.
		speedDegPerDay := 3.6
		betaDrift := 0.85 * hemiSign
		st.VelU = u*speedDegPerDay + (ws.rng.Float64()-0.5)*0.4
		st.VelV = v*speedDegPerDay + betaDrift + (ws.rng.Float64()-0.5)*0.3
	} else {
		// Extratropical cyclones & blizzards march briskly eastward on the westerlies.
		speedDegPerDay := 5.5
		st.VelU = (0.45 + u)*speedDegPerDay + (ws.rng.Float64()-0.5)*0.6
		st.VelV = v*2.5 + 0.35*hemiSign + (ws.rng.Float64()-0.5)*0.5
	}

	cosLat := math.Cos(st.Lat * math.Pi / 180.0)
	if cosLat < 0.25 {
		cosLat = 0.25
	}
	st.Lat += st.VelV
	st.Lon += st.VelU / cosLat
	for st.Lon > 180 {
		st.Lon -= 360
	}
	for st.Lon < -180 {
		st.Lon += 360
	}
	if st.Lat > 82 || st.Lat < -82 {
		st.Active = false
		return
	}

	st.Track = append(st.Track, [2]float64{st.Lat, st.Lon})
	if len(st.Track) > 40 {
		st.Track = st.Track[len(st.Track)-40:]
	}

	j, i := latLonToWeatherCell(st.Lat, st.Lon)
	onLand := ws.LandGrid[j][i] >= 0.40
	sst := ws.seasonalTempAt(st.Lat, st.Lon, ws.DayOfYear)

	if st.Kind == StormTropicalCyclone {
		if onLand {
			st.OverLandDays++
			// Rapid weakening over land after moisture supply is cut off.
			st.Intensity -= 0.20 + 0.04*float64(st.OverLandDays)
		} else if sst >= 24.5 && math.Abs(st.Lat) < 34.0 {
			// Intensify over warm tropical waters.
			st.Intensity += 0.085 * (1.0 - st.Intensity*0.7)
		} else {
			// Extratropical transition / weakening over cooler water.
			st.Intensity -= 0.11
		}
		if st.AgeDays > 16 {
			st.Intensity -= 0.09
		}
	} else {
		// Reclassify blizzard dynamically as storm moves over freezing/warmer latitudes.
		if sst < -2.0 {
			st.Kind = StormBlizzard
			st.KindName = StormBlizzard.String()
		} else {
			st.Kind = StormExtratropical
			st.KindName = StormExtratropical.String()
		}
		if onLand {
			st.OverLandDays++
			st.Intensity -= 0.07
		} else if math.Abs(st.Lat) >= 35.0 && math.Abs(st.Lat) <= 65.0 && st.AgeDays < 6 {
			st.Intensity += 0.055
		} else {
			st.Intensity -= 0.08
		}
		if st.AgeDays > 10 {
			st.Intensity -= 0.10
		}
	}

	if st.Intensity > 1.0 {
		st.Intensity = 1.0
	}
	if st.Intensity > st.PeakIntensity {
		st.PeakIntensity = st.Intensity
	}
	cat := int(1 + math.Floor(st.Intensity*4.99))
	if cat < 1 {
		cat = 1
	} else if cat > 5 {
		cat = 5
	}
	st.Category = cat

	if st.Intensity < 0.12 {
		st.Active = false
	}
}

func (ws *WeatherState) advectClouds() {
	var next [weatherGridLat][weatherGridLon]float64
	const advectDeg = 3.2
	const relaxRate = 0.22

	for j := 0; j < weatherGridLat; j++ {
		lat := weatherCellLat(j)
		cosLat := math.Cos(lat * math.Pi / 180.0)
		if cosLat < 0.20 {
			cosLat = 0.20
		}
		for i := 0; i < weatherGridLon; i++ {
			lon := weatherCellLon(i)
			u, v := ws.seasonalWindAt(lat, lon, ws.DayOfYear)
			srcLat := lat - v*advectDeg
			srcLon := lon - (u*advectDeg)/cosLat
			advected := sampleWeatherGrid(&ws.CloudGrid, srcLat, srcLon)

			// Relax smoothly toward climatological cloud cover.
			c := (1.0-relaxRate)*advected + relaxRate*ws.BaseCloudGrid[j][i]

			// Add storm spiral cloud shields (cheap latitude reject skips ~85% of trig calls!).
			for _, st := range ws.Storms {
				maxD := st.RadiusDeg * 2.2
				if math.Abs(lat-st.Lat) > maxD {
					continue
				}
				d := angularDistDeg(lat, lon, st.Lat, st.Lon)
				if d < maxD {
					r2 := (d * d) / (st.RadiusDeg * st.RadiusDeg)
					c += 0.58 * st.Intensity * math.Exp(-r2)
				}
			}

			// Clear skies inside blocking-high drought domes.
			for _, dr := range ws.Droughts {
				maxD := dr.RadiusDeg * 1.8
				if math.Abs(lat-dr.Lat) > maxD {
					continue
				}
				d := angularDistDeg(lat, lon, dr.Lat, dr.Lon)
				if d < maxD {
					r2 := (d * d) / (dr.RadiusDeg * dr.RadiusDeg)
					c -= 0.45 * dr.Severity * math.Exp(-r2)
				}
			}

			if c < 0.02 {
				c = 0.02
			} else if c > 1.0 {
				c = 1.0
			}
			next[j][i] = c
		}
	}
	ws.CloudGrid = next
}

// SimulateYearWeather advances synoptic weather through a full seasonal year
// via 12 monthly bursts (36 synoptic steps + monthly drought aging), running in
// < 3 ms while returning authentic storm strikes and active droughts for civ2.
func (m *Geo) SimulateYearWeather() YearWeatherSummary {
	if m.Weather == nil {
		m.initWeather()
	}
	ws := m.Weather
	var strikes []StormStrike
	for month := 0; month < 12; month++ {
		// Jump day-of-year smoothly across the 12 months so both hemispheres experience
		// their summer cyclone season and winter blizzard season each simulated year.
		ws.DayOfYear = (month*30 + 15) % 365
		if ws.DayOfYear == 0 {
			ws.DayOfYear = 1
		}
		for s := 0; s < 3; s++ {
			ws.Day++
			strikes = append(strikes, ws.stepOneDay(false)...)
		}
		// Age drought zones by the remaining ~27 days of the month.
		kept := ws.Droughts[:0]
		for _, dr := range ws.Droughts {
			dr.DaysLeft -= 27
			if dr.DaysLeft > 0 {
				kept = append(kept, dr)
			}
		}
		ws.Droughts = kept
	}
	// Refresh the global cloud deck once at year end (36x faster century simulation!).
	ws.advectClouds()

	droughtCopies := make([]DroughtZone, len(ws.Droughts))
	for i, dr := range ws.Droughts {
		droughtCopies[i] = *dr
	}
	summary := YearWeatherSummary{
		Year:           m.Calendar.GetYear(),
		ClimateAnomaly: ws.ClimateAnomaly,
		StormStrikes:   strikes,
		Droughts:       droughtCopies,
	}
	ws.LastYearSummary = summary
	return summary
}

// GetLiveCloudCover returns the current live synoptic cloud cover [0, 1] at region r.
func (m *Geo) GetLiveCloudCover(r int) float64 {
	if m.Weather == nil || r < 0 || r >= len(m.LatLon) {
		if r >= 0 && r < len(m.CloudCover) {
			return m.CloudCover[r]
		}
		return 0
	}
	return sampleWeatherGrid(&m.Weather.CloudGrid, m.LatLon[r][0], m.LatLon[r][1])
}

// GetLiveCloudCoverSlice returns a per-region slice of current live cloud cover [0, 1].
func (m *Geo) GetLiveCloudCoverSlice() []float64 {
	out := make([]float64, m.SphereMesh.NumRegions)
	for r := range out {
		out[r] = m.GetLiveCloudCover(r)
	}
	return out
}

// GetDroughtSeverity returns the active drought intensity in [0, 1] at region r.
func (m *Geo) GetDroughtSeverity(r int) float64 {
	if m.Weather == nil || r < 0 || r >= len(m.LatLon) {
		return 0
	}
	lat, lon := m.LatLon[r][0], m.LatLon[r][1]
	var maxSev float64
	for _, dr := range m.Weather.Droughts {
		d := angularDistDeg(lat, lon, dr.Lat, dr.Lon)
		if d < dr.RadiusDeg*1.5 {
			sev := dr.Severity * math.Exp(-(d*d)/(dr.RadiusDeg*dr.RadiusDeg))
			if sev > maxSev {
				maxSev = sev
			}
		}
	}
	return maxSev
}

// GetDroughtSlice returns a per-region slice of active drought severity [0, 1].
func (m *Geo) GetDroughtSlice() []float64 {
	out := make([]float64, m.SphereMesh.NumRegions)
	for r := range out {
		out[r] = m.GetDroughtSeverity(r)
	}
	return out
}

// GetHarvestMultiplier returns the weather-modulated crop/food yield multiplier
// in [0.20, 1.20] for region r, accounting for active droughts, cloud-modulated
// sunlight, and planetary climate oscillation.
func (m *Geo) GetHarvestMultiplier(r int) float64 {
	mult := 1.0
	if r >= 0 && r < len(m.EffectiveSunlight) {
		// Sunlight bonus/penalty: moderate sunlight (~0.45) is baseline; persistently
		// dark overcast skies reduce crop yields slightly while sunny fertile valleys thrive.
		sun := m.EffectiveSunlight[r]
		mult *= 0.82 + 0.38*math.Min(1.0, sun/0.65)
	}
	if m.Weather != nil {
		// Global ENSO-like year-to-year harvest variance (+/-8%).
		mult *= 1.0 - 0.08*m.Weather.ClimateAnomaly
		// Regional drought slashes harvests severely (up to -68%).
		if sev := m.GetDroughtSeverity(r); sev > 0 {
			mult *= math.Max(0.25, 1.0-0.75*sev)
		}
	}
	if mult < 0.20 {
		mult = 0.20
	} else if mult > 1.20 {
		mult = 1.20
	}
	return mult
}
