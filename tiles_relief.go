package genworldvoronoi

import (
	"image"
	"image/color"
	"math"

	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
)

const (
	reliefPad  = 14
	reliefSize = tileSize + reliefPad*2 // 284x284 padded grid for seamless coastline blur, normals & 6px cast shadows
)

// =============================================================================
// 1. SEAMLESS 3D SPHERICAL FAST NOISE & RIDGED MULTIFRACTAL MOUNTAINS
// =============================================================================

func hash3i(x, y, z, seed int32) uint32 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + uint32(z)*2147483647 + uint32(seed)*1274126177
	h = (h ^ (h >> 13)) * 1274126177
	return h ^ (h >> 16)
}

func grad3(h uint32, x, y, z float64) float64 {
	// 12 classic Perlin cube-edge gradient directions (zero-alloc, uniform).
	switch h & 15 {
	case 0:
		return x + y
	case 1:
		return -x + y
	case 2:
		return x - y
	case 3:
		return -x - y
	case 4:
		return x + z
	case 5:
		return -x + z
	case 6:
		return x - z
	case 7:
		return -x - z
	case 8:
		return y + z
	case 9:
		return -y + z
	case 10:
		return y - z
	case 11:
		return -y - z
	case 12:
		return x + y
	case 13:
		return -x + y
	case 14:
		return -y + z
	default:
		return -y - z
	}
}

func fadeQuintic(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func lerp64(a, b, t float64) float64 {
	return a + (b-a)*t
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func smoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

// fastNoise3D evaluates smooth, continuous 3D gradient noise in approximately [-1, 1].
// Because it takes 3D unit-sphere coordinates, it is 100% seamless across map tiles
// and across the +/-180° antimeridian!
func fastNoise3D(x, y, z float64, seed int32) float64 {
	fx := math.Floor(x)
	fy := math.Floor(y)
	fz := math.Floor(z)
	ix, iy, iz := int32(fx), int32(fy), int32(fz)
	dx, dy, dz := x-fx, y-fy, z-fz
	u, v, w := fadeQuintic(dx), fadeQuintic(dy), fadeQuintic(dz)

	n000 := grad3(hash3i(ix, iy, iz, seed), dx, dy, dz)
	n100 := grad3(hash3i(ix+1, iy, iz, seed), dx-1, dy, dz)
	n010 := grad3(hash3i(ix, iy+1, iz, seed), dx, dy-1, dz)
	n110 := grad3(hash3i(ix+1, iy+1, iz, seed), dx-1, dy-1, dz)
	n001 := grad3(hash3i(ix, iy, iz+1, seed), dx, dy, dz-1)
	n101 := grad3(hash3i(ix+1, iy, iz+1, seed), dx-1, dy, dz-1)
	n011 := grad3(hash3i(ix, iy+1, iz+1, seed), dx, dy-1, dz-1)
	n111 := grad3(hash3i(ix+1, iy+1, iz+1, seed), dx-1, dy-1, dz-1)

	nx00 := lerp64(n000, n100, u)
	nx10 := lerp64(n010, n110, u)
	nx01 := lerp64(n001, n101, u)
	nx11 := lerp64(n011, n111, u)

	nxy0 := lerp64(nx00, nx10, v)
	nxy1 := lerp64(nx01, nx11, v)
	return lerp64(nxy0, nxy1, w)
}

// ridgedMountainNoise computes Musgrave-style ridged multifractal noise in [0, 1],
// carving sharp knife-edge mountain crests, arêtes, and wide glacial valleys.
func ridgedMountainNoise(sx, sy, sz float64, seed int32, octaves int, baseFreq float64) float64 {
	freq := baseFreq
	amp := 0.55
	weight := 1.0
	sum := 0.0
	norm := 0.0
	for o := 0; o < octaves; o++ {
		n := fastNoise3D(sx*freq, sy*freq, sz*freq, seed+int32(o*97))
		ridge := 1.0 - math.Abs(n)
		if ridge < 0 {
			ridge = 0
		}
		ridge = ridge * ridge * weight
		weight = clamp01(ridge*1.85 + 0.15)
		sum += ridge * amp
		norm += amp
		freq *= 2.08
		amp *= 0.48
	}
	if norm <= 0 {
		return 0
	}
	return clamp01(sum / norm)
}

// fbm3D computes soft 3D fractional Brownian motion in [-1, 1] for rolling hills & coastlines.
func fbm3D(sx, sy, sz float64, seed int32, octaves int, baseFreq float64) float64 {
	freq := baseFreq
	amp := 0.5
	sum := 0.0
	norm := 0.0
	for o := 0; o < octaves; o++ {
		sum += fastNoise3D(sx*freq, sy*freq, sz*freq, seed+int32(o*131)) * amp
		norm += amp
		freq *= 2.04
		amp *= 0.5
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

// =============================================================================
// 1b. PROCEDURAL BIOME BUMP MAPS (FOREST CANOPY CROWNS & WAVY SAND DUNES)
// =============================================================================

// canopyCrowns3D evaluates an ultra-fast 8-corner jittered 3D Worley dome field
// producing organic, overlapping rounded forest canopy crowns viewed from above.
// Returns height in [0, 1] and is 100% seamless across tiles and the antimeridian.
func canopyCrowns3D(x, y, z float64, seed int32) float64 {
	bx := math.Floor(x - 0.5)
	by := math.Floor(y - 0.5)
	bz := math.Floor(z - 0.5)
	ibx, iby, ibz := int32(bx), int32(by), int32(bz)

	bestH := 0.0
	for dz := int32(0); dz <= 1; dz++ {
		czBase := bz + float64(dz)
		iz := ibz + dz
		for dy := int32(0); dy <= 1; dy++ {
			cyBase := by + float64(dy)
			iy := iby + dy
			for dx := int32(0); dx <= 1; dx++ {
				ix := ibx + dx
				h := hash3i(ix, iy, iz, seed)
				// Extract 3 independent 10-bit jitter coordinates from a single 32-bit hash (3x faster!).
				jx := bx + float64(dx) + 0.15 + 0.70*float64(h&1023)*(1.0/1023.0)
				jy := cyBase + 0.15 + 0.70*float64((h>>10)&1023)*(1.0/1023.0)
				jz := czBase + 0.15 + 0.70*float64((h>>20)&1023)*(1.0/1023.0)
				ddx, ddy, ddz := x-jx, y-jy, z-jz
				d2 := ddx*ddx + ddy*ddy + ddz*ddz
				// Soft spherical tree-crown dome (radius ~0.72 cells so neighboring crowns overlap like real woodland!).
				crown := 1.0 - d2*1.95
				if crown > bestH {
					bestH = crown
				}
			}
		}
	}
	if bestH <= 0 {
		return 0
	}
	return math.Sqrt(bestH)
}

// forestCanopyBump returns a zoom-adaptive, layered forest canopy crown height in [0, 1].
func forestCanopyBump(sx, sy, sz float64, seed int32, zoom int) float64 {
	// Choose spherical crown frequencies so tree clusters stay crisp (~4-8px on screen) at every zoom!
	freq1 := 95.0
	switch {
	case zoom <= 2:
		freq1 = 68.0
	case zoom == 3:
		freq1 = 115.0
	case zoom == 4:
		freq1 = 195.0
	case zoom == 5:
		freq1 = 340.0
	case zoom == 6:
		freq1 = 580.0
	default:
		freq1 = 920.0
	}
	// Primary dense canopy + larger emergent tree clusters + soft glade modulation.
	c1 := canopyCrowns3D(sx*freq1, sy*freq1, sz*freq1, seed^0x4a71)
	c2 := canopyCrowns3D(sx*freq1*0.52, sy*freq1*0.52, sz*freq1*0.52, seed^0x9e37)
	return 0.64*c1 + 0.36*c2
}

// sandDuneBump returns wind-sculpted, sinuous asymmetric sand dune ripples in [-1, 1],
// scaled cleanly by zoom so deserts read as wavy Sahara-like erg seas.
func sandDuneBump(sx, sy, sz, latDeg float64, seed int32, zoom int) float64 {
	duneFreq := 70.0
	switch {
	case zoom <= 2:
		duneFreq = 46.0
	case zoom == 3:
		duneFreq = 78.0
	case zoom == 4:
		duneFreq = 135.0
	case zoom == 5:
		duneFreq = 235.0
	case zoom == 6:
		duneFreq = 410.0
	default:
		duneFreq = 660.0
	}
	// Trade-wind / subtropical belt orientation (gentle diagonal sweep across lat/lon).
	sign := 1.0
	if latDeg < 0 {
		sign = -1.0
	}
	dirProj := sx*0.64 + sy*0.56*sign + sz*0.52

	// Domain-warp the wave phase with multi-octave 3D fBm so dunes curve, split, and undulate organically!
	warpFreq := duneFreq * 0.14
	warp := fbm3D(sx, sy, sz, seed^0x51a9, 3, warpFreq) * 4.4
	phase := dirProj*duneFreq + warp

	// Asymmetric erg dune profile: gentle windward ramp + sharper leeward slip-face!
	primary := math.Sin(phase) + 0.36*math.Sin(2.0*phase-0.65) + 0.12*math.Sin(3.0*phase-1.25)

	// Secondary subtle cross-wind ripple / barchan modulation so fields look natural, never mechanical.
	crossProj := -sx*0.45 + sy*0.72 + sz*0.52*sign
	crossPhase := crossProj*(duneFreq*0.62) + warp*0.55
	secondary := math.Sin(crossPhase) * 0.24

	// Modulate dune intensity across the desert so flat gravel plains (regs) alternate with towering sandy ergs!
	ergMask := 0.55 + 0.45*smoothstep(-0.35, 0.35, fbm3D(sx, sy, sz, seed^0x2b91, 2, 16.0))
	return (primary*0.78 + secondary) * ergMask
}

// biomeEvalResult holds smoothly blended natural biome RGB plus continuous material weights
// for zoom-scaled procedural bump maps (forest canopy, sand dunes, grassland, tundra).
type biomeEvalResult struct {
	r, g, b float64
	forestW float64 // Temperate forest, tropical rainforest, boreal taiga
	desertW float64 // Hot sandy desert & arid ergs
	grassW  float64 // Grassland, savanna, steppe
	tundraW float64 // Alpine/polar tundra & ice
}

// evalContinuousWhittakerBiome computes an organic, seam-free continuous biome color and
// material weights calibrated against NASA Blue Marble satellite imagery directly from
// per-pixel domain-warped temperature (°C) and moisture [0..1].
// Eliminates polygonal triangle boundaries between biomes completely!
func evalContinuousWhittakerBiome(tempC, moist, elevNorm, microVar float64) biomeEvalResult {
	m := clamp01(moist)

	// Five smooth overlapping climate regimes (calibrated to real Earth from space):
	// - Ice Sheet (Greenland, Antarctica, high Tibet): < -11°C
	// - Arctic Tundra (far northern Canada/Siberia):   -13°C .. -2°C
	// - Boreal Taiga (Canada, Scandinavia, Siberia):   -5°C  .. +8°C
	// - Temperate (Europe, US, East Asia, Patagonia):  +5°C  .. +19°C
	// - Tropical / Subtropical (Sahara, Amazon, Congo): > +16°C
	iceW := 1.0 - smoothstep(-18.5, -10.5, tempC)
	tundW := smoothstep(-17.0, -9.5, tempC) * (1.0 - smoothstep(-4.5, 1.0, tempC))
	borealW := smoothstep(-5.5, 0.5, tempC) * (1.0 - smoothstep(5.5, 12.0, tempC))
	tempW := smoothstep(4.5, 11.0, tempC) * (1.0 - smoothstep(17.0, 22.5, tempC))
	tropW := smoothstep(16.0, 22.0, tempC)

	wSum := iceW + tundW + borealW + tempW + tropW
	if wSum <= 1e-6 {
		tempW = 1
		wSum = 1
	}
	iceW /= wSum
	tundW /= wSum
	borealW /= wSum
	tempW /= wSum
	tropW /= wSum

	// 0. Glacial Ice Sheet (Antarctica, Greenland, highest polar peaks).
	iceR, iceG, iceB := 228.0, 234.0, 240.0

	// 1. Arctic Tundra (earthy lichen-olive / moss-ochre -> cool peat tundra, NOT solid white!).
	tundMoist := smoothstep(0.06, 0.36, m)
	tunR := lerp64(132, 92, tundMoist)
	tunG := lerp64(128, 108, tundMoist)
	tunB := lerp64(98, 76, tundMoist)

	// 2. Boreal Taiga (cold dry steppe -> dark spruce/pine blue-emerald taiga across Canada & Siberia).
	// Cold air holds lower absolute moisture, so taiga forest thrives from m >= 0.08!
	borDry := 1.0 - smoothstep(0.05, 0.18, m)
	borFor := smoothstep(0.08, 0.34, m)
	borR := lerp64(118, 38, borFor)
	borG := lerp64(122, 74, borFor)
	borB := lerp64(82, 46, borFor)
	borR = lerp64(borR, 152, borDry*0.55)
	borG = lerp64(borG, 144, borDry*0.55)
	borB = lerp64(borB, 106, borDry*0.55)

	// 3. Temperate (Gobi/Great Basin arid ochre -> prairie steppe -> rich woodland green -> Pacific NW rainforest).
	tDes := 1.0 - smoothstep(0.07, 0.22, m)
	tFor := smoothstep(0.20, 0.48, m)
	tRain := smoothstep(0.54, 0.84, m)
	tmpR := lerp64(122, 42, tFor)
	tmpG := lerp64(142, 94, tFor)
	tmpB := lerp64(74, 44, tFor)
	tmpR = lerp64(tmpR, 26, tRain*0.65)
	tmpG = lerp64(tmpG, 76, tRain*0.65)
	tmpB = lerp64(tmpB, 38, tRain*0.65)
	tmpR = lerp64(tmpR, 198, tDes)
	tmpG = lerp64(tmpG, 172, tDes)
	tmpB = lerp64(tmpB, 118, tDes)

	// 4. Tropical / Subtropical (warm sun-baked Sahara/Arabia/Outback sand-ochre -> Sahel -> savanna -> deep Blue Marble jungle!).
	trDes := 1.0 - smoothstep(0.11, 0.33, m)
	trScrub := smoothstep(0.18, 0.33, m) * (1.0 - smoothstep(0.35, 0.50, m))
	trFor := smoothstep(0.30, 0.56, m)
	trJungle := smoothstep(0.52, 0.80, m)
	// Base olive savanna grassland
	trR, trG, trB := 118.0, 134.0, 60.0
	// Warm golden-ochre dry Sahel / bushland transition
	trR = lerp64(trR, 176, trScrub*0.65)
	trG = lerp64(trG, 152, trScrub*0.65)
	trB = lerp64(trB, 92, trScrub*0.65)
	// Authentic warm Sahara / Arabian / Outback desert sandstone-gold
	trR = lerp64(trR, 214, trDes)
	trG = lerp64(trG, 180, trDes)
	trB = lerp64(trB, 122, trDes)
	// Tropical seasonal forest -> deep lush Blue Marble emerald-jade rainforest
	trR = lerp64(trR, 30, trFor)
	trG = lerp64(trG, 90, trFor)
	trB = lerp64(trB, 34, trFor)
	trR = lerp64(trR, 18, trJungle*0.75)
	trG = lerp64(trG, 62, trJungle*0.75)
	trB = lerp64(trB, 24, trJungle*0.75)

	// Combine temperature regimes smoothly!
	r := iceW*iceR + tundW*tunR + borealW*borR + tempW*tmpR + tropW*trR
	g := iceW*iceG + tundW*tunG + borealW*borG + tempW*tmpG + tropW*trG
	b := iceW*iceB + tundW*tunB + borealW*borB + tempW*tmpB + tropW*trB

	// Compute continuous biome material weights for procedural micro-bump maps.
	// Suppress forest canopy & sand dunes high up on rocky alpine mountains (elevNorm > 0.42).
	lowlandMask := 1.0 - smoothstep(0.28, 0.52, elevNorm)
	forestW := clamp01((borealW*borFor*0.92 + tempW*tFor + tropW*trFor) * lowlandMask)
	desertW := clamp01((tempW*tDes*0.85 + tropW*trDes) * (1.0 - smoothstep(0.22, 0.44, elevNorm)))
	tundraW := clamp01(iceW + tundW)
	grassW := clamp01(1.0 - forestW - desertW - tundraW)

	// Subtle organic canopy/sandstone hue variation so huge biomes look rich and variegated from space.
	if forestW > 0.05 {
		v := (microVar - 0.5) * 18.0 * forestW
		r -= v * 0.30
		g += v * 0.58
		b -= v * 0.22
	}
	if desertW > 0.05 {
		// Gentle warm ochre <-> terracotta sandstone variation across ergs & plateaus!
		v := (microVar - 0.5) * 24.0 * desertW
		r += v * 0.85
		g += v * 0.42
		b += v * 0.10
	}

	return biomeEvalResult{
		r: r, g: g, b: b,
		forestW: forestW,
		desertW: desertW,
		grassW:  grassW,
		tundraW: tundraW,
	}
}

// =============================================================================
// 2. PER-PIXEL BARYCENTRIC RELIEF, ALPINE ROCK/SNOW & BATHYMETRY RENDERER
// =============================================================================

func isCategoricalDisplayMode(displayMode int) bool {
	switch displayMode {
	case DisplayModeCityStates, DisplayModeEmpires, DisplayModeCultures,
		DisplayModeReligions, DisplayModeSpecies, DisplayModePlates:
		return true
	default:
		return false
	}
}

// reliefSurface holds the rendered padded water & coverage masks for a tile so
// overlays like rivers can clip strictly to the exact rendered coastline and lake shores.
type reliefSurface struct {
	ws        *reliefTileWorkspace
	waterMask []uint8 // 0 = dry land, 1 = ocean, 2 = inland lake
	covBuf    []uint8
}

// release returns the underlying pooled workspace buffers once tile overlays finish.
func (rs *reliefSurface) release() {
	if rs != nil && rs.ws != nil {
		ws := rs.ws
		rs.ws = nil
		rs.waterMask = nil
		rs.covBuf = nil
		reliefWorkPool.Put(ws)
	}
}

// isWaterPixel reports whether screen pixel (x, y) in [0..tileSize] lies over
// rendered ocean or lake water according to the tile's exact relief surface.
func (rs *reliefSurface) isWaterPixel(x, y float64, drawLakes bool) bool {
	if rs == nil {
		return false
	}
	px := int(math.Floor(x)) + reliefPad
	py := int(math.Floor(y)) + reliefPad
	if px < 0 || px >= reliefSize || py < 0 || py >= reliefSize {
		return false
	}
	idx := py*reliefSize + px
	if rs.covBuf[idx] == 0 {
		return false
	}
	wm := rs.waterMask[idx]
	if wm == 1 {
		return true
	}
	if drawLakes && wm == 2 {
		return true
	}
	return false
}

func (m *Map) renderReliefTerrainTile(
	dest *image.RGBA,
	xTile, yTile, zoom, displayMode int,
	drawLakes, drawShadows, aspectShading bool,
	colorFunc func(int, float64) color.Color,
	la1Margin, lo1Margin, la2Margin, lo2Margin, lo1, lo2, dx, dy2 float64,
	isLatLonInBounds func(lat, lon float64) bool,
) *reliefSurface {
	elevs := m.Elevation.GetValues()
	moists := m.Moisture.GetValues()
	maxMois := m.Moisture.Max
	if maxMois <= 1e-6 {
		maxMois = 1.0
	}
	invMaxMois := 1.0 / maxMois
	maxElev := m.Elevation.Max
	if maxElev <= 1e-6 {
		maxElev = 1.0
	}
	minElev := m.Elevation.Min
	if minElev >= -1e-6 {
		minElev = -1.0
	}

	// Precompute exact per-row latitude and per-column longitude + trig once per tile!
	var rowLat [reliefSize]float64
	var colLon [reliefSize]float64
	var colCosLon [reliefSize]float64
	var colSinLon [reliefSize]float64
	tOriginX := float64(xTile * tileSize)
	tNorthY := float64((yTile + 1) * tileSize)
	for py := 0; py < reliefSize; py++ {
		lat, _ := merc256.PixelsToLatLon(tOriginX, tNorthY-(float64(py-reliefPad)+0.5), zoom)
		rowLat[py] = lat
	}
	for px := 0; px < reliefSize; px++ {
		_, lon := merc256.PixelsToLatLon(tOriginX+float64(px-reliefPad)+0.5, tNorthY, zoom)
		colLon[px] = lon
		lonRad := lon * math.Pi / 180.0
		colCosLon[px] = math.Cos(lonRad)
		colSinLon[px] = math.Sin(lonRad)
	}

	const N = reliefSize * reliefSize
	ws := acquireReliefWorkspace()
	posElevBuf := ws.posElevBuf[:]
	negElevBuf := ws.negElevBuf[:]
	landMaskBuf := ws.landMaskBuf[:]
	coastValBuf := ws.coastValBuf[:]
	waterBuf := ws.waterBuf[:]
	invPosCoast := 1.0 / math.Max(1e-4, 0.055*maxElev)
	invNegCoast := 1.0 / math.Max(1e-4, 0.14*math.Abs(minElev))
	tempBuf := ws.tempBuf[:]
	moistBuf := ws.moistBuf[:]
	rBuf := ws.rBuf[:]
	gBuf := ws.gBuf[:]
	bBuf := ws.bBuf[:]
	covBuf := ws.covBuf[:]

	categorical := isCategoricalDisplayMode(displayMode)
	isDefault := displayMode == DisplayModeDefault

	// Fast low-zoom path for high-resolution (80k..2M+) worlds in default terrain mode:
	// Sample the pre-rasterized 2048x1024 equirectangular base atlas (<0.8ms) instead of
	// rasterizing 250,000-700,000 sub-pixel triangles per tile!
	usedBaseAtlas := false
	if isDefault && zoom <= 3 && m.NumRegions >= 80000 {
		atlas := m.getEquirectBaseAtlas()
		atlas.sampleInto(ws, &rowLat, &colLon, drawLakes)
		usedBaseAtlas = true
	}

	if !usedBaseAtlas {
		// Avoid huge per-tile map allocations on 1M+ region meshes at low zoom!
		var regColorCache map[int][3]float64
		if !isDefault {
			regColorCache = make(map[int][3]float64, 4096)
		}
		getRegRGB := func(regID int) [3]float64 {
			if rgb, ok := regColorCache[regID]; ok {
				return rgb
			}
			c := colorFunc(regID, 1.0)
			cr, cg, cb, _ := c.RGBA()
			rgb := [3]float64{float64(cr >> 8), float64(cg >> 8), float64(cb >> 8)}
			regColorCache[regID] = rgb
			return rgb
		}

		var temps []float32
		if isDefault {
			temps = m.getRegTempCache()
		}

		worldPx := float64(sizeFromZoom(zoom))
		tileCenterLon := 0.5 * (lo1 + lo2)
		outR := make([]int, 0, 3)
		triCount := 0

		grid := m.getTriSpatialGrid()
		grid.forEachInRect(la1Margin, la2Margin, lo1Margin, lo2Margin, func(triIdx int) {
			triLat := m.TriLatLon[triIdx][0]
			triLon := m.TriLatLon[triIdx][1]
			if triLat < la1Margin || triLat > la2Margin {
				return
			}

			// Wrap triangle centroid cleanly into the tile's longitude neighborhood (fixes +/-180° & zoom-1 seams!).
			adjTriLon := triLon
			for adjTriLon-tileCenterLon > 180 {
				adjTriLon -= 360
			}
			for adjTriLon-tileCenterLon < -180 {
				adjTriLon += 360
			}
			if adjTriLon < lo1Margin || adjTriLon > lo2Margin {
				return
			}

			regs := m.T_circulate_r(outR[:0], triIdx)
			if len(regs) != 3 {
				return
			}
			triCount++

			var pxV [3][2]float64
			valid := true
			minPxX, maxPxX := math.Inf(1), math.Inf(-1)
			minPxY, maxPxY := math.Inf(1), math.Inf(-1)
			minTriLat, maxTriLat := 90.0, -90.0
			for j := 0; j < 3; j++ {
				rID := regs[j]
				rLat := m.LatLon[rID][0]
				rLon := m.LatLon[rID][1]
				if rLat < minTriLat {
					minTriLat = rLat
				}
				if rLat > maxTriLat {
					maxTriLat = rLat
				}
				// Unwrap each vertex relative to adjTriLon so antimeridian-straddling triangles stay intact!
				for rLon-adjTriLon > 180 {
					rLon -= 360
				}
				for rLon-adjTriLon < -180 {
					rLon += 360
				}
				// Use strictly linear unwrapped Web Mercator X so low zooms (z=1, worldPx=512)
				// never wrap right-edge vertices (px > 256) across the entire tile!
				px := ((rLon+180.0)/360.0)*worldPx - dx
				_, py := latLonToPixels(rLat, 0, zoom)
				py -= dy2
				if math.IsNaN(px) || math.IsInf(px, 0) || math.IsNaN(py) || math.IsInf(py, 0) ||
					px < -4000 || px > 4000 || py < -4000 || py > 4000 {
					valid = false
					break
				}
				if px < minPxX {
					minPxX = px
				}
				if px > maxPxX {
					maxPxX = px
				}
				if py < minPxY {
					minPxY = py
				}
				if py > maxPxY {
					maxPxY = py
				}
				pxV[j] = [2]float64{px, py}
			}
			// Reject any pathological pole-enclosing or stereographic sphere-closure ghost triangle
			// (e.g., closing triangles connecting North Pole +89.5° directly to South Pole -90°).
			if !valid || (maxPxX-minPxX) > worldPx*0.45 || (maxPxY-minPxY) > worldPx*0.45 || (maxTriLat-minTriLat) > 60.0 {
				return
			}
			_ = isLatLonInBounds

			// Triangle bounding box in padded grid coordinates [0 .. reliefSize-1].
			x0, y0 := pxV[0][0]+reliefPad, pxV[0][1]+reliefPad
			x1, y1 := pxV[1][0]+reliefPad, pxV[1][1]+reliefPad
			x2, y2 := pxV[2][0]+reliefPad, pxV[2][1]+reliefPad

			minX := int(math.Floor(math.Min(x0, math.Min(x1, x2))))
			maxX := int(math.Ceil(math.Max(x0, math.Max(x1, x2))))
			minY := int(math.Floor(math.Min(y0, math.Min(y1, y2))))
			maxY := int(math.Ceil(math.Max(y0, math.Max(y1, y2))))

			if maxX < 0 || minX >= reliefSize || maxY < 0 || minY >= reliefSize {
				return
			}
			if minX < 0 {
				minX = 0
			}
			if maxX >= reliefSize {
				maxX = reliefSize - 1
			}
			if minY < 0 {
				minY = 0
			}
			if maxY >= reliefSize {
				maxY = reliefSize - 1
			}
			// Fast path for high-resolution (1M+) meshes: if a tiny sub-pixel
			// triangle only touches a single pixel that is already covered, skip redundant work!
			if minX == maxX && minY == maxY && covBuf[minY*reliefSize+minX] != 0 {
				return
			}

			denom := (y1-y2)*(x0-x2) + (x2-x1)*(y0-y2)
			if math.Abs(denom) < 1e-8 {
				return
			}
			invDenom := 1.0 / denom

			r0, r1, r2 := regs[0], regs[1], regs[2]
			e0, e1, e2 := elevs[r0], elevs[r1], elevs[r2]
			cv0 := coastFieldVal(e0, invPosCoast, invNegCoast)
			cv1 := coastFieldVal(e1, invPosCoast, invNegCoast)
			cv2 := coastFieldVal(e2, invPosCoast, invNegCoast)
			var pe0, pe1, pe2, ne0, ne1, ne2, lm0, lm1, lm2 float64
			if e0 > 0 {
				pe0 = e0
				lm0 = 1.0
			} else {
				ne0 = e0
			}
			if e1 > 0 {
				pe1 = e1
				lm1 = 1.0
			} else {
				ne1 = e1
			}
			if e2 > 0 {
				pe2 = e2
				lm2 = 1.0
			} else {
				ne2 = e2
			}
			var lk0, lk1, lk2 float64
			if drawLakes {
				if m.Waterpool[r0] > 0 && e0 > 0 {
					lk0 = 1
				}
				if m.Waterpool[r1] > 0 && e1 > 0 {
					lk1 = 1
				}
				if m.Waterpool[r2] > 0 && e2 > 0 {
					lk2 = 1
				}
			}

			var c0, c1, c2 [3]float64
			var t0, t1, t2, m0, m1, m2 float64
			isCoastalTri := (e0 <= 0) != (e1 <= 0) || (e0 <= 0) != (e2 <= 0)
			if isDefault {
				t0, t1, t2 = float64(temps[r0]), float64(temps[r1]), float64(temps[r2])
				m0 = clamp01(moists[r0] * invMaxMois)
				m1 = clamp01(moists[r1] * invMaxMois)
				m2 = clamp01(moists[r2] * invMaxMois)
				// For coastal triangles, keep land climate pure (never bleed ocean moisture into coastal deserts!).
				if isCoastalTri {
					var st, sm, cnt float64
					if e0 > 0 {
						st += t0
						sm += m0
						cnt++
					}
					if e1 > 0 {
						st += t1
						sm += m1
						cnt++
					}
					if e2 > 0 {
						st += t2
						sm += m2
						cnt++
					}
					if cnt > 0 {
						at, am := st/cnt, sm/cnt
						if e0 <= 0 {
							t0, m0 = at, am
						}
						if e1 <= 0 {
							t1, m1 = at, am
						}
						if e2 <= 0 {
							t2, m2 = at, am
						}
					}
				}
			} else {
				c0, c1, c2 = getRegRGB(r0), getRegRGB(r1), getRegRGB(r2)
			}

			for py := minY; py <= maxY; py++ {
				fy := float64(py) + 0.5
				rowOff := py * reliefSize
				for px := minX; px <= maxX; px++ {
					fx := float64(px) + 0.5
					w0 := ((y1-y2)*(fx-x2) + (x2-x1)*(fy-y2)) * invDenom
					if w0 < -1.5e-3 {
						continue
					}
					w1 := ((y2-y0)*(fx-x2) + (x0-x2)*(fy-y2)) * invDenom
					if w1 < -1.5e-3 {
						continue
					}
					w2 := 1.0 - w0 - w1
					if w2 < -1.5e-3 {
						continue
					}

					idx := rowOff + px
					posElevBuf[idx] = w0*pe0 + w1*pe1 + w2*pe2
					negElevBuf[idx] = w0*ne0 + w1*ne1 + w2*ne2
					landMaskBuf[idx] = w0*lm0 + w1*lm1 + w2*lm2
					coastValBuf[idx] = w0*cv0 + w1*cv1 + w2*cv2
					waterBuf[idx] = w0*lk0 + w1*lk1 + w2*lk2
					if isDefault {
						tempBuf[idx] = w0*t0 + w1*t1 + w2*t2
						moistBuf[idx] = w0*m0 + w1*m1 + w2*m2
					} else if categorical {
						// Keep crisp kingdom/culture/plate boundaries (nearest land vertex on coastal triangles!).
						if isCoastalTri {
							bw := -1.0
							var bc [3]float64
							if e0 > 0 && w0 > bw {
								bw, bc = w0, c0
							}
							if e1 > 0 && w1 > bw {
								bw, bc = w1, c1
							}
							if e2 > 0 && w2 > bw {
								bc = c2
							}
							rBuf[idx], gBuf[idx], bBuf[idx] = bc[0], bc[1], bc[2]
						} else if w0 >= w1 && w0 >= w2 {
							rBuf[idx], gBuf[idx], bBuf[idx] = c0[0], c0[1], c0[2]
						} else if w1 >= w2 {
							rBuf[idx], gBuf[idx], bBuf[idx] = c1[0], c1[1], c1[2]
						} else {
							rBuf[idx], gBuf[idx], bBuf[idx] = c2[0], c2[1], c2[2]
						}
					} else {
						rBuf[idx] = w0*c0[0] + w1*c1[0] + w2*c2[0]
						gBuf[idx] = w0*c0[1] + w1*c1[1] + w2*c2[1]
						bBuf[idx] = w0*c0[2] + w1*c1[2] + w2*c2[2]
					}
					covBuf[idx] = 1
				}
			}
		})

		if triCount == 0 {
			reliefWorkPool.Put(ws)
			return nil
		}

		// Fill any rare 1px uncovered cracks between triangles from immediate covered neighbors
		// so tile borders and shared triangle edges never produce hairline dark seams.
		for py := 0; py < reliefSize; py++ {
			rowOff := py * reliefSize
			for px := 0; px < reliefSize; px++ {
				idx := rowOff + px
				if covBuf[idx] != 0 {
					continue
				}
				for _, off := range [4]int{-1, 1, -reliefSize, reliefSize} {
					ni := idx + off
					if ni >= 0 && ni < N && covBuf[ni] != 0 {
						posElevBuf[idx] = posElevBuf[ni]
						negElevBuf[idx] = negElevBuf[ni]
						landMaskBuf[idx] = landMaskBuf[ni]
						coastValBuf[idx] = coastValBuf[ni]
						waterBuf[idx] = waterBuf[ni]
						tempBuf[idx] = tempBuf[ni]
						moistBuf[idx] = moistBuf[ni]
						rBuf[idx], gBuf[idx], bBuf[idx] = rBuf[ni], gBuf[ni], bBuf[ni]
						covBuf[idx] = 1
						break
					}
				}
			}
		}
	}

	// Reuse pooled per-pixel shading & micro-relief buffers (zero heap allocations!).
	detailH := ws.detailH[:]
	shadeH := ws.shadeH[:]
	ridgeBuf := ws.ridgeBuf[:]
	latBuf := ws.latBuf[:]
	desertWBuf := ws.desertWBuf[:]
	forestWBuf := ws.forestWBuf[:]
	bumpValBuf := ws.bumpValBuf[:]
	signedCoastBuf := ws.signedCoastBuf[:]
	waterMask := ws.waterMask[:]

	// Adaptive detail octaves by zoom level: sharper alpine spines, crags & spurs as you zoom in!
	octaves := 4
	if zoom >= 3 {
		octaves = 5
	}
	if zoom >= 5 {
		octaves = 6
	}
	coastOct := 3
	if zoom >= 4 {
		coastOct = 4
	}
	if zoom >= 6 {
		coastOct = 5
	}
	// Scale fractal coastline frequency to the Voronoi mesh spacing so coves & headlands
	// look natural at any NumPoints resolution without ever crossing a mesh vertex.
	coastFreq := math.Max(16.0, math.Sqrt(float64(m.NumRegions))*0.22)
	const baseFreq = 18.0
	seed32 := int32(m.Seed & 0x7fffffff)

	// When zoomed in enough that Voronoi triangles span multiple pixels, apply a fast
	// zero-allocation 2-pass separable box blur (radius <= 4 -> support <= 8px, well inside
	// reliefPad=14 so tile edges & 6px cast shadows remain 100% seamless!) to melt any
	// residual 60° triangular saw-tooth kinks into silky-smooth natural shorelines.
	triPx := (203.0 / math.Sqrt(math.Max(1.0, float64(m.NumRegions)))) * (float64(sizeFromZoom(zoom)) / 360.0)
	blurR := int(math.Round(triPx * 0.36))
	if blurR > 4 {
		blurR = 4
	}
	if blurR >= 1 {
		smoothCoastField2D(coastValBuf, ws.blurScratch[:], reliefSize, blurR)
	}

	// Scale finite-difference gradient inversely with meters-per-pixel (proportional to 2^(0.62*zoom))
	// in the balanced Eduard Imhof cartographic sweet spot: crisp 3D depth without harsh over-exaggeration!
	zZoom := math.Min(float64(zoom), 7)
	reliefScale := (12.2 * math.Pow(2.0, zZoom*0.62)) / maxElev
	seaReliefScale := (1.75 * math.Pow(2.0, zZoom*0.38)) / math.Max(-minElev, 1e-4)
	// Calibrate procedural micro-bump height in screen-normal units so forest canopies & sand dunes
	// activate crisply from z=3..7 where crowns/dunes are resolved (skipped when sub-pixel at z<=2).
	bumpUnit := 1.0 / reliefScale
	bumpVis := smoothstep(2.1, 3.8, float64(zoom))

	for py := 0; py < reliefSize; py++ {
		latDeg := rowLat[py]
		latRad := latDeg * math.Pi / 180.0
		cosLat := math.Cos(latRad)
		sinLat := math.Sin(latRad)
		rowOff := py * reliefSize
		for px := 0; px < reliefSize; px++ {
			idx := rowOff + px
			latBuf[idx] = latDeg
			if covBuf[idx] == 0 {
				continue
			}
			sx := cosLat * colCosLon[px]
			sy := cosLat * colSinLon[px]
			sz := sinLat

			// Evaluate smooth, zero-sawtooth fractal coastline field:
			// - Base contour uses smooth hypsometry-symmetric sqrt-tanh elevation field,
			//   optionally 2-pass blurred at high zoom to eliminate triangular 60° kinks.
			// - 2-scale 3D fractal bays/headlands carve organic coves & capes inside the
			//   coastal band while vertex guards guarantee NO land vertex (city) EVER drowns
			//   and NO pure ocean triangle bleeds ocean climate onto land!
			lm := landMaskBuf[idx]
			cRaw := coastValBuf[idx]
			var signedCoast float64
			if lm >= 0.9999 {
				signedCoast = math.Max(cRaw, 0.06)
			} else if lm <= 0.0001 {
				signedCoast = math.Min(cRaw, -0.06)
			} else {
				coastBand := 1.0 - smoothstep(0.22, 0.78, math.Abs(cRaw))
				wobble := (fbm3D(sx, sy, sz, seed32^0x5c3a7, coastOct, coastFreq*0.45)*0.15 +
					fbm3D(sx, sy, sz, seed32^0x3b719, coastOct, coastFreq)*0.11) * coastBand
				signedCoast = cRaw + wobble
				if lm > 0.88 && signedCoast < 0.04 {
					signedCoast = lerp64(signedCoast, 0.06, smoothstep(0.88, 0.97, lm))
				} else if lm < 0.12 && signedCoast > -0.04 {
					signedCoast = lerp64(signedCoast, -0.06, smoothstep(0.12, 0.03, lm))
				}
			}
			signedCoastBuf[idx] = signedCoast

			if signedCoast > 0 {
				// C1-smooth coastal ramp: 0 at exact fractal shoreline, 1.0 just inland.
				coastFade := smoothstep(0.0, 0.14, signedCoast)
				baseE := posElevBuf[idx] * coastFade
				if baseE < 1e-6*maxElev {
					baseE = 1e-6 * maxElev * math.Max(coastFade, 0.05)
				}
				elevNorm := clamp01(baseE / maxElev)
				// Skip expensive 5-6 octave ridged mountain noise on flat lowlands (elevNorm <= 0.088)
				// where mtnWeight, rockT, snowT, and ridgeAO are all mathematically zero!
				rVal := 0.42
				var mtnWeight float64
				if elevNorm > 0.088 {
					rVal = ridgedMountainNoise(sx, sy, sz, seed32^0x3a5f1, octaves, baseFreq)
					mtnWeight = smoothstep(0.09, 0.48, elevNorm)
				}
				var hillVal float64
				var inlandHill float64
				if elevNorm > 0.02 {
					hillVal = fbm3D(sx, sy, sz, seed32^0x7b2d3, 3, baseFreq*0.65)
					inlandHill = smoothstep(0.02, 0.14, elevNorm)
				}
				mtnDelta := ((rVal-0.36)*0.56*mtnWeight + hillVal*0.090*inlandHill*(0.30+0.70*elevNorm)) * maxElev
				h := baseE + mtnDelta
				if h <= 0 {
					h = baseE * 0.15
				}
				detailH[idx] = h
				shadeH[idx] = h
				ridgeBuf[idx] = rVal

				isLake := false
				if drawLakes {
					wb := waterBuf[idx]
					if wb >= 0.9999 {
						isLake = true
					} else if wb > 0.0001 {
						lw := fbm3D(sx, sy, sz, seed32^0x4a1d9, 3, coastFreq*1.1) * 0.18
						if lw > 0.14 {
							lw = 0.14
						} else if lw < -0.14 {
							lw = -0.14
						}
						isLake = (wb + lw) > 0.50
					}
				}
				if isLake {
					waterMask[idx] = 2
				}

				if isDefault {
					// Domain-warped organic ecotone borders: perturb temperature & moisture with
					// 3D spherical noise + altitude lapse rate of carved ridges/valleys!
					warpM := fbm3D(sx, sy, sz, seed32^0x6d4b, 3, 22.0) * 0.16
					warpT := fbm3D(sx, sy, sz, seed32^0x1f83, 2, 18.0) * 3.4
					// Carved peaks cool down and carved valleys warm up, letting forests creep organically up valleys!
					carveTempShift := ((h - baseE) / maxElev) * 14.0
					effTemp := tempBuf[idx] + warpT - carveTempShift
					effMoist := clamp01(moistBuf[idx] + warpM)

					microVar := 0.5 + 0.5*fastNoise3D(sx*55.0, sy*55.0, sz*55.0, seed32^0x8831)
					bio := evalContinuousWhittakerBiome(effTemp, effMoist, clamp01(h/maxElev), microVar)
					rBuf[idx], gBuf[idx], bBuf[idx] = bio.r, bio.g, bio.b
					forestWBuf[idx] = bio.forestW
					desertWBuf[idx] = bio.desertW

					// Inject zoom-scaled procedural biome bump maps into shadeH (keeps detailH pure for rock/snow/coasts!).
					if bumpVis > 0.01 && !isLake {
						var microBump float64
						if bio.forestW > 0.04 {
							canopy := forestCanopyBump(sx, sy, sz, seed32, zoom)
							// Crown bump height creates natural billowy treetops & soft canopy crevices!
							microBump += (canopy - 0.45) * 1.80 * bio.forestW * bumpVis
							bumpValBuf[idx] += (canopy - 0.48) * bio.forestW * bumpVis
						}
						if bio.desertW > 0.04 {
							dune := sandDuneBump(sx, sy, sz, latDeg, seed32, zoom)
							// Asymmetric wavy erg dunes cast natural rippled slip-face shadows!
							microBump += dune * 1.55 * bio.desertW * bumpVis
							bumpValBuf[idx] += dune * 0.50 * bio.desertW * bumpVis
						}
						if bio.grassW > 0.15 && zoom >= 4 {
							// Subtle meadow / steppe grain so open plains feel softly textured, not plastic.
							grain := fastNoise3D(sx*260.0, sy*260.0, sz*260.0, seed32^0x33c1)
							microBump += grain * 0.25 * bio.grassW * bumpVis
						}
						shadeH[idx] = h + microBump*bumpUnit
					}
				}
			} else {
				waterMask[idx] = 1
				seaFade := smoothstep(0.0, 0.14, -signedCoast)
				baseSea := negElevBuf[idx] * seaFade
				depthNorm := clamp01(-baseSea / math.Max(-minElev, 1e-4))
				seaVal := fbm3D(sx, sy, sz, seed32^0x19e37, 2, baseFreq*0.45)
				h := baseSea + seaVal*0.04*(-minElev)*depthNorm
				if h > 0 {
					h = 0
				}
				detailH[idx] = h
				shadeH[idx] = h
			}
		}
	}

	// Dynamic solar lighting driven by HourOfDay (default 12:00 = classic NW cartographic light;
	// dawn/dusk cast warm golden shadows from East/West; night renders cool moonlit relief!).
	sun := solarLightForHour(m.HourOfDay)
	lx1, ly1, lz1 := sun.lx1, sun.ly1, sun.lz1
	lx2, ly2, lz2 := sun.lx2, sun.ly2, sun.lz2
	horizL := math.Hypot(lx1, ly1)
	if horizL < 1e-4 {
		horizL = 1e-4
	}
	stepX, stepY := lx1/horizL, ly1/horizL
	// Calibrated horizon shadow threshold so only genuinely steep peaks & escarpments cast shadows.
	sunSlope := (lz1 / horizL) * 1.18

	// Shade and write the 256x256 output RGBA pixels!
	for oy := 0; oy < tileSize; oy++ {
		py := oy + reliefPad
		rowOff := py * reliefSize
		for ox := 0; ox < tileSize; ox++ {
			px := ox + reliefPad
			idx := rowOff + px
			if covBuf[idx] == 0 {
				continue
			}

			h := detailH[idx]
			wm := waterMask[idx]

			// Macro Sobel 3x3 gradient on detailH (used for rock cliff faces, snow shedding, and ocean relief).
			dhdx := ((detailH[idx-reliefSize+1] + 2*detailH[idx+1] + detailH[idx+reliefSize+1]) -
				(detailH[idx-reliefSize-1] + 2*detailH[idx-1] + detailH[idx+reliefSize-1])) * 0.125
			dhdy := ((detailH[idx+reliefSize-1] + 2*detailH[idx+reliefSize] + detailH[idx+reliefSize+1]) -
				(detailH[idx-reliefSize-1] + 2*detailH[idx-reliefSize] + detailH[idx-reliefSize+1])) * 0.125

			// Micro-bumped Sobel 3x3 gradient on shadeH (includes forest canopy crowns & wavy sand dunes!).
			shdx := ((shadeH[idx-reliefSize+1] + 2*shadeH[idx+1] + shadeH[idx+reliefSize+1]) -
				(shadeH[idx-reliefSize-1] + 2*shadeH[idx-1] + shadeH[idx+reliefSize-1])) * 0.125
			shdy := ((shadeH[idx+reliefSize-1] + 2*shadeH[idx+reliefSize] + shadeH[idx+reliefSize+1]) -
				(shadeH[idx-reliefSize-1] + 2*shadeH[idx-reliefSize] + shadeH[idx-reliefSize+1])) * 0.125

			var r, g, b float64

			if wm == 1 {
				// --- OCEAN BATHYMETRY & CONTINENTAL SHELF ---
				if isDefault || categorical || displayMode == DisplayModeDrought {
					d := clamp01(-h / math.Max(-minElev, 1e-4))
					r, g, b = oceanBathymetryColor(d)
					// Sculpted ocean-floor hillshade so trenches & mid-ocean ridges breathe with depth.
					if drawShadows {
						gx := -dhdx * seaReliefScale
						gy := -dhdy * seaReliefScale
						invL := 1.0 / math.Sqrt(gx*gx+gy*gy+1.0)
						ndotl := clamp01((gx*lx1+gy*ly1+lz1)*invL)
						shade := 0.85 + 0.25*ndotl
						r *= shade
						g *= shade
						b *= shade
					}
					// Luminous shallow surf/shelf halo right along the fractal coast!
					shoreSurf := 1.0 - smoothstep(0.0, 0.18, -signedCoastBuf[idx])
					shallowGlow := 0.0
					if d < 0.025 {
						shallowGlow = 1.0 - d/0.025
					}
					coastGlow := clamp01(shallowGlow*0.55 + shoreSurf*0.55)
					if coastGlow > 0.005 {
						r = lerp64(r, 118, coastGlow*0.32)
						g = lerp64(g, 194, coastGlow*0.32)
						b = lerp64(b, 214, coastGlow*0.28)
					}
					if drawShadows && sun.nightAmt > 0.01 {
						r = lerp64(r, r*0.42+6, sun.nightAmt)
						g = lerp64(g, g*0.48+10, sun.nightAmt)
						b = lerp64(b, b*0.64+18, sun.nightAmt)
					}
				} else {
					r, g, b = rBuf[idx], gBuf[idx], bBuf[idx]
				}
			} else if wm == 2 {
				// --- INLAND ALPINE / BASIN LAKE ---
				r, g, b = 46, 126, 174
				// Subtle lake shoreline rim if bordering dry land.
				if waterMask[idx-1] == 0 || waterMask[idx+1] == 0 || waterMask[idx-reliefSize] == 0 || waterMask[idx+reliefSize] == 0 {
					r, g, b = 30, 88, 134
				}
			} else {
				// --- LAND, MOUNTAINS, ALPINE ROCK, FOREST CANOPY & SAND DUNES ---
				r, g, b = rBuf[idx], gBuf[idx], bBuf[idx]
				elevNorm := clamp01(h / maxElev)
				gx := -dhdx * reliefScale
				gy := -dhdy * reliefScale
				slopeMag := math.Sqrt(gx*gx + gy*gy)
				// Material-calibrated slope (keeps beaches/rock/snow balanced).
				matSlope := slopeMag * 0.72

				// Micro-bumped surface normal (carries mountains + forest canopy crowns + wavy sand dunes!).
				sgx := -shdx * reliefScale
				sgy := -shdy * reliefScale
				sSlopeMag := math.Sqrt(sgx*sgx + sgy*sgy)
				invSL := 1.0 / math.Sqrt(sgx*sgx+sgy*sgy+1.0)
				nx, ny, nz := sgx*invSL, sgy*invSL, invSL

				var snowT float64
				desW := desertWBuf[idx]
				forW := forestWBuf[idx]
				if isDefault {
					absLat := math.Abs(latBuf[idx])
					rVal := ridgeBuf[idx]

					// 0. Subtle canopy crown AO & sand dune crest brightening!
					if bVal := bumpValBuf[idx]; bVal != 0 {
						r *= 1.0 + bVal*0.18
						g *= 1.0 + bVal*0.20
						b *= 1.0 + bVal*0.12
					}

					// 1. Subtle warm coastal sand/shoreline on low, gentle non-polar beaches.
					if elevNorm < 0.028 && matSlope < 0.85 && absLat < 62 {
						beachT := (1.0 - elevNorm/0.028) * (1.0 - matSlope/0.85) * 0.44
						r = lerp64(r, 214, beachT)
						g = lerp64(g, 198, beachT)
						b = lerp64(b, 156, beachT)
					}

					// 2. Exposed Alpine Granite / Slate Rock on steep mountain flanks & high elevations!
					rockElev := smoothstep(0.20, 0.56, elevNorm)
					rockSlope := smoothstep(0.28, 1.35, matSlope)
					rockT := clamp01(rockElev*0.58 + rockSlope*smoothstep(0.11, 0.28, elevNorm)*0.90)
					if rockT > 0.01 {
						rockTone := 86 + 44*elevNorm + 24*(rVal-0.5)
						rockR := rockTone * 1.04
						rockG := rockTone * 0.98
						rockB := rockTone * 0.92
						r = lerp64(r, rockR, rockT)
						g = lerp64(g, rockG, rockT)
						b = lerp64(b, rockB, rockT)
					}

					// 3. Dynamic Latitude-Aware Alpine Snowline & Glacier Caps (jagged granite peaks + crisp high snow)!
					snowLine := 0.62 - 0.34*math.Pow(absLat/90.0, 1.55)
					if snowLine < 0.26 {
						snowLine = 0.26
					}
					localSnowLine := snowLine - (rVal-0.42)*0.11
					snowElevT := smoothstep(localSnowLine, localSnowLine+0.20, elevNorm)
					cliffShed := 1.0 - smoothstep(0.75, 1.95, matSlope)*0.86
					snowT = clamp01(snowElevT * cliffShed)
					if snowT > 0.01 {
						r = lerp64(r, 242, snowT)
						g = lerp64(g, 246, snowT)
						b = lerp64(b, 252, snowT)
					}
				}

				// 4. Balanced Eduard Imhof Warm/Cool Relief + Subtle 6-Step Directional Cast Shadows!
				if drawShadows {
					ndotl1 := clamp01(nx*lx1 + ny*ly1 + nz*lz1)
					ndotl2 := clamp01(nx*lx2 + ny*ly2 + nz*lz2)
					illum := 0.78*ndotl1 + 0.22*ndotl2

					// 6-step local horizon shadow march toward the sun inside the 8px padded detailH grid!
					var castOcc float64
					for k := 1; k <= 6; k++ {
						kf := float64(k)
						sx := px + int(math.Round(stepX*kf))
						sy := py + int(math.Round(stepY*kf))
						dh := (detailH[sy*reliefSize+sx] - h) * reliefScale
						if dh > 0 {
							hSlope := dh / kf
							if hSlope > sunSlope {
								occ := clamp01((hSlope - sunSlope) * 0.72)
								if occ > castOcc {
									castOcc = occ
								}
							}
						}
					}
					castWeight := 0.32
					if aspectShading {
						illum = clamp01(0.5 + (illum-0.5)*1.45)
						castWeight = 0.50
					}
					illum = clamp01(illum * (1.0 - castOcc*castWeight))

					// Combine macro terrain ruggedness with procedural canopy/dune micro-relief!
					rugged := clamp01(math.Max(slopeMag*0.76, sSlopeMag*0.54))
					ridgeAO := 1.0 + (ridgeBuf[idx]-0.42)*0.18*smoothstep(0.10, 0.46, elevNorm)

					if illum >= 0.47 {
						// Sunward slope: crisp warm sunlit lift (richer golden-amber at dawn & dusk!).
						sunAmt := (illum - 0.47) / 0.53 * (0.20 + 0.46*rugged)
						rBase, gBase, bBase := r*ridgeAO, g*ridgeAO, b*ridgeAO
						r = rBase*(1.0+sunAmt*sun.warmR) + sunAmt*(10*snowT+sun.goldTint*15)
						g = gBase*(1.0+sunAmt*sun.warmG) + sunAmt*(8*snowT+sun.goldTint*7)
						b = bBase*(1.0+sunAmt*sun.warmB) + sunAmt*(6*snowT-sun.goldTint*5)
					} else {
						// Luminous biome-harmonized shadows (never crushed to flat black!).
						shAmt := (0.47 - illum) / 0.47 * (0.24 + 0.62*math.Max(rugged, castOcc*0.72))
						if shAmt > 0.72 {
							shAmt = 0.72
						}
						shR, shG, shB := 34.0, 48.0, 82.0
						if desW > 0.05 && snowT < 0.2 {
							// Warm Sahara dune shadow (ochre-sienna, never muddy blue!)
							shR = lerp64(shR, 128, desW*0.85)
							shG = lerp64(shG, 88, desW*0.85)
							shB = lerp64(shB, 46, desW*0.85)
						}
						if forW > 0.05 && snowT < 0.2 {
							// Deep pine-emerald forest canopy crevice shadow!
							shR = lerp64(shR, 14, forW*0.76)
							shG = lerp64(shG, 44, forW*0.76)
							shB = lerp64(shB, 28, forW*0.76)
						}
						shR = lerp64(shR, 94, snowT)
						shG = lerp64(shG, 128, snowT)
						shB = lerp64(shB, 184, snowT)

						r = lerp64(r*ridgeAO, shR, shAmt*0.72)
						g = lerp64(g*ridgeAO, shG, shAmt*0.68)
						b = lerp64(b*ridgeAO, shB, shAmt*0.62)
					}

					// Atmospheric twilight / night moonlight tint when Time of Day is near dusk/night.
					if sun.nightAmt > 0.01 {
						r = lerp64(r, r*0.36+10, sun.nightAmt)
						g = lerp64(g, g*0.44+16, sun.nightAmt)
						b = lerp64(b, b*0.66+28, sun.nightAmt)
					}
				}

				// 5. Crisp 1px Cartographic Coastline Ink where land meets ocean!
				if waterMask[idx-1] == 1 || waterMask[idx+1] == 1 || waterMask[idx-reliefSize] == 1 || waterMask[idx+reliefSize] == 1 {
					r = lerp64(r, 24, 0.42)
					g = lerp64(g, 42, 0.42)
					b = lerp64(b, 58, 0.42)
				}
			}

			dest.SetRGBA(ox, oy, color.RGBA{
				R: clampU8(r),
				G: clampU8(g),
				B: clampU8(b),
				A: 255,
			})
		}
	}
	return &reliefSurface{
		ws:        ws,
		waterMask: waterMask,
		covBuf:    covBuf,
	}
}

type solarLight struct {
	lx1, ly1, lz1       float64 // Primary directional sun/moon vector (pointing toward light)
	lx2, ly2, lz2       float64 // Secondary fill vector so shadow flanks retain sculpted detail
	warmR, warmG, warmB float64 // Warm highlight lift multipliers
	goldTint            float64 // Golden-hour amber strength (0 at midday, up to 1 at dawn/dusk)
	nightAmt            float64 // Nocturnal indigo moonlight blend (0 in daytime, 1 at night)
}

// solarLightForHour maps the Atlas Solar Time of Day slider (0..24) to a dramatic
// cartographic directional light vector and atmospheric warmth/moonlight mood:
//   - 06:00: low golden sunrise from East casting long westward shadows
//   - 12:00: classic Eduard Imhof NW raking cartographic sunlight (~24° elevation)
//   - 18:00: low amber sunset from West casting long eastward shadows
//   - 20:00..04:00: cool silvery-blue moonlight from NW
func solarLightForHour(hour float64) solarLight {
	h := math.Mod(hour, 24.0)
	if h < 0 {
		h += 24.0
	}

	// Smooth daytime vs nighttime envelope (twilight transitions 04:30..06:00 and 18:00..19:30).
	var nightAmt float64
	if h < 6.0 {
		nightAmt = 1.0 - smoothstep(4.3, 6.0, h)
	} else if h > 18.0 {
		nightAmt = smoothstep(18.0, 19.7, h)
	}

	// Compute primary sun direction (screen +x=East, -x=West, -y=North, +y=South, +z=Up).
	var lx1, ly1, lz1, goldTint float64
	if math.Abs(h-12.0) < 0.05 {
		// Default 12:00: classic NW Eduard Imhof raking sunlight (~24° elevation for crisp 3D relief!).
		lx1, ly1, lz1 = -0.68, -0.60, 0.42
	} else if nightAmt >= 0.99 {
		// Deep night: crisp low-angle moonlight from NW.
		lx1, ly1, lz1 = -0.66, -0.62, 0.42
	} else {
		// Continuous solar arc across the sky from East (05:30) through NNW (12:00) to West (18:30):
		// Map h in [5.0..19.0] -> arc in [0..π].
		clampedH := math.Max(5.0, math.Min(19.0, h))
		dayFrac := (clampedH - 5.0) / 14.0
		// Azimuth sweeps smoothly from East (0) -> NNW (~2.25 rad at 12:00) -> WSW (~3.35 rad at 18:30).
		az := dayFrac * (math.Pi * 1.08)
		// Keep elevation low-to-raking (13° at dawn/dusk -> 25° at noon) so terrain NEVER washes out flat!
		sinArc := math.Sin(dayFrac * math.Pi)
		elevRad := (12.5 + 13.5*sinArc) * math.Pi / 180.0
		cosEl := math.Cos(elevRad)
		lx1 = math.Cos(az) * cosEl
		ly1 = -math.Sin(az) * cosEl
		lz1 = math.Sin(elevRad)
		// Golden hour glow peaks near sunrise & sunset!
		goldTint = (1.0 - smoothstep(0.15, 0.72, sinArc)) * (1.0 - nightAmt*0.7)
	}
	l1 := math.Sqrt(lx1*lx1 + ly1*ly1 + lz1*lz1)
	lx1, ly1, lz1 = lx1/l1, ly1/l1, lz1/l1

	// Rotate fill light ~55° sideways from primary sun so shadowed flanks keep subtle sculpted detail.
	const cos55, sin55 = 0.573576, 0.819152
	lx2 := lx1*cos55 - ly1*sin55
	ly2 := lx1*sin55 + ly1*cos55
	lz2 := 0.44
	l2 := math.Sqrt(lx2*lx2 + ly2*ly2 + lz2*lz2)
	lx2, ly2, lz2 = lx2/l2, ly2/l2, lz2/l2

	return solarLight{
		lx1: lx1, ly1: ly1, lz1: lz1,
		lx2: lx2, ly2: ly2, lz2: lz2,
		warmR:    0.24 + 0.14*goldTint,
		warmG:    0.20 + 0.06*goldTint,
		warmB:    0.13 - 0.05*goldTint,
		goldTint: goldTint,
		nightAmt: nightAmt,
	}
}

func oceanBathymetryColor(d float64) (float64, float64, float64) {
	// 4-stop oceanographic palette: turquoise coastal shallows -> shelf -> sapphire -> abyssal navy.
	switch {
	case d < 0.06:
		t := d / 0.06
		return lerp64(74, 44, t), lerp64(158, 122, t), lerp64(188, 168, t)
	case d < 0.24:
		t := (d - 0.06) / 0.18
		return lerp64(44, 28, t), lerp64(122, 86, t), lerp64(168, 142, t)
	case d < 0.58:
		t := (d - 0.24) / 0.34
		return lerp64(28, 17, t), lerp64(86, 54, t), lerp64(142, 108, t)
	default:
		t := clamp01((d - 0.58) / 0.42)
		return lerp64(17, 10, t), lerp64(54, 32, t), lerp64(108, 76, t)
	}
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// =============================================================================
// 3. ENHANCED ZOOM-INVARIANT MEANDERING, TAPERED, MULTI-PASS RIVER RENDERER
// =============================================================================

// baseRiverFluxLimit is the single constant normalized flux floor used across ALL
// zoom levels so river topology, confluence stems, and meander shapes NEVER change
// when zooming in or out (low-flux tributaries smoothly fade instead of popping!).
const baseRiverFluxLimit = 0.0095

type cachedRiverChain struct {
	regs              []int   // Strictly downhill (upstream -> downstream) region IDs
	minLat            float64 // Precomputed latitude bounds for fast tile culling
	maxLat            float64
	minLon            float64 // Precomputed longitude bounds for O(1) tile culling
	maxLon            float64
	wrapsAntimeridian bool
}

type riverPt struct {
	x, y      float64
	regID     int     // Region ID for deterministic per-edge world-invariant meandering
	fluxNorm  float64 // 0..1 normalized flux at this point
	slopeNorm float64 // 0..1 local steepness (flat -> more meandering!)
	isMouth   bool    // true at exact coastline/lake intercept
}

// getDirectedRivers builds (once per Map, thread-safely) the globally deterministic,
// strictly downhill, flux-ordered river chains above baseRiverFluxLimit.
// At every confluence, the highest-flux incoming tributary continues seamlessly as
// the main stem while smaller tributaries terminate cleanly at the confluence node.
func (m *Map) getDirectedRivers() []cachedRiverChain {
	m.riverCacheOnce.Do(func() {
		dh := m.Downhill.GetValues()
		elevs := m.Elevation.GetValues()
		rains := m.Rainfall.GetValues()
		flux := m.Flux.GetValues()
		maxFlux := m.Flux.Max
		if maxFlux <= 1e-6 {
			maxFlux = 1.0
		}
		absLimit := baseRiverFluxLimit * maxFlux

		n := m.SphereMesh.NumRegions
		hasOut := make([]bool, n)
		bestParent := make([]int, n)
		for i := range bestParent {
			bestParent[i] = -1
		}

		// 1. Identify all valid directed river edges u -> dh[u] and pick highest-flux main stem parent.
		for u := 0; u < n; u++ {
			v := dh[u]
			if v < 0 || elevs[u] <= 0 {
				continue
			}
			if flux[u] <= rains[u] || flux[v] <= rains[v] {
				continue
			}
			if flux[u] < absLimit || flux[v] < absLimit {
				continue
			}
			hasOut[u] = true
			bp := bestParent[v]
			if bp == -1 || flux[u] > flux[bp] || (flux[u] == flux[bp] && u < bp) {
				bestParent[v] = u
			}
		}

		// 2. Trace every river chain strictly downhill from each headwater (bestParent == -1).
		var chains []cachedRiverChain
		for start := 0; start < n; start++ {
			if !hasOut[start] || bestParent[start] != -1 {
				continue
			}
			regs := make([]int, 0, 16)
			cur := start
			minLat, maxLat := 90.0, -90.0
			peakFlux := 0.0
			steps := 0
			for {
				regs = append(regs, cur)
				lat := m.LatLon[cur][0]
				if lat < minLat {
					minLat = lat
				}
				if lat > maxLat {
					maxLat = lat
				}
				if fn := flux[cur] / maxFlux; fn > peakFlux {
					peakFlux = fn
				}
				if !hasOut[cur] || steps > n {
					break
				}
				nxt := dh[cur]
				if nxt < 0 {
					break
				}
				steps++
				// If we are a minor tributary entering a larger trunk, append the confluence node and stop!
				if bestParent[nxt] != cur {
					regs = append(regs, nxt)
					nLat := m.LatLon[nxt][0]
					if nLat < minLat {
						minLat = nLat
					}
					if nLat > maxLat {
						maxLat = nLat
					}
					if fn := flux[nxt] / maxFlux; fn > peakFlux {
						peakFlux = fn
					}
					break
				}
				cur = nxt
			}
			if len(regs) < 2 {
				continue
			}
			// Filter tiny 2-node hillside runoff stubs globally unless they carry major coastal flux.
			if len(regs) < 3 && peakFlux < 0.018 {
				continue
			}
			// Precompute tight longitude bounds for O(1) tile culling!
			minLon, maxLon := 180.0, -180.0
			wrapsAnti := false
			prevLon := m.LatLon[regs[0]][1]
			for _, rid := range regs {
				ln := m.LatLon[rid][1]
				if math.Abs(ln-prevLon) > 180.0 {
					wrapsAnti = true
				}
				prevLon = ln
				if ln < minLon {
					minLon = ln
				}
				if ln > maxLon {
					maxLon = ln
				}
			}
			chains = append(chains, cachedRiverChain{
				regs:              regs,
				minLat:            minLat,
				maxLat:            maxLat,
				minLon:            minLon,
				maxLon:            maxLon,
				wrapsAntimeridian: wrapsAnti,
			})
		}
		m.cachedRivers = chains
	})
	return m.cachedRivers
}

// riverEdgePhase returns a deterministic meander phase in [0, 2π) keyed strictly
// on the directed mesh edge (regA -> regB) and world seed so every river segment
// bends identically at every zoom level and across all tile borders.
func riverEdgePhase(regA, regB int, seed32 int32) float64 {
	h := uint32(regA)*374761393 ^ uint32(regB)*668265263 ^ uint32(seed32)*2246822519
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	return (float64(h&0xffff) / 65536.0) * 2.0 * math.Pi
}

// riverVisibilityForZoom returns a smooth opacity factor in [0.10..1.0] so
// low-flux tributaries render as delicate faint cartographic threads when zoomed out
// and smoothly come into full ink clarity as you zoom in, without ever popping in/out.
func riverVisibilityForZoom(fluxNorm float64, zoom int) float64 {
	// Flux threshold at which a river reaches full ink clarity at each zoom:
	// z=1 -> 0.055, z=2 -> 0.035, z=3 -> 0.022, z=4 -> 0.014, z=5 -> 0.0085, z>=6 -> 0.0052
	fullFlux := 0.055 * math.Pow(0.62, math.Min(math.Max(float64(zoom-1), 0), 5.0))
	tFlux := smoothstep(baseRiverFluxLimit*0.85, fullFlux, fluxNorm)
	minVis := lerp64(0.10, 0.78, smoothstep(1.0, 6.0, float64(zoom)))
	return lerp64(minVis, 1.0, tFlux)
}

// clipRiverSegmentToLand clips segment (p0 -> p1) against the tile's exact rendered
// relief surface so no river stroke can ever bleed over rendered ocean or lake water.
func clipRiverSegmentToLand(surf *reliefSurface, p0, p1 riverPt, drawLakes bool) (riverPt, riverPt, bool) {
	if surf == nil {
		return p0, p1, true
	}
	w0 := surf.isWaterPixel(p0.x, p0.y, drawLakes)
	w1 := surf.isWaterPixel(p1.x, p1.y, drawLakes)
	if w0 && w1 {
		return p0, p1, false
	}
	if !w0 && !w1 {
		// Also reject segments whose midpoint swings across a narrow coastal cove.
		if surf.isWaterPixel(0.5*(p0.x+p1.x), 0.5*(p0.y+p1.y), drawLakes) {
			return p0, p1, false
		}
		return p0, p1, true
	}
	// Binary search the exact sub-pixel shoreline crossing!
	lo, hi := 0.0, 1.0
	for iter := 0; iter < 5; iter++ {
		mid := 0.5 * (lo + hi)
		mx := lerp64(p0.x, p1.x, mid)
		my := lerp64(p0.y, p1.y, mid)
		if surf.isWaterPixel(mx, my, drawLakes) == w0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	t := 0.5 * (lo + hi)
	cross := riverPt{
		x:         lerp64(p0.x, p1.x, t),
		y:         lerp64(p0.y, p1.y, t),
		regID:     p1.regID,
		fluxNorm:  lerp64(p0.fluxNorm, p1.fluxNorm, t),
		slopeNorm: lerp64(p0.slopeNorm, p1.slopeNorm, t),
		isMouth:   true,
	}
	if w0 {
		return cross, p1, true
	}
	return p0, cross, true
}

func (m *Map) drawEnhancedRivers(
	gc *draw2dimg.GraphicContext,
	zoom int,
	drawLakes bool,
	surf *reliefSurface,
	la1Margin, lo1Margin, la2Margin, lo2Margin, lo1, lo2, dx, dy2 float64,
) {
	rivers := m.getDirectedRivers()
	if len(rivers) == 0 {
		return
	}

	elevs := m.Elevation.GetValues()
	maxElev := m.Elevation.Max
	if maxElev <= 1e-6 {
		maxElev = 1.0
	}
	flux := m.Flux.GetValues()
	maxFlux := m.Flux.Max
	if maxFlux <= 1e-6 {
		maxFlux = 1.0
	}
	seed32 := int32(m.Seed & 0x7fffffff)

	gc.SetLineCap(draw2d.RoundCap)
	gc.SetLineJoin(draw2d.RoundJoin)

	zoomScale := 0.62 + 0.26*math.Min(float64(zoom), 7)
	worldPx := float64(sizeFromZoom(zoom))
	tileCenterLon := 0.5 * (lo1 + lo2)

	projectUnwrapped := func(rLat, unwrappedLon float64) (float64, float64) {
		px := ((unwrappedLon + 180.0) / 360.0)*worldPx - dx
		_, py := latLonToPixels(rLat, 0, zoom)
		py -= dy2
		return px, py
	}

	inLonMargin := func(lon float64) bool {
		if lon >= lo1Margin && lon <= lo2Margin {
			return true
		}
		if lo1Margin < -180 && lon >= lo1Margin+360 {
			return true
		}
		if lo2Margin > 180 && lon <= lo2Margin-360 {
			return true
		}
		return false
	}

	isWaterReg := func(reg int) bool {
		return elevs[reg] <= 0 || (drawLakes && m.Waterpool[reg] > 0)
	}

	for _, cr := range rivers {
		// Fast O(1) latitude & longitude bounding-box reject!
		if cr.maxLat < la1Margin || cr.minLat > la2Margin {
			continue
		}
		if !cr.wrapsAntimeridian {
			// Check overlap with [lo1Margin..lo2Margin] (plus +/-360° wrap bands).
			hit := !(cr.maxLon < lo1Margin || cr.minLon > lo2Margin)
			if !hit && lo1Margin < -180 && cr.maxLon >= lo1Margin+360 {
				hit = true
			}
			if !hit && lo2Margin > 180 && cr.minLon <= lo2Margin-360 {
				hit = true
			}
			if !hit {
				continue
			}
		}
		river := cr.regs
		// Fast longitude relevance check (and pick a reference longitude inside this tile's neighborhood).
		inTile := false
		refLon := tileCenterLon
		for _, reg := range river {
			rLat, rLon := m.LatLon[reg][0], m.LatLon[reg][1]
			if rLat >= la1Margin && rLat <= la2Margin && inLonMargin(rLon) {
				inTile = true
				refLon = rLon
				for refLon-tileCenterLon > 180 {
					refLon -= 360
				}
				for refLon-tileCenterLon < -180 {
					refLon += 360
				}
				break
			}
		}
		if !inTile {
			continue
		}

		// Unwrap the entire river's longitudes continuously relative to the tile neighborhood
		// so zoom-1 and antimeridian rivers never wrap or break across tile borders!
		unwrappedLons := make([]float64, len(river))
		lon0 := m.LatLon[river[0]][1]
		for lon0-refLon > 180 {
			lon0 -= 360
		}
		for lon0-refLon < -180 {
			lon0 += 360
		}
		unwrappedLons[0] = lon0
		for i := 1; i < len(river); i++ {
			li := m.LatLon[river[i]][1]
			prevL := unwrappedLons[i-1]
			for li-prevL > 180 {
				li -= 360
			}
			for li-prevL < -180 {
				li += 360
			}
			unwrappedLons[i] = li
		}
		// Recenter the unwrapped river closest to tileCenterLon in multiples of 360°.
		midLon := unwrappedLons[len(unwrappedLons)/2]
		shift := 0.0
		for midLon+shift-tileCenterLon > 180 {
			shift -= 360
		}
		for midLon+shift-tileCenterLon < -180 {
			shift += 360
		}
		if shift != 0 {
			for i := range unwrappedLons {
				unwrappedLons[i] += shift
			}
		}

		// Split river into contiguous above-water pixel chains.
		var chains [][]riverPt
		var cur []riverPt

		flushChain := func() {
			if len(cur) >= 2 {
				chains = append(chains, cur)
			}
			cur = nil
		}

		for i := 0; i < len(river); i++ {
			reg := river[i]
			rLat := m.LatLon[reg][0]
			uLon := unwrappedLons[i]
			px, py := projectUnwrapped(rLat, uLon)
			fNorm := clamp01(flux[reg] / maxFlux)

			var slopeNorm float64
			if i > 0 {
				prev := river[i-1]
				prevLat := m.LatLon[prev][0]
				prevULon := unwrappedLons[i-1]
				dElev := math.Abs(elevs[prev]-elevs[reg]) / maxElev
				dDeg := math.Hypot(rLat-prevLat, uLon-prevULon)
				if dDeg > 1e-5 {
					slopeNorm = clamp01((dElev / dDeg) * 14.0)
				}
			}

			curWater := isWaterReg(reg)
			if i == 0 {
				if !curWater {
					cur = append(cur, riverPt{x: px, y: py, regID: reg, fluxNorm: fNorm, slopeNorm: slopeNorm})
				}
				continue
			}

			prev := river[i-1]
			prevWater := isWaterReg(prev)

			if curWater && prevWater {
				flushChain()
				continue
			}

			if curWater && !prevWater {
				// Extend past the fractal coastline band (0.27..0.73) when we have a relief
				// surface so clipRiverSegmentToLand trims the mouth to the exact shoreline pixel!
				ratio := 0.5
				if surf != nil {
					ratio = 0.85
				}
				if len(cur) > 0 {
					last := cur[len(cur)-1]
					mx := lerp64(last.x, px, ratio)
					my := lerp64(last.y, py, ratio)
					cur = append(cur, riverPt{
						x: mx, y: my,
						regID:     reg,
						fluxNorm:  math.Max(last.fluxNorm, fNorm),
						slopeNorm: slopeNorm,
						isMouth:   true,
					})
				}
				flushChain()
				continue
			}

			if !curWater && prevWater {
				prevLat := m.LatLon[prev][0]
				ppx, ppy := projectUnwrapped(prevLat, unwrappedLons[i-1])
				ratio := 0.5
				if surf != nil {
					ratio = 0.85
				}
				cur = append(cur, riverPt{
					x: lerp64(px, ppx, ratio), y: lerp64(py, ppy, ratio),
					regID:     prev,
					fluxNorm:  fNorm,
					slopeNorm: slopeNorm,
				})
				cur = append(cur, riverPt{x: px, y: py, regID: reg, fluxNorm: fNorm, slopeNorm: slopeNorm})
				continue
			}

			cur = append(cur, riverPt{x: px, y: py, regID: reg, fluxNorm: fNorm, slopeNorm: slopeNorm})
		}
		flushChain()

		// Subdivide each chain with zoom-invariant Catmull-Rom splines & edge-seeded meandering!
		for _, chain := range chains {
			smoothPts := smoothAndMeanderRiver(chain, zoom, seed32)
			if len(smoothPts) < 2 {
				continue
			}

			// Pre-clip every smoothed segment strictly to rendered land so NO stroke ever paints over water!
			type clippedSeg struct {
				a, b riverPt
				w    float64
				vis  float64
			}
			segs := make([]clippedSeg, 0, len(smoothPts)-1)
			for i := 1; i < len(smoothPts); i++ {
				p0, p1 := smoothPts[i-1], smoothPts[i]
				if isSegmentOutsideTile(p0.x, p0.y, p1.x, p1.y, 16) {
					continue
				}
				ca, cb, ok := clipRiverSegmentToLand(surf, p0, p1, drawLakes)
				if !ok {
					continue
				}
				fAvg := (ca.fluxNorm + cb.fluxNorm) * 0.5
				vis := riverVisibilityForZoom(fAvg, zoom)
				w := zoomScale * (0.42 + 3.45*math.Pow(fAvg, 0.42)) * lerp64(0.68, 1.0, vis)
				if ca.isMouth || cb.isMouth {
					w *= 1.28
				}
				if w < 0.45 {
					w = 0.45
				}
				if w > 8.5 {
					w = 8.5
				}
				segs = append(segs, clippedSeg{a: ca, b: cb, w: w, vis: vis})
			}
			if len(segs) == 0 {
				continue
			}

			// PASS 1: Soft dark bank / valley halo (fades out cleanly on faint zoomed-out tributaries!).
			for _, s := range segs {
				if s.vis <= 0.32 {
					continue
				}
				bankAlpha := clampU8(92.0 * smoothstep(0.32, 0.90, s.vis))
				if bankAlpha < 4 {
					continue
				}
				gc.SetLineWidth(s.w + 1.35)
				gc.SetStrokeColor(color.NRGBA{R: 16, G: 48, B: 78, A: bankAlpha})
				gc.BeginPath()
				gc.MoveTo(s.a.x, s.a.y)
				gc.LineTo(s.b.x, s.b.y)
				gc.Stroke()
			}

			// PASS 2: Rich cartographic river water core (whisper-faint hairlines for low-flux tributaries
			// when zoomed out, blooming smoothly into vivid sapphire rivers as you zoom in!).
			for _, s := range segs {
				fAvg := (s.a.fluxNorm + s.b.fluxNorm) * 0.5
				rr := clampU8(lerp64(64, 30, math.Pow(fAvg, 0.45)))
				rg := clampU8(lerp64(142, 98, math.Pow(fAvg, 0.45)))
				rb := clampU8(lerp64(188, 158, math.Pow(fAvg, 0.45)))
				coreAlpha := clampU8(242.0 * s.vis)
				gc.SetLineWidth(s.w)
				gc.SetStrokeColor(color.NRGBA{R: rr, G: rg, B: rb, A: coreAlpha})
				gc.BeginPath()
				gc.MoveTo(s.a.x, s.a.y)
				gc.LineTo(s.b.x, s.b.y)
				gc.Stroke()
			}

			// PASS 3: Delicate sunlit water specular thread along wider, prominent rivers!
			for _, s := range segs {
				if s.w < 1.9 || s.vis < 0.55 {
					continue
				}
				specAlpha := clampU8(120.0 * s.vis)
				gc.SetLineWidth(s.w * 0.32)
				gc.SetStrokeColor(color.NRGBA{R: 168, G: 222, B: 248, A: specAlpha})
				gc.BeginPath()
				gc.MoveTo(s.a.x, s.a.y)
				gc.LineTo(s.b.x, s.b.y)
				gc.Stroke()
			}
		}
	}
}

func isSegmentOutsideTile(x0, y0, x1, y1, margin float64) bool {
	if (x0 < -margin && x1 < -margin) || (x0 > tileSize+margin && x1 > tileSize+margin) {
		return true
	}
	if (y0 < -margin && y1 < -margin) || (y0 > tileSize+margin && y1 > tileSize+margin) {
		return true
	}
	return false
}

// smoothAndMeanderRiver subdivides a directed river chain via Catmull-Rom splines
// and adds 100% zoom-invariant, per-edge-seeded lowland meandering:
// - Amplitude is strictly proportional to segLen (zero pixel cap!), so the geographic
//   river shape never shrinks, shifts, or flips when zooming in or out.
// - Phase is hashed purely from (p1.regID, p2.regID, seed32), independent of tile crop.
func smoothAndMeanderRiver(pts []riverPt, zoom int, seed32 int32) []riverPt {
	n := len(pts)
	if n < 2 {
		return pts
	}
	// Gentle endpoint-pinned Laplacian smoothing (2 passes) irons out 60° Voronoi
	// lattice saw-toothing before spline subdivision while keeping headwaters,
	// confluences, and mouths fixed identically across all zoom levels!
	if n >= 3 {
		smoothed := make([]riverPt, n)
		copy(smoothed, pts)
		buf := make([]riverPt, n)
		for pass := 0; pass < 2; pass++ {
			buf[0] = smoothed[0]
			buf[n-1] = smoothed[n-1]
			for i := 1; i < n-1; i++ {
				p := smoothed[i]
				p.x = 0.56*smoothed[i].x + 0.22*(smoothed[i-1].x+smoothed[i+1].x)
				p.y = 0.56*smoothed[i].y + 0.22*(smoothed[i-1].y+smoothed[i+1].y)
				buf[i] = p
			}
			copy(smoothed, buf)
		}
		pts = smoothed
	}

	maxSubdivs := 6
	if zoom >= 4 {
		maxSubdivs = 10
	}
	if zoom >= 6 {
		maxSubdivs = 14
	}

	out := make([]riverPt, 0, (n-1)*4+1)
	out = append(out, pts[0])

	for i := 0; i < n-1; i++ {
		p0 := pts[i]
		if i > 0 {
			p0 = pts[i-1]
		}
		p1 := pts[i]
		p2 := pts[i+1]
		p3 := pts[i+1]
		if i+2 < n {
			p3 = pts[i+2]
		}

		segDx := p2.x - p1.x
		segDy := p2.y - p1.y
		segLen := math.Hypot(segDx, segDy)
		if segLen < 1e-4 {
			continue
		}
		// Adapt spline subdivisions to actual screen pixel length so sub-pixel edges
		// on 1M-region meshes don't waste 6x draw2d strokes while curves stay identical!
		subdivs := maxSubdivs
		switch {
		case segLen < 2.2:
			subdivs = 1
		case segLen < 6.0:
			subdivs = 3
		case segLen < 14.0:
			if subdivs > 6 {
				subdivs = 6
			}
		case segLen < 32.0:
			if subdivs > 10 {
				subdivs = 10
			}
		}
		// Perpendicular unit vector for organic floodplain meandering.
		perpX := -segDy / segLen
		perpY := segDx / segLen
		// Purely proportional to segLen (NO pixel cap!) so world-space curve is identical at all zooms!
		flatness := 1.0 - clamp01((p1.slopeNorm+p2.slopeNorm)*0.5)
		meanderAmp := (0.032 + 0.075*flatness) * segLen
		edgePhase := riverEdgePhase(p1.regID, p2.regID, seed32)

		for s := 1; s <= subdivs; s++ {
			t := float64(s) / float64(subdivs)
			x := catmullRom(p0.x, p1.x, p2.x, p3.x, t)
			y := catmullRom(p0.y, p1.y, p2.y, p3.y, t)

			// Smoothly taper meander displacement to 0 at segment endpoints so joins stay seamless!
			if s < subdivs {
				env := math.Sin(math.Pi * t)
				wave := math.Sin(edgePhase + t*math.Pi*2.0)
				disp := meanderAmp * env * wave
				x += perpX * disp
				y += perpY * disp
			}

			out = append(out, riverPt{
				x:         x,
				y:         y,
				regID:     p2.regID,
				fluxNorm:  lerp64(p1.fluxNorm, p2.fluxNorm, t),
				slopeNorm: lerp64(p1.slopeNorm, p2.slopeNorm, t),
				isMouth:   s == subdivs && p2.isMouth,
			})
		}
	}
	return out
}

func catmullRom(p0, p1, p2, p3, t float64) float64 {
	t2 := t * t
	t3 := t2 * t
	return 0.5 * ((2 * p1) +
		(-p0+p2)*t +
		(2*p0-5*p1+4*p2-p3)*t2 +
		(-p0+3*p1-3*p2+p3)*t3)
}
