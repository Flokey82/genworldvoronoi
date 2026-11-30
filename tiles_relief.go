package genworldvoronoi

import (
	"image"
	"image/color"
	"math"

	"github.com/Flokey82/geoquad"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
)

const (
	reliefPad  = 2
	reliefSize = tileSize + reliefPad*2 // 260x260 padded grid for seamless tile-edge normals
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
				h1 := hash3i(ix, iy, iz, seed)
				h2 := hash3i(ix, iy, iz, seed^0x2c1b3c6d)
				h3 := hash3i(ix, iy, iz, seed^0x5f356495)
				// Jitter tree-crown center inside cell [0.15, 0.85]
				jx := bx + float64(dx) + 0.15 + 0.70*float64(h1&0xffff)/65535.0
				jy := cyBase + 0.15 + 0.70*float64(h2&0xffff)/65535.0
				jz := czBase + 0.15 + 0.70*float64(h3&0xffff)/65535.0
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
// material weights directly from per-pixel domain-warped temperature (°C) and moisture [0..1].
// Eliminates polygonal triangle boundaries between biomes completely!
func evalContinuousWhittakerBiome(tempC, moist, elevNorm, microVar float64) biomeEvalResult {
	m := clamp01(moist)

	// Temperature regime weights (smooth overlapping bands from Polar -> Boreal -> Temperate -> Tropical).
	polarW := 1.0 - smoothstep(-8.0, 1.5, tempC)
	borealW := smoothstep(-7.5, 0.5, tempC) * (1.0 - smoothstep(5.5, 12.5, tempC))
	tempW := smoothstep(4.5, 11.5, tempC) * (1.0 - smoothstep(18.5, 24.5, tempC))
	tropW := smoothstep(17.5, 24.0, tempC)

	wSum := polarW + borealW + tempW + tropW
	if wSum <= 1e-6 {
		tempW = 1
		wSum = 1
	}
	polarW /= wSum
	borealW /= wSum
	tempW /= wSum
	tropW /= wSum

	// 1. Polar / Tundra regime (ice sheet -> mossy grey-olive tundra -> snowy heath).
	polR := lerp64(218, 134, smoothstep(0.08, 0.55, m)*smoothstep(-10, 1, tempC))
	polG := lerp64(226, 148, smoothstep(0.08, 0.55, m)*smoothstep(-10, 1, tempC))
	polB := lerp64(234, 126, smoothstep(0.08, 0.55, m)*smoothstep(-10, 1, tempC))

	// 2. Boreal regime (cold dry steppe -> lichen woodland -> deep blue-green pine taiga).
	borDry := 1.0 - smoothstep(0.14, 0.36, m)
	borFor := smoothstep(0.24, 0.54, m)
	borR := lerp64(142, 54, borFor)
	borG := lerp64(148, 102, borFor)
	borB := lerp64(110, 68, borFor)
	borR = lerp64(borR, 168, borDry*0.55)
	borG = lerp64(borG, 162, borDry*0.55)
	borB = lerp64(borB, 126, borDry*0.55)

	// 3. Temperate regime (cool desert/shrub -> sunlit meadow -> lush broadleaf forest -> mossy temperate rainforest).
	tDes := 1.0 - smoothstep(0.08, 0.24, m)
	tFor := smoothstep(0.32, 0.62, m)
	tRain := smoothstep(0.66, 0.90, m)
	tmpR := lerp64(124, 52, tFor)
	tmpG := lerp64(168, 122, tFor)
	tmpB := lerp64(82, 54, tFor)
	tmpR = lerp64(tmpR, 34, tRain*0.65)
	tmpG = lerp64(tmpG, 98, tRain*0.65)
	tmpB = lerp64(tmpB, 56, tRain*0.65)
	tmpR = lerp64(tmpR, 206, tDes)
	tmpG = lerp64(tmpG, 182, tDes)
	tmpB = lerp64(tmpB, 120, tDes)

	// 4. Tropical / Subtropical regime (golden Sahara erg desert -> warm dry scrub -> olive savanna -> emerald jungle!).
	trDes := 1.0 - smoothstep(0.10, 0.30, m)
	trScrub := smoothstep(0.16, 0.30, m) * (1.0 - smoothstep(0.34, 0.52, m))
	trFor := smoothstep(0.40, 0.68, m)
	trJungle := smoothstep(0.68, 0.92, m)
	// Base savanna grassland
	trR, trG, trB := 148.0, 164.0, 74.0
	// Blend warm scrub/dry savanna transition
	trR = lerp64(trR, 178, trScrub*0.55)
	trG = lerp64(trG, 160, trScrub*0.55)
	trB = lerp64(trB, 86, trScrub*0.55)
	// Blend golden sand desert
	trR = lerp64(trR, 224, trDes)
	trG = lerp64(trG, 192, trDes)
	trB = lerp64(trB, 122, trDes)
	// Blend tropical seasonal forest -> deep emerald rainforest
	trR = lerp64(trR, 44, trFor)
	trG = lerp64(trG, 124, trFor)
	trB = lerp64(trB, 48, trFor)
	trR = lerp64(trR, 26, trJungle*0.75)
	trG = lerp64(trG, 94, trJungle*0.75)
	trB = lerp64(trB, 42, trJungle*0.75)

	// Combine temperature regimes smoothly!
	r := polarW*polR + borealW*borR + tempW*tmpR + tropW*trR
	g := polarW*polG + borealW*borG + tempW*tmpG + tropW*trG
	b := polarW*polB + borealW*borB + tempW*tmpB + tropW*trB

	// Compute continuous biome material weights for procedural micro-bump maps.
	// Suppress forest canopy & sand dunes high up on rocky alpine mountains (elevNorm > 0.42).
	lowlandMask := 1.0 - smoothstep(0.28, 0.52, elevNorm)
	forestW := clamp01((borealW*borFor*0.92 + tempW*tFor + tropW*trFor) * lowlandMask)
	desertW := clamp01((tempW*tDes*0.85 + tropW*trDes) * (1.0 - smoothstep(0.22, 0.44, elevNorm)))
	tundraW := clamp01(polarW)
	grassW := clamp01(1.0 - forestW - desertW - tundraW)

	// Subtle organic canopy/scrub hue variation so huge biomes feel alive and variegated.
	if forestW > 0.05 {
		v := (microVar - 0.5) * 20.0 * forestW
		r -= v * 0.35
		g += v * 0.65
		b -= v * 0.25
	}
	if desertW > 0.05 {
		v := (microVar - 0.5) * 18.0 * desertW
		r += v * 0.80
		g += v * 0.55
		b += v * 0.15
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
	waterMask []uint8 // 0 = dry land, 1 = ocean, 2 = inland lake
	covBuf    []uint8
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
	// Collect all triangles covering this tile (including wrapped +/-180° antimeridian bands!).
	qds := m.TriQuadTree.FindPointsInRect(geoquad.Rect{
		MinLat: la1Margin,
		MaxLat: la2Margin,
		MinLon: math.Max(-180, lo1Margin),
		MaxLon: math.Min(180, lo2Margin),
	})
	if lo1Margin < -180 {
		extra := m.TriQuadTree.FindPointsInRect(geoquad.Rect{
			MinLat: la1Margin,
			MaxLat: la2Margin,
			MinLon: lo1Margin + 360,
			MaxLon: 180,
		})
		qds = append(qds, extra...)
	}
	if lo2Margin > 180 {
		extra := m.TriQuadTree.FindPointsInRect(geoquad.Rect{
			MinLat: la1Margin,
			MaxLat: la2Margin,
			MinLon: -180,
			MaxLon: lo2Margin - 360,
		})
		qds = append(qds, extra...)
	}
	if len(qds) == 0 {
		return nil
	}

	elevs := m.Elevation.GetValues()
	moists := m.Moisture.GetValues()
	maxMois := m.Moisture.Max
	if maxMois <= 1e-6 {
		maxMois = 1.0
	}
	maxElev := m.Elevation.Max
	if maxElev <= 1e-6 {
		maxElev = 1.0
	}
	minElev := m.Elevation.Min
	if minElev >= -1e-6 {
		minElev = -1.0
	}

	const N = reliefSize * reliefSize
	posElevBuf := make([]float64, N)
	negElevBuf := make([]float64, N)
	landMaskBuf := make([]float64, N)
	waterBuf := make([]float64, N)
	tempBuf := make([]float64, N)
	moistBuf := make([]float64, N)
	rBuf := make([]float64, N)
	gBuf := make([]float64, N)
	bBuf := make([]float64, N)
	covBuf := make([]uint8, N)

	categorical := isCategoricalDisplayMode(displayMode)
	isDefault := displayMode == DisplayModeDefault

	// Precompute vertex colors & climate fields on demand per unique region in this tile.
	regColorCache := make(map[int][3]float64, len(qds))
	regTempCache := make(map[int]float64, len(qds))
	getRegTemp := func(regID int) float64 {
		if t, ok := regTempCache[regID]; ok {
			return t
		}
		t := m.GetRegTemperature(regID)
		regTempCache[regID] = t
		return t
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

	worldPx := float64(sizeFromZoom(zoom))
	tileCenterLon := 0.5 * (lo1 + lo2)
	outR := make([]int, 0, 3)
	seenTri := make(map[int]bool, len(qds))

	// Rasterize each triangle into the 260x260 padded elevation & color buffers.
	for _, qd := range qds {
		triIdx := qd.Data.(int)
		if seenTri[triIdx] {
			continue
		}
		seenTri[triIdx] = true

		triLat := m.TriLatLon[triIdx][0]
		triLon := m.TriLatLon[triIdx][1]
		if triLat < la1Margin || triLat > la2Margin {
			continue
		}

		// Wrap triangle centroid cleanly into the tile's longitude neighborhood (fixes +/-180° seam!).
		adjTriLon := triLon
		if adjTriLon-tileCenterLon > 180 {
			adjTriLon -= 360
		} else if adjTriLon-tileCenterLon < -180 {
			adjTriLon += 360
		}
		if adjTriLon < lo1Margin || adjTriLon > lo2Margin {
			continue
		}

		regs := m.T_circulate_r(outR[:0], triIdx)
		if len(regs) != 3 {
			continue
		}

		var pxV [3][2]float64
		valid := true
		for j := 0; j < 3; j++ {
			rID := regs[j]
			rLat := m.LatLon[rID][0]
			rLon := m.LatLon[rID][1]
			// Unwrap each vertex relative to adjTriLon so antimeridian-straddling triangles stay intact!
			if rLon-adjTriLon > 180 {
				rLon -= 360
			} else if rLon-adjTriLon < -180 {
				rLon += 360
			}
			px, py := latLonToPixels(rLat, rLon, zoom)
			px -= dx
			py -= dy2
			if px > worldPx*0.5 {
				px -= worldPx
			} else if px < -worldPx*0.5 {
				px += worldPx
			}
			if px < -1200 || px > 1200 || py < -1200 || py > 1200 {
				valid = false
				break
			}
			pxV[j] = [2]float64{px, py}
		}
		if !valid {
			continue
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
			continue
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

		denom := (y1-y2)*(x0-x2) + (x2-x1)*(y0-y2)
		if math.Abs(denom) < 1e-8 {
			continue
		}
		invDenom := 1.0 / denom

		e0, e1, e2 := elevs[regs[0]], elevs[regs[1]], elevs[regs[2]]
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
			if m.Waterpool[regs[0]] > 0 && e0 > 0 {
				lk0 = 1
			}
			if m.Waterpool[regs[1]] > 0 && e1 > 0 {
				lk1 = 1
			}
			if m.Waterpool[regs[2]] > 0 && e2 > 0 {
				lk2 = 1
			}
		}

		var c0, c1, c2 [3]float64
		var t0, t1, t2, m0, m1, m2 float64
		isCoastalTri := (e0 <= 0) != (e1 <= 0) || (e0 <= 0) != (e2 <= 0)
		if isDefault {
			t0, t1, t2 = getRegTemp(regs[0]), getRegTemp(regs[1]), getRegTemp(regs[2])
			m0 = clamp01(moists[regs[0]] / maxMois)
			m1 = clamp01(moists[regs[1]] / maxMois)
			m2 = clamp01(moists[regs[2]] / maxMois)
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
			c0, c1, c2 = getRegRGB(regs[0]), getRegRGB(regs[1]), getRegRGB(regs[2])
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

	// Precompute per-pixel spherical coordinates, organic domain-warped biomes,
	// 3D ridged mountain micro-relief, and zoom-scaled biome bump maps!
	detailH := make([]float64, N)
	shadeH := make([]float64, N)
	ridgeBuf := make([]float64, N)
	latBuf := make([]float64, N)
	desertWBuf := make([]float64, N)
	forestWBuf := make([]float64, N)
	bumpValBuf := make([]float64, N)
	signedCoastBuf := make([]float64, N)
	waterMask := make([]uint8, N) // 0 = dry land, 1 = ocean, 2 = inland lake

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

	// Scale finite-difference gradient inversely with meters-per-pixel (proportional to 2^(0.62*zoom))
	// so mountains cast crisp, sculptural alpine ridges at EVERY zoom level!
	zZoom := math.Min(float64(zoom), 7)
	reliefScale := (9.5 * math.Pow(2.0, zZoom*0.62)) / maxElev
	seaReliefScale := (1.4 * math.Pow(2.0, zZoom*0.38)) / math.Max(-minElev, 1e-4)
	// Calibrate procedural micro-bump height in screen-normal units so forest canopies & sand dunes
	// stay crisp and natural at every zoom level (subtle macro feel at z=2, rich canopy/dunes at z=4..7)!
	bumpUnit := 1.0 / reliefScale
	bumpVis := smoothstep(1.6, 3.8, float64(zoom))

	// Precompute exact per-row latitude and per-column longitude for this Mercator tile.
	var rowLat [reliefSize]float64
	var colLon [reliefSize]float64
	tOriginX := float64(xTile * tileSize)
	tNorthY := float64((yTile + 1) * tileSize)
	for py := 0; py < reliefSize; py++ {
		lat, _ := merc256.PixelsToLatLon(tOriginX, tNorthY-(float64(py-reliefPad)+0.5), zoom)
		rowLat[py] = lat
	}
	for px := 0; px < reliefSize; px++ {
		_, lon := merc256.PixelsToLatLon(tOriginX+float64(px-reliefPad)+0.5, tNorthY, zoom)
		colLon[px] = lon
	}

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
			lonRad := colLon[px] * math.Pi / 180.0
			sx := cosLat * math.Cos(lonRad)
			sy := cosLat * math.Sin(lonRad)
			sz := sinLat

			// Evaluate symmetric, fractal coastline mask:
			// - Pure land triangles (lm=1) are guaranteed land (signedCoast >= +0.27).
			// - Pure ocean triangles (lm=0) are guaranteed ocean (signedCoast <= -0.27).
			// - Coastal triangles get organic 3D fractal bays/headlands bounded to +/-0.23
			//   so NO land vertex (city) can EVER be drowned and NO ocean vertex turns to land!
			lm := landMaskBuf[idx]
			var signedCoast float64
			if lm >= 0.9999 {
				signedCoast = 0.5
			} else if lm <= 0.0001 {
				signedCoast = -0.5
			} else {
				wobble := fbm3D(sx, sy, sz, seed32^0x5c3a7, coastOct, coastFreq) * 0.34
				if wobble > 0.23 {
					wobble = 0.23
				} else if wobble < -0.23 {
					wobble = -0.23
				}
				signedCoast = (lm - 0.5) + wobble
			}
			signedCoastBuf[idx] = signedCoast

			if signedCoast > 0 {
				// C1-smooth coastal ramp: 0 at exact fractal shoreline, 1.0 by signedCoast >= 0.25
				// (which is strictly inside coastal triangles since interior edges have signedCoast >= 0.27!).
				coastFade := smoothstep(0.0, 0.25, signedCoast)
				baseE := posElevBuf[idx] * coastFade
				if baseE < 1e-6*maxElev {
					baseE = 1e-6 * maxElev * math.Max(coastFade, 0.05)
				}
				elevNorm := clamp01(baseE / maxElev)
				rVal := ridgedMountainNoise(sx, sy, sz, seed32^0x3a5f1, octaves, baseFreq)
				hillVal := fbm3D(sx, sy, sz, seed32^0x7b2d3, 3, baseFreq*0.65)
				mtnWeight := smoothstep(0.09, 0.48, elevNorm)
				inlandHill := smoothstep(0.02, 0.14, elevNorm)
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
					// multi-octave 3D spherical noise + altitude lapse rate of carved ridges/valleys!
					warpM := fbm3D(sx, sy, sz, seed32^0x6d4b, 4, 22.0) * 0.16
					warpT := fbm3D(sx, sy, sz, seed32^0x1f83, 3, 18.0) * 3.4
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
							// Crown bump height (~1.45 screen-normal units) creates unmistakable billowy treetops!
							microBump += (canopy - 0.45) * 1.65 * bio.forestW * bumpVis
							bumpValBuf[idx] += (canopy - 0.48) * bio.forestW * bumpVis
						}
						if bio.desertW > 0.04 {
							dune := sandDuneBump(sx, sy, sz, latDeg, seed32, zoom)
							// Asymmetric wavy erg dunes (~1.35 screen-normal units) cast crisp rippled shadows!
							microBump += dune * 1.40 * bio.desertW * bumpVis
							bumpValBuf[idx] += dune * 0.5 * bio.desertW * bumpVis
						}
						if bio.grassW > 0.15 && zoom >= 4 {
							// Very gentle meadow / steppe grain so open plains feel softly textured, not plastic.
							grain := fastNoise3D(sx*260.0, sy*260.0, sz*260.0, seed32^0x33c1)
							microBump += grain * 0.24 * bio.grassW * bumpVis
						}
						shadeH[idx] = h + microBump*bumpUnit
					}
				}
			} else {
				waterMask[idx] = 1
				seaFade := smoothstep(0.0, 0.25, -signedCoast)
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

	// Eduard Imhof classic cartographic NW sunlight (lower elevation angle ~32° for dramatic mountain cast!).
	lx1, ly1, lz1 := -0.68, -0.58, 0.44
	l1Len := math.Sqrt(lx1*lx1 + ly1*ly1 + lz1*lz1)
	lx1, ly1, lz1 = lx1/l1Len, ly1/l1Len, lz1/l1Len

	lx2, ly2, lz2 := -0.86, 0.24, 0.45
	l2Len := math.Sqrt(lx2*lx2 + ly2*ly2 + lz2*lz2)
	lx2, ly2, lz2 = lx2/l2Len, ly2/l2Len, lz2/l2Len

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
					// Subtle ocean-floor hillshade so trenches & mid-ocean ridges breathe with depth.
					if drawShadows {
						gx := -dhdx * seaReliefScale
						gy := -dhdy * seaReliefScale
						invL := 1.0 / math.Sqrt(gx*gx+gy*gy+1.0)
						ndotl := clamp01((gx*lx1+gy*ly1+lz1)*invL)
						shade := 0.86 + 0.24*ndotl
						r *= shade
						g *= shade
						b *= shade
					}
					// Luminous shallow surf/shelf halo right along the fractal coast!
					shoreSurf := 1.0 - smoothstep(0.0, 0.22, -signedCoastBuf[idx])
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
						// Brighten sunlit treetop crowns / sand crests slightly and deepen canopy gaps / dune troughs!
						r *= 1.0 + bVal*0.18
						g *= 1.0 + bVal*0.20
						b *= 1.0 + bVal*0.12
					}

					// 1. Subtle warm coastal sand/shoreline on low, gentle non-polar beaches.
					if elevNorm < 0.028 && slopeMag < 0.85 && absLat < 62 {
						beachT := (1.0 - elevNorm/0.028) * (1.0 - slopeMag/0.85) * 0.44
						r = lerp64(r, 214, beachT)
						g = lerp64(g, 198, beachT)
						b = lerp64(b, 156, beachT)
					}

					// 2. Exposed Alpine Granite / Slate Rock on steep mountain flanks & high elevations!
					rockElev := smoothstep(0.18, 0.54, elevNorm)
					rockSlope := smoothstep(0.32, 1.45, slopeMag)
					rockT := clamp01(rockElev*0.58 + rockSlope*smoothstep(0.10, 0.28, elevNorm)*0.88)
					if rockT > 0.01 {
						rockTone := 94 + 44*elevNorm + 24*(rVal-0.5)
						rockR := rockTone * 1.04
						rockG := rockTone * 0.99
						rockB := rockTone * 0.94
						r = lerp64(r, rockR, rockT)
						g = lerp64(g, rockG, rockT)
						b = lerp64(b, rockB, rockT)
					}

					// 3. Dynamic Latitude-Aware Alpine Snowline & Glacier Caps!
					snowLine := 0.54 - 0.34*math.Pow(absLat/90.0, 1.35)
					if snowLine < 0.14 {
						snowLine = 0.14
					}
					localSnowLine := snowLine - (rVal-0.42)*0.12
					snowElevT := smoothstep(localSnowLine, localSnowLine+0.20, elevNorm)
					cliffShed := 1.0 - smoothstep(0.95, 2.35, slopeMag)*0.82
					snowT = clamp01(snowElevT * cliffShed)
					if snowT > 0.01 {
						r = lerp64(r, 244, snowT)
						g = lerp64(g, 248, snowT)
						b = lerp64(b, 254, snowT)
					}
				}

				// 4. Eduard Imhof Warm/Cool Multi-Directional Relief + Micro-Bump Shading!
				if drawShadows {
					ndotl1 := clamp01(nx*lx1 + ny*ly1 + nz*lz1)
					ndotl2 := clamp01(nx*lx2 + ny*ly2 + nz*lz2)
					illum := 0.78*ndotl1 + 0.22*ndotl2

					if aspectShading {
						illum = clamp01(0.5 + (illum-0.5)*1.42)
					}

					// Combine macro terrain ruggedness with procedural canopy/dune micro-relief!
					rugged := clamp01(math.Max(slopeMag*0.75, sSlopeMag*0.52))
					ridgeAO := 1.0 + (ridgeBuf[idx]-0.42)*0.20*smoothstep(0.12, 0.48, elevNorm)

					if illum >= 0.48 {
						// Sunward slope: warm golden lift (preserves desert gold & forest emerald!).
						sunAmt := (illum - 0.48) / 0.52 * (0.20 + 0.52*rugged)
						rBase, gBase, bBase := r*ridgeAO, g*ridgeAO, b*ridgeAO
						r = rBase*(1.0+sunAmt*0.24) + sunAmt*10*snowT
						g = gBase*(1.0+sunAmt*0.21) + sunAmt*9*snowT
						b = bBase*(1.0+sunAmt*0.14) + sunAmt*6*snowT
					} else {
						// Biome-harmonized shadows:
						// - Warm burnt-ochre shadow on desert sand dune slip-faces!
						// - Deep emerald-pine shadow between forest canopy crowns!
						// - Glacier-blue shadow on alpine snow!
						// - Cool slate-indigo shadow on exposed mountain rock!
						shAmt := (0.48 - illum) / 0.48 * (0.24 + 0.70*rugged)
						if shAmt > 0.84 {
							shAmt = 0.84
						}
						shR, shG, shB := 24.0, 38.0, 72.0
						if desW > 0.05 && snowT < 0.2 {
							// Warm Sahara dune shadow (ochre-sienna, never muddy blue!)
							shR = lerp64(shR, 128, desW*0.85)
							shG = lerp64(shG, 88, desW*0.85)
							shB = lerp64(shB, 46, desW*0.85)
						}
						if forW > 0.05 && snowT < 0.2 {
							// Deep pine-emerald forest canopy crevice shadow!
							shR = lerp64(shR, 14, forW*0.75)
							shG = lerp64(shG, 44, forW*0.75)
							shB = lerp64(shB, 28, forW*0.75)
						}
						shR = lerp64(shR, 92, snowT)
						shG = lerp64(shG, 128, snowT)
						shB = lerp64(shB, 184, snowT)

						r = lerp64(r*ridgeAO, shR, shAmt*0.76)
						g = lerp64(g*ridgeAO, shG, shAmt*0.72)
						b = lerp64(b*ridgeAO, shB, shAmt*0.64)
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
		waterMask: waterMask,
		covBuf:    covBuf,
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
// 3. ENHANCED MEANDERING, TAPERED, MULTI-PASS RIVER RENDERER
// =============================================================================

type riverPt struct {
	x, y       float64
	fluxNorm   float64 // 0..1 normalized flux at this point
	slopeNorm  float64 // 0..1 local steepness (flat -> more meandering!)
	isMouth    bool    // true at exact coastline/lake intercept
}

// riverFluxLimitForZoom returns a hydrologically clean fraction of maxFlux so
// low zooms show major continental arteries and high zooms reveal organic tributaries
// without ever flooding hillsides with hundreds of tiny parallel 2-cell rain trickles.
func riverFluxLimitForZoom(zoom int) float64 {
	switch {
	case zoom <= 2:
		return 0.032
	case zoom == 3:
		return 0.018
	case zoom == 4:
		return 0.011
	case zoom == 5:
		return 0.0075
	case zoom == 6:
		return 0.0055
	default:
		return 0.0040
	}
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
	rivers := m.GetRiversInLatLonBB(riverFluxLimitForZoom(zoom), la1Margin, lo1Margin, la2Margin, lo2Margin)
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

	gc.SetLineCap(draw2d.RoundCap)
	gc.SetLineJoin(draw2d.RoundJoin)

	zoomScale := 0.85 + 0.24*math.Min(float64(zoom), 7)
	worldPx := float64(sizeFromZoom(zoom))
	tileCenterLon := 0.5 * (lo1 + lo2)

	projectPt := func(rLat, rLon float64) (float64, float64) {
		adjLon := rLon
		if adjLon-tileCenterLon > 180 {
			adjLon -= 360
		} else if adjLon-tileCenterLon < -180 {
			adjLon += 360
		}
		px, py := latLonToPixels(rLat, adjLon, zoom)
		px -= dx
		py -= dy2
		if px > worldPx*0.5 {
			px -= worldPx
		} else if px < -worldPx*0.5 {
			px += worldPx
		}
		return px, py
	}

	isWaterReg := func(reg int) bool {
		return elevs[reg] <= 0 || (drawLakes && m.Waterpool[reg] > 0)
	}

	for _, river := range rivers {
		if len(river) < 2 {
			continue
		}
		// Filter out tiny 2-node hillside runoff stubs unless they carry substantial coastal flux!
		if len(river) < 3 {
			peakF := 0.0
			for _, r := range river {
				if fn := flux[r] / maxFlux; fn > peakF {
					peakF = fn
				}
			}
			if peakF < 0.025 {
				continue
			}
		}

		// Split river into contiguous above-water pixel chains (handling +/-180° seamlessly!).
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
			rLat, rLon := m.LatLon[reg][0], m.LatLon[reg][1]
			px, py := projectPt(rLat, rLon)
			fNorm := clamp01(flux[reg] / maxFlux)

			var slopeNorm float64
			if i > 0 {
				prev := river[i-1]
				prevLat, prevLon := m.LatLon[prev][0], m.LatLon[prev][1]
				ppx, ppy := projectPt(prevLat, prevLon)
				// Guard against any pathological world-spanning wrap jump.
				if math.Hypot(px-ppx, py-ppy) > worldPx*0.4 {
					flushChain()
				}
				dElev := math.Abs(elevs[prev]-elevs[reg]) / maxElev
				dLon := rLon - prevLon
				if dLon > 180 {
					dLon -= 360
				} else if dLon < -180 {
					dLon += 360
				}
				dDeg := math.Hypot(rLat-prevLat, dLon)
				if dDeg > 1e-5 {
					slopeNorm = clamp01((dElev / dDeg) * 14.0)
				}
			}

			curWater := isWaterReg(reg)
			if i == 0 {
				if !curWater {
					cur = append(cur, riverPt{x: px, y: py, fluxNorm: fNorm, slopeNorm: slopeNorm})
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
						fluxNorm:  math.Max(last.fluxNorm, fNorm),
						slopeNorm: slopeNorm,
						isMouth:   true,
					})
				}
				flushChain()
				continue
			}

			if !curWater && prevWater {
				prevLat, prevLon := m.LatLon[prev][0], m.LatLon[prev][1]
				ppx, ppy := projectPt(prevLat, prevLon)
				ratio := 0.5
				if surf != nil {
					ratio = 0.85
				}
				cur = append(cur, riverPt{
					x: lerp64(px, ppx, ratio), y: lerp64(py, ppy, ratio),
					fluxNorm:  fNorm,
					slopeNorm: slopeNorm,
				})
				cur = append(cur, riverPt{x: px, y: py, fluxNorm: fNorm, slopeNorm: slopeNorm})
				continue
			}

			cur = append(cur, riverPt{x: px, y: py, fluxNorm: fNorm, slopeNorm: slopeNorm})
		}
		flushChain()

		// Subdivide each chain with Catmull-Rom splines + slope-adaptive organic meanders!
		// Seed meandering strictly from world-invariant source region ID (river[0]) so adjacent tiles match seamlessly!
		phaseSeed := float64((river[0]*137+int(m.Seed&0xff))%360) * math.Pi / 180.0
		for _, chain := range chains {
			smoothPts := smoothAndMeanderRiver(chain, zoom, phaseSeed)
			if len(smoothPts) < 2 {
				continue
			}

			// Pre-clip every smoothed segment strictly to rendered land so NO stroke ever paints over water!
			type clippedSeg struct {
				a, b riverPt
				w    float64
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
				w := zoomScale * (0.55 + 3.45*math.Pow(fAvg, 0.42))
				if ca.isMouth || cb.isMouth {
					w *= 1.32
				}
				if w < 0.70 {
					w = 0.70
				}
				if w > 8.5 {
					w = 8.5
				}
				segs = append(segs, clippedSeg{a: ca, b: cb, w: w})
			}
			if len(segs) == 0 {
				continue
			}

			// PASS 1: Soft dark bank / valley halo (anchors the river cleanly into the terrain!).
			for _, s := range segs {
				gc.SetLineWidth(s.w + 1.45)
				gc.SetStrokeColor(color.NRGBA{R: 16, G: 48, B: 78, A: 95})
				gc.BeginPath()
				gc.MoveTo(s.a.x, s.a.y)
				gc.LineTo(s.b.x, s.b.y)
				gc.Stroke()
			}

			// PASS 2: Rich cartographic river water core (bright alpine blue -> deep majestic lowland blue!).
			for _, s := range segs {
				fAvg := (s.a.fluxNorm + s.b.fluxNorm) * 0.5
				rr := clampU8(lerp64(64, 30, math.Pow(fAvg, 0.45)))
				rg := clampU8(lerp64(142, 98, math.Pow(fAvg, 0.45)))
				rb := clampU8(lerp64(188, 158, math.Pow(fAvg, 0.45)))
				gc.SetLineWidth(s.w)
				gc.SetStrokeColor(color.NRGBA{R: rr, G: rg, B: rb, A: 242})
				gc.BeginPath()
				gc.MoveTo(s.a.x, s.a.y)
				gc.LineTo(s.b.x, s.b.y)
				gc.Stroke()
			}

			// PASS 3: Delicate sunlit water specular thread along wider rivers!
			for _, s := range segs {
				if s.w < 1.9 {
					continue
				}
				gc.SetLineWidth(s.w * 0.32)
				gc.SetStrokeColor(color.NRGBA{R: 168, G: 222, B: 248, A: 120})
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

// smoothAndMeanderRiver subdivides a polygonal river chain via Catmull-Rom splines
// and adds deterministic, slope-adaptive lowland meandering (straight mountain torrents,
// winding floodplain rivers!).
func smoothAndMeanderRiver(pts []riverPt, zoom int, phaseSeed float64) []riverPt {
	n := len(pts)
	if n < 2 {
		return pts
	}
	subdivs := 4
	if zoom >= 4 {
		subdivs = 6
	}

	out := make([]riverPt, 0, (n-1)*subdivs+1)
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
		// Perpendicular unit vector for organic floodplain meandering.
		perpX := -segDy / segLen
		perpY := segDx / segLen
		// Flat floodplains wind in graceful S-bends; steep mountain streams still get natural rocky-gorge bends
		// so runoff streams never look like straight parallel ruler lines!
		flatness := 1.0 - clamp01((p1.slopeNorm+p2.slopeNorm)*0.5)
		meanderAmp := (0.28 + 0.72*flatness) * math.Min(segLen*0.20, 6.0)

		for s := 1; s <= subdivs; s++ {
			t := float64(s) / float64(subdivs)
			x := catmullRom(p0.x, p1.x, p2.x, p3.x, t)
			y := catmullRom(p0.y, p1.y, p2.y, p3.y, t)

			// Smoothly taper meander displacement to 0 at segment endpoints so joins stay seamless!
			if meanderAmp > 0.15 && s < subdivs {
				env := math.Sin(math.Pi * t)
				wave := math.Sin(phaseSeed + float64(i)*1.9 + t*math.Pi*2.0)
				disp := meanderAmp * env * wave
				x += perpX * disp
				y += perpY * disp
			}

			out = append(out, riverPt{
				x:         x,
				y:         y,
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
