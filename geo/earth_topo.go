package geo

import "math"

// earthPoly defines a closed polygon in (lat, lon) degrees.
type earthPoly [][2]float64

// earthRidge defines a mountain chain polyline with peak normalized elevation
// (where 1.0 corresponds to ~8000 m) and half-width in degrees.
type earthRidge struct {
	pts    [][2]float64
	height float64
	width  float64
}

// earthPlateau defines an elliptical highland/ice-sheet plateau.
type earthPlateau struct {
	lat, lon     float64
	radLat, radL float64
	height       float64
}

// BuildEarthElevation returns a per-region elevation field approximating Earth's
// real continents, inland seas, major islands, mountain chains, and ice domes,
// normalized to [-0.5, 1.0] (0 = sea level, 1.0 ≈ 8000 m).
func BuildEarthElevation(latLon [][2]float64) []float64 {
	elevs := make([]float64, len(latLon))
	for r, ll := range latLon {
		elevs[r] = EarthElevation(ll[0], ll[1])
	}
	return elevs
}

// EarthElevation evaluates a simplified yet geographically faithful topographic
// elevation model of Earth at (lat, lon) in degrees.
func EarthElevation(lat, lon float64) float64 {
	// Normalize longitude to [-180, 180].
	for lon > 180 {
		lon -= 360
	}
	for lon < -180 {
		lon += 360
	}

	// Determine land vs ocean from continent/island polygons minus inland seas.
	isLand := false
	for _, p := range earthLandPolys {
		if pointInPoly(lat, lon, p) {
			isLand = true
			break
		}
	}
	if isLand {
		for _, s := range earthSeaCutouts {
			if pointInPoly(lat, lon, s) {
				isLand = false
				break
			}
		}
	}
	// Antarctica cap south of ~70°S (with Ross/Weddell indentations handled via lon modulation).
	if !isLand {
		antEdge := -70.0 + 3.5*math.Sin((lon-20)*math.Pi/180.0) - 3.0*math.Cos((lon+150)*math.Pi/180.0)
		// Antarctic Peninsula reaching toward 63°S around 59°W.
		if lon > -68 && lon < -55 && lat < -63.0-0.6*math.Abs(lon+60) {
			isLand = true
		} else if lat < antEdge {
			isLand = true
		}
	}

	if !isLand {
		// Smooth curved bathymetry: abyssal plains, spreading mid-ocean ridges, and curved subduction trenches
		// (using polyline Gaussian falloff in both lat & lon so there are zero hard rectangular edges!).
		depth := -0.54 - 0.08*math.Sin(lat*0.09+0.5)*math.Cos(lon*0.07)
		for _, feat := range earthOceanFeatures {
			d := distToPolylineDeg(lat, lon, feat.pts)
			if d < feat.width*2.8 {
				depth += feat.height * math.Exp(-(d*d)/(feat.width*feat.width))
			}
		}
		if depth > -0.08 {
			depth = -0.08
		}
		if depth < -0.95 {
			depth = -0.95
		}
		return depth
	}

	// Base continental lowland elevation (~200-400 m -> 0.04..0.06), gently varied.
	elev := 0.045 + 0.015*math.Sin(lat*0.17)*math.Cos(lon*0.13)

	// Add major mountain chains (Andes, Himalayas, Rockies, Alps, East Africa, etc.).
	for _, rd := range earthMountainRidges {
		d := distToPolylineDeg(lat, lon, rd.pts)
		if d < rd.width*2.5 {
			h := rd.height * math.Exp(-(d*d)/(rd.width*rd.width))
			if elev+h > elev {
				elev = math.Max(elev, 0.05+h)
			}
		}
	}

	// Add major plateaus & ice domes (Tibet, Greenland, Antarctica, Iran, Mexico, East Africa).
	for _, pl := range earthPlateaus {
		dLat := (lat - pl.lat) / pl.radLat
		dLon := (lon - pl.lon) / pl.radL
		r2 := dLat*dLat + dLon*dLon
		if r2 < 2.5 {
			h := pl.height * math.Exp(-r2*r2)
			if 0.05+h > elev {
				elev = 0.05 + h
			}
		}
	}

	// Polar ice sheet domes (Antarctica ~2500-3500m, Greenland ~2500m).
	if lat < -71 {
		ice := 0.34 * math.Min(1.0, (-lat-70.0)/10.0)
		if ice > elev {
			elev = ice
		}
	}

	if elev > 1.0 {
		elev = 1.0
	}
	return elev
}

func pointInPoly(lat, lon float64, poly earthPoly) bool {
	inside := false
	n := len(poly)
	j := n - 1
	for i := 0; i < n; i++ {
		yi, xi := poly[i][0], poly[i][1]
		yj, xj := poly[j][0], poly[j][1]
		if ((yi > lat) != (yj > lat)) && (lon < (xj-xi)*(lat-yi)/(yj-yi+1e-12)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

func distToPolylineDeg(lat, lon float64, pts [][2]float64) float64 {
	cosLat := math.Cos(lat * math.Pi / 180.0)
	if cosLat < 0.15 {
		cosLat = 0.15
	}
	minD := math.Inf(1)
	for i := 0; i+1 < len(pts); i++ {
		aLat, aLon := pts[i][0], pts[i][1]
		bLat, bLon := pts[i+1][0], pts[i+1][1]
		dLat := bLat - aLat
		dLon := (bLon - aLon) * cosLat
		pLat := lat - aLat
		pLon := (lon - aLon) * cosLat
		segLen2 := dLat*dLat + dLon*dLon
		var t float64
		if segLen2 > 0 {
			t = (pLat*dLat + pLon*dLon) / segLen2
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		cLat := pLat - t*dLat
		cLon := pLon - t*dLon
		d := math.Hypot(cLat, cLon)
		if d < minD {
			minD = d
		}
	}
	return minD
}

var earthLandPolys = []earthPoly{
	// North America (including Alaska, Canada, US, Mexico, Central America)
	{
		{70, -162}, {71, -156}, {69, -135}, {70, -120}, {68, -95},
		{63, -92}, {55, -82}, {52, -78}, {60, -77}, {62, -73},
		{58, -64}, {52, -55}, {46, -60}, {44, -66}, {41, -70},
		{35, -75}, {25, -80}, {25, -82}, {30, -84}, {29, -90},
		{26, -97}, {20, -96}, {21, -87}, {18, -88}, {15, -84},
		{10, -83}, {8, -77}, {7, -79}, {9, -84}, {14, -92},
		{18, -104}, {23, -106}, {30, -113}, {32, -117}, {38, -123},
		{48, -125}, {55, -132}, {60, -140}, {60, -150}, {55, -162},
		{60, -166}, {65, -166}, {68, -165},
	},
	// Canadian Arctic Archipelago (Baffin, Victoria, Ellesmere)
	{{72, -85}, {73, -76}, {68, -64}, {63, -65}, {64, -76}, {69, -82}},
	{{73, -118}, {73, -102}, {69, -102}, {69, -118}},
	{{82, -82}, {82, -62}, {76, -72}, {76, -86}},
	// Greenland
	{
		{83, -35}, {81, -14}, {74, -18}, {68, -28}, {60, -44},
		{64, -52}, {72, -56}, {77, -70}, {81, -60},
	},
	// Cuba & Hispaniola
	{{23, -84}, {22, -75}, {20, -75}, {21, -83}},
	{{20, -74}, {19, -68}, {18, -69}, {18, -74}},
	// South America
	{
		{11, -75}, {11, -68}, {10, -61}, {6, -52}, {1, -50},
		{-2, -44}, {-6, -35}, {-13, -38}, {-22, -41}, {-28, -49},
		{-35, -54}, {-41, -63}, {-48, -66}, {-54, -68}, {-55, -72},
		{-46, -75}, {-38, -74}, {-28, -71}, {-18, -71}, {-12, -77},
		{-5, -81}, {1, -80}, {7, -78},
	},
	// Africa
	{
		{36, -6}, {37, 10}, {33, 12}, {31, 20}, {32, 32},
		{28, 34}, {22, 37}, {15, 40}, {12, 44}, {11, 51},
		{2, 45}, {-5, 40}, {-15, 40}, {-26, 33}, {-34, 25},
		{-34, 18}, {-26, 15}, {-17, 12}, {-6, 12}, {4, 9},
		{5, 2}, {5, -7}, {10, -15}, {15, -17}, {21, -17},
		{28, -13}, {33, -9},
	},
	// Madagascar
	{{-12, 49}, {-16, 50}, {-25, 47}, {-25, 44}, {-16, 44}},
	// Eurasia (Europe + Arabia + Asia main landmass)
	{
		// Iberia & Western Europe
		{36, -9}, {43, -9}, {44, -2}, {48, -5}, {51, 2},
		{54, 9}, {57, 10}, {55, 13}, {59, 10}, {63, 5},
		{69, 16}, {71, 28}, {68, 40}, {69, 55}, {73, 72},
		{77, 104}, {73, 125}, {71, 150}, {69, 178}, {65, 179},
		{60, 165}, {52, 156}, {58, 150}, {59, 141}, {52, 140},
		{43, 135}, {39, 128}, {35, 129}, {35, 126}, {39, 124},
		{40, 118}, {35, 120}, {31, 122}, {23, 117}, {21, 109},
		{16, 108}, {10, 107}, {10, 104}, {13, 100}, {2, 104},
		{1, 103}, {8, 98}, {16, 97}, {22, 91}, {20, 86},
		{14, 80}, {8, 77}, {15, 74}, {22, 70}, {25, 67},
		{25, 57}, {27, 56}, {30, 49}, {26, 50}, {24, 55},
		{22, 59}, {13, 45}, {13, 43}, {20, 40}, {28, 35},
		{31, 35}, {36, 36}, {36, 27}, {40, 26}, {38, 22},
		{41, 19}, {45, 14}, {44, 12}, {40, 18}, {38, 15},
		{43, 10}, {43, 4}, {39, 0}, {36, -5},
	},
	// British Isles & Ireland & Iceland
	{{58, -5}, {58, -2}, {51, 1}, {50, -5}, {54, -5}},
	{{55, -10}, {55, -6}, {51, -6}, {51, -10}},
	{{66, -24}, {66, -14}, {63, -14}, {63, -24}},
	// Sri Lanka & Taiwan
	{{9.5, 80}, {9.5, 81.5}, {6, 81.5}, {6, 80}},
	{{25, 121}, {25, 122}, {22, 121.5}, {22, 120}},
	// Japan (Kyushu, Honshu, Hokkaido)
	{{31, 130}, {34, 132}, {35, 140}, {41, 141}, {45, 145}, {44, 141}, {37, 137}, {34, 130}},
	// Sumatra, Java, Borneo, Sulawesi, Philippines, New Guinea
	{{5.5, 95}, {4, 99}, {-6, 106}, {-6, 104}, {2, 97}},
	{{-6, 105}, {-7, 114}, {-8.5, 114}, {-8, 106}},
	{{7, 117}, {4, 118}, {-3, 116}, {-3, 110}, {2, 109}},
	{{1, 125}, {-5, 123}, {-5, 119}, {1, 120}},
	{{18, 120}, {18, 123}, {7, 126}, {6, 122}, {13, 120}},
	{{-1, 131}, {-3, 141}, {-10, 150}, {-9, 143}, {-6, 138}, {-4, 132}},
	// Australia & Tasmania
	{
		{-12, 131}, {-12, 137}, {-16, 138}, {-12, 142}, {-19, 147},
		{-26, 153}, {-35, 151}, {-38, 146}, {-38, 140}, {-34, 135},
		{-32, 126}, {-35, 118}, {-34, 115}, {-22, 114}, {-18, 122},
		{-14, 126},
	},
	{{-41, 145}, {-41, 148}, {-43.5, 147}, {-43.5, 145}},
	// New Zealand (North & South Islands)
	{{-35, 173}, {-38, 178}, {-41.5, 175}, {-39, 174}},
	{{-41, 173}, {-46, 169}, {-46.5, 167}, {-42, 171}},
}

// Inland seas and large bays subtracted from continental polygons.
var earthSeaCutouts = []earthPoly{
	// Mediterranean Sea (western & eastern basins)
	{{43, 3}, {44, 9}, {41, 12}, {38, 12}, {37, 16}, {38, 22}, {36, 27}, {36, 35}, {32, 34}, {31, 20}, {34, 11}, {37, 10}, {36, -5}, {39, 0}},
	// Black Sea
	{{46.5, 31}, {46, 38}, {42, 41.5}, {41, 36}, {41.5, 28}, {45, 29}},
	// Caspian Sea
	{{47, 48}, {47, 53}, {37, 54}, {37, 49}},
	// Baltic Sea
	{{65, 21}, {65, 25}, {60, 28}, {55, 21}, {54, 14}, {59, 18}},
	// Hudson Bay
	{{63, -91}, {63, -78}, {52, -79}, {55, -88}, {60, -94}},
	// Gulf of California
	{{31.5, -114.5}, {23.5, -107.5}, {23, -109.5}, {31, -115}},
	// Red Sea (ensures clean separation between Africa and Arabia)
	{{29.5, 32.5}, {28, 35}, {13, 43.2}, {12.5, 42.5}, {27.5, 33.8}},
	// Persian Gulf
	{{30, 48}, {27, 56}, {24.5, 54.5}, {26.5, 50}, {29.5, 48}},
}

var earthMountainRidges = []earthRidge{
	// Himalayas & Karakoram & Hindu Kush
	{pts: [][2]float64{{36, 70}, {35, 75}, {31, 80}, {28.5, 86}, {28.5, 92}, {29, 97}, {26, 99}}, height: 0.92, width: 1.9},
	// Kunlun & Tian Shan & Altai
	{pts: [][2]float64{{37, 75}, {36, 85}, {36, 95}, {35, 103}}, height: 0.58, width: 2.5},
	{pts: [][2]float64{{41, 72}, {43, 82}, {43, 92}}, height: 0.50, width: 2.2},
	{pts: [][2]float64{{49, 85}, {46, 95}, {44, 105}}, height: 0.36, width: 2.2},
	// Andes (continuous west-coast cordillera)
	{pts: [][2]float64{{10, -75}, {5, -76}, {-2, -78}, {-10, -77}, {-18, -69}, {-26, -68}, {-34, -70}, {-42, -72}, {-52, -73}}, height: 0.65, width: 1.8},
	// Rockies & Coast Mountains & Sierra Madre Occidental
	{pts: [][2]float64{{63, -150}, {60, -135}, {53, -120}, {46, -114}, {40, -107}, {34, -108}, {26, -107}, {19, -99}}, height: 0.44, width: 3.0},
	// Sierra Nevada & Cascades
	{pts: [][2]float64{{49, -121.5}, {42, -121.5}, {36, -118}}, height: 0.34, width: 1.1},
	// Alps, Pyrenees, Carpathians, Caucasus, Zagros
	{pts: [][2]float64{{43, -2}, {43, 2}}, height: 0.28, width: 1.5},
	{pts: [][2]float64{{45, 6}, {47, 11}, {46, 15}}, height: 0.44, width: 1.8},
	{pts: [][2]float64{{44, 39}, {42, 46}}, height: 0.46, width: 1.8},
	{pts: [][2]float64{{39, 32}, {38, 42}, {33, 47}, {28, 55}}, height: 0.38, width: 2.8},
	// Atlas Mountains (NW Africa)
	{pts: [][2]float64{{31, -8}, {35, 2}, {36, 9}}, height: 0.32, width: 1.8},
	// East African Rift & Ethiopian Highlands & Drakensberg
	{pts: [][2]float64{{14, 39}, {8, 39}, {0, 36}, {-8, 34}, {-18, 33}}, height: 0.34, width: 3.0},
	{pts: [][2]float64{{-26, 30}, {-31, 28}, {-33, 22}}, height: 0.26, width: 2.0},
	// Urals, Scandinavian Mountains, Appalachians
	{pts: [][2]float64{{67, 65}, {60, 60}, {52, 59}}, height: 0.20, width: 2.0},
	{pts: [][2]float64{{69, 18}, {62, 8}}, height: 0.24, width: 1.8},
	{pts: [][2]float64{{45, -70}, {38, -79}, {34, -84}}, height: 0.20, width: 2.2},
	// Western Ghats, Great Dividing Range, New Guinea Highlands, NZ Southern Alps
	{pts: [][2]float64{{20, 73.5}, {10, 77}}, height: 0.22, width: 1.4},
	{pts: [][2]float64{{-18, 145}, {-28, 152}, {-37, 148}}, height: 0.22, width: 2.0},
	{pts: [][2]float64{{-4, 136}, {-6, 144}, {-9, 148}}, height: 0.38, width: 1.8},
	{pts: [][2]float64{{-42, 171.5}, {-45.5, 168}}, height: 0.34, width: 1.2},
	// Brazilian Highlands & Verkhoyansk/Stanovoy (East Siberia)
	{pts: [][2]float64{{-12, -43}, {-22, -45}}, height: 0.18, width: 3.0},
	{pts: [][2]float64{{68, 132}, {62, 138}, {56, 132}}, height: 0.26, width: 2.5},
}

var earthPlateaus = []earthPlateau{
	// Tibetan Plateau (~4500-5000 m)
	{lat: 33.5, lon: 88.0, radLat: 4.5, radL: 11.0, height: 0.58},
	// Greenland Ice Sheet (~2500-3000 m)
	{lat: 72.5, lon: -41.0, radLat: 8.5, radL: 12.0, height: 0.34},
	// Iranian Plateau
	{lat: 33.0, lon: 54.0, radLat: 4.0, radL: 7.0, height: 0.22},
	// Ethiopian Highlands
	{lat: 9.5, lon: 39.0, radLat: 4.0, radL: 4.5, height: 0.30},
	// Southern African Plateau (Highveld)
	{lat: -22.0, lon: 24.0, radLat: 7.0, radL: 7.0, height: 0.16},
	// US Western Intermountain / Colorado Plateau
	{lat: 38.0, lon: -112.0, radLat: 5.5, radL: 6.5, height: 0.24},
	// Altiplano (Central Andes)
	{lat: -18.5, lon: -68.5, radLat: 4.0, radL: 2.5, height: 0.50},
}

// Smooth curved ocean-floor bathymetry polylines (positive height = shallower ridge, negative = deep trench).
var earthOceanFeatures = []earthRidge{
	// Mid-Atlantic Ridge (Iceland -> Azores -> South Atlantic)
	{pts: [][2]float64{{64, -22}, {52, -32}, {38, -32}, {22, -45}, {8, -38}, {-4, -14}, {-22, -14}, {-40, -16}, {-54, -4}}, height: 0.25, width: 5.5},
	// East Pacific Rise
	{pts: [][2]float64{{18, -106}, {4, -104}, {-14, -112}, {-34, -110}, {-52, -118}}, height: 0.22, width: 6.0},
	// Central & Southwest Indian Ridges
	{pts: [][2]float64{{8, 58}, {-8, 68}, {-25, 70}, {-42, 78}}, height: 0.20, width: 5.5},
	// Mariana & Japan-Kuril Trenches (smooth curved island-arc trench!)
	{pts: [][2]float64{{46, 154}, {36, 144}, {26, 143}, {18, 147}, {12, 143}}, height: -0.28, width: 2.6},
	// Peru-Chile Trench
	{pts: [][2]float64{{-5, -82}, {-16, -77}, {-28, -73}, {-40, -75}}, height: -0.24, width: 2.5},
	// Java / Sunda Trench
	{pts: [][2]float64{{4, 94}, {-6, 102}, {-11, 114}, {-11, 124}}, height: -0.22, width: 2.6},
}
