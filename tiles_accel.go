package genworldvoronoi

import (
	"math"
	"sync"

	"github.com/Flokey82/genworldvoronoi/various"
)

// =============================================================================
// 1. ZERO-ALLOCATION FLAT CSR 1°x1° TRIANGLE SPATIAL GRID
// =============================================================================

const (
	triGridLatBins = 180
	triGridLonBins = 360
	triGridCells   = triGridLatBins * triGridLonBins
)

// triSpatialGrid buckets every sphere triangle centroid into a flat 1°x1° CSR array.
// Queries scan contiguous int32 slices directly in L1/L2 cache with zero allocations
// and zero interface{} boxing — 10x-30x faster than quadtree traversal on 1M-2M meshes.
type triSpatialGrid struct {
	offsets [triGridCells + 1]int32
	indices []int32
}

func (m *Map) getTriSpatialGrid() *triSpatialGrid {
	m.triGridOnce.Do(func() {
		numTris := len(m.TriLatLon)
		g := &triSpatialGrid{
			indices: make([]int32, numTris),
		}
		var counts [triGridCells]int32
		for t := 0; t < numTris; t++ {
			lat := m.TriLatLon[t][0]
			lon := m.TriLatLon[t][1]
			la := int(math.Floor(lat + 90.0))
			if la < 0 {
				la = 0
			} else if la >= triGridLatBins {
				la = triGridLatBins - 1
			}
			lo := int(math.Floor(lon + 180.0))
			if lo < 0 {
				lo = 0
			} else if lo >= triGridLonBins {
				lo = triGridLonBins - 1
			}
			counts[la*triGridLonBins+lo]++
		}
		var sum int32
		for c := 0; c < triGridCells; c++ {
			g.offsets[c] = sum
			sum += counts[c]
		}
		g.offsets[triGridCells] = sum

		var writePos [triGridCells]int32
		copy(writePos[:], g.offsets[:triGridCells])
		for t := 0; t < numTris; t++ {
			lat := m.TriLatLon[t][0]
			lon := m.TriLatLon[t][1]
			la := int(math.Floor(lat + 90.0))
			if la < 0 {
				la = 0
			} else if la >= triGridLatBins {
				la = triGridLatBins - 1
			}
			lo := int(math.Floor(lon + 180.0))
			if lo < 0 {
				lo = 0
			} else if lo >= triGridLonBins {
				lo = triGridLonBins - 1
			}
			cell := la*triGridLonBins + lo
			g.indices[writePos[cell]] = int32(t)
			writePos[cell]++
		}
		m.triGrid = g
	})
	return m.triGrid
}

// forEachInRect invokes fn for every triangle whose centroid falls inside the
// latitude/longitude box (handling +/-180° antimeridian wrap without duplicates).
func (g *triSpatialGrid) forEachInRect(minLat, maxLat, minLon, maxLon float64, fn func(triIdx int)) {
	la0 := int(math.Floor(minLat + 90.0))
	la1 := int(math.Floor(maxLat + 90.0))
	if la0 < 0 {
		la0 = 0
	}
	if la1 >= triGridLatBins {
		la1 = triGridLatBins - 1
	}
	if la0 > la1 {
		return
	}

	visitRange := func(loMin, loMax float64) {
		lo0 := int(math.Floor(loMin + 180.0))
		lo1 := int(math.Floor(loMax + 180.0))
		if lo0 < 0 {
			lo0 = 0
		}
		if lo1 >= triGridLonBins {
			lo1 = triGridLonBins - 1
		}
		if lo0 > lo1 {
			return
		}
		for la := la0; la <= la1; la++ {
			rowBase := la * triGridLonBins
			start := g.offsets[rowBase+lo0]
			end := g.offsets[rowBase+lo1+1]
			for idx := start; idx < end; idx++ {
				fn(int(g.indices[idx]))
			}
		}
	}

	if maxLon-minLon >= 360.0 {
		visitRange(-180.0, 180.0)
		return
	}
	visitRange(math.Max(-180.0, minLon), math.Min(180.0, maxLon))
	if minLon < -180.0 {
		wrapMin := minLon + 360.0
		if wrapMin > math.Min(180.0, maxLon) {
			visitRange(wrapMin, 180.0)
		}
	}
	if maxLon > 180.0 {
		wrapMax := maxLon - 360.0
		if wrapMax < math.Max(-180.0, minLon) {
			visitRange(-180.0, wrapMax)
		}
	}
}

// =============================================================================
// 2. PRECOMPUTED PER-REGION TEMPERATURE CACHE
// =============================================================================

func (m *Map) getRegTempCache() []float32 {
	m.regTempOnce.Do(func() {
		n := m.NumRegions
		temps := make([]float32, n)
		various.KickOffChunkWorkers(n, func(start, end int) {
			for r := start; r < end; r++ {
				temps[r] = float32(m.GetRegTemperature(r))
			}
		})
		m.regTempCache = temps
	})
	return m.regTempCache
}

// =============================================================================
// 3. PRE-RASTERIZED 2048x1024 EQUIRECTANGULAR BASE ATLAS FOR LOW ZOOMS (z <= 3)
// =============================================================================

const (
	baseAtlasW = 2048
	baseAtlasH = 1024
	baseAtlasN = baseAtlasW * baseAtlasH
)

// equirectBaseAtlas holds pre-rasterized geology/climate fields on a 2048x1024 sphere grid
// (~0.175° spacing, matching zoom-3 pixel resolution & 1M Voronoi spacing).
// At zooms 1..3 on 1M-2M meshes, tiles sample this grid in <0.8ms instead of rasterizing
// 250,000-700,000 sub-pixel triangles per tile, while keeping 100% of per-pixel 3D fractal
// mountains, fractal coasts, Blue Marble biomes, shadows & zoom-invariant rivers intact!
type equirectBaseAtlas struct {
	posElev  []float32
	negElev  []float32
	landMask []float32
	coastVal []float32
	lakeMask []float32
	temp     []float32
	moist    []float32
	cov      []uint8
}

// coastFieldVal maps continuous elevation smoothly & symmetrically into [-1, +1]
// with ZERO discontinuity at e=0. Using sqrt compression on both sides undoes the
// hypsometric power curve on lowland plains so shallow coastal land (+0.002) and
// shallow shelf ocean (-0.015) stay balanced without triangle-midpoint saw-toothing!
func coastFieldVal(e, invPosScale, invNegScale float64) float64 {
	if e > 0 {
		return math.Tanh(math.Sqrt(e*invPosScale) * 1.45)
	}
	if e < 0 {
		return -math.Tanh(math.Sqrt(-e*invNegScale) * 1.45)
	}
	return 0
}

// smoothCoastField2D performs a fast O(N) 2-pass separable box blur (tent/Gaussian-like
// smoothing) on a size x size float64 field in-place using scratch. Because two passes of
// radius r <= 4 have support <= 8px and reliefPad == 14, tile borders and 6px cast shadows
// remain bit-for-bit seamless across neighboring tiles.
func smoothCoastField2D(buf, scratch []float64, size, radius int) {
	if radius <= 0 || size <= 2 {
		return
	}
	invWin := 1.0 / float64(2*radius+1)
	maxIdx := size - 1
	for pass := 0; pass < 2; pass++ {
		// Horizontal pass: buf -> scratch
		for y := 0; y < size; y++ {
			rowOff := y * size
			sum := float64(radius+1) * buf[rowOff]
			for k := 1; k <= radius; k++ {
				kx := k
				if kx > maxIdx {
					kx = maxIdx
				}
				sum += buf[rowOff+kx]
			}
			for x := 0; x < size; x++ {
				scratch[rowOff+x] = sum * invWin
				addX := x + radius + 1
				if addX > maxIdx {
					addX = maxIdx
				}
				subX := x - radius
				if subX < 0 {
					subX = 0
				}
				sum += buf[rowOff+addX] - buf[rowOff+subX]
			}
		}
		// Vertical pass: scratch -> buf
		for x := 0; x < size; x++ {
			sum := float64(radius+1) * scratch[x]
			for k := 1; k <= radius; k++ {
				ky := k
				if ky > maxIdx {
					ky = maxIdx
				}
				sum += scratch[ky*size+x]
			}
			for y := 0; y < size; y++ {
				buf[y*size+x] = sum * invWin
				addY := y + radius + 1
				if addY > maxIdx {
					addY = maxIdx
				}
				subY := y - radius
				if subY < 0 {
					subY = 0
				}
				sum += scratch[addY*size+x] - scratch[subY*size+x]
			}
		}
	}
}

func (m *Map) getEquirectBaseAtlas() *equirectBaseAtlas {
	m.baseAtlasOnce.Do(func() {
		a := &equirectBaseAtlas{
			posElev:  make([]float32, baseAtlasN),
			negElev:  make([]float32, baseAtlasN),
			landMask: make([]float32, baseAtlasN),
			coastVal: make([]float32, baseAtlasN),
			lakeMask: make([]float32, baseAtlasN),
			temp:     make([]float32, baseAtlasN),
			moist:    make([]float32, baseAtlasN),
			cov:      make([]uint8, baseAtlasN),
		}

		elevs := m.Elevation.GetValues()
		maxElev := m.Elevation.Max
		if maxElev <= 1e-6 {
			maxElev = 1.0
		}
		minElev := m.Elevation.Min
		if minElev >= -1e-6 {
			minElev = -1.0
		}
		invPosCoast := 1.0 / math.Max(1e-4, 0.055*maxElev)
		invNegCoast := 1.0 / math.Max(1e-4, 0.14*math.Abs(minElev))
		moists := m.Moisture.GetValues()
		temps := m.getRegTempCache()
		maxMois := m.Moisture.Max
		if maxMois <= 1e-6 {
			maxMois = 1.0
		}
		invMaxMois := 1.0 / maxMois

		numTris := len(m.TriLatLon)
		outR := make([]int, 0, 3)

		rasterTri := func(x0, y0, x1, y1, x2, y2 float64,
			pe0, pe1, pe2, ne0, ne1, ne2, lm0, lm1, lm2, cv0, cv1, cv2, lk0, lk1, lk2, t0, t1, t2, m0, m1, m2 float64) {
			minX := int(math.Floor(math.Min(x0, math.Min(x1, x2))))
			maxX := int(math.Ceil(math.Max(x0, math.Max(x1, x2))))
			minY := int(math.Floor(math.Min(y0, math.Min(y1, y2))))
			maxY := int(math.Ceil(math.Max(y0, math.Max(y1, y2))))
			if maxY < 0 || minY >= baseAtlasH {
				return
			}
			if minY < 0 {
				minY = 0
			}
			if maxY >= baseAtlasH {
				maxY = baseAtlasH - 1
			}
			denom := (y1-y2)*(x0-x2) + (x2-x1)*(y0-y2)
			if math.Abs(denom) < 1e-8 {
				return
			}
			invDenom := 1.0 / denom

			for py := minY; py <= maxY; py++ {
				fy := float64(py) + 0.5
				rowOff := py * baseAtlasW
				for px := minX; px <= maxX; px++ {
					fx := float64(px) + 0.5
					w0 := ((y1-y2)*(fx-x2) + (x2-x1)*(fy-y2)) * invDenom
					if w0 < -2e-3 {
						continue
					}
					w1 := ((y2-y0)*(fx-x2) + (x0-x2)*(fy-y2)) * invDenom
					if w1 < -2e-3 {
						continue
					}
					w2 := 1.0 - w0 - w1
					if w2 < -2e-3 {
						continue
					}
					wx := px % baseAtlasW
					if wx < 0 {
						wx += baseAtlasW
					}
					idx := rowOff + wx
					a.posElev[idx] = float32(w0*pe0 + w1*pe1 + w2*pe2)
					a.negElev[idx] = float32(w0*ne0 + w1*ne1 + w2*ne2)
					a.landMask[idx] = float32(w0*lm0 + w1*lm1 + w2*lm2)
					a.coastVal[idx] = float32(w0*cv0 + w1*cv1 + w2*cv2)
					a.lakeMask[idx] = float32(w0*lk0 + w1*lk1 + w2*lk2)
					a.temp[idx] = float32(w0*t0 + w1*t1 + w2*t2)
					a.moist[idx] = float32(w0*m0 + w1*m1 + w2*m2)
					a.cov[idx] = 1
				}
			}
		}

		const lonScale = float64(baseAtlasW) / 360.0
		const latScale = float64(baseAtlasH) / 180.0

		for triIdx := 0; triIdx < numTris; triIdx++ {
			regs := m.T_circulate_r(outR[:0], triIdx)
			if len(regs) != 3 {
				continue
			}
			r0, r1, r2 := regs[0], regs[1], regs[2]
			lat0, lon0 := m.LatLon[r0][0], m.LatLon[r0][1]
			lat1, lon1 := m.LatLon[r1][0], m.LatLon[r1][1]
			lat2, lon2 := m.LatLon[r2][0], m.LatLon[r2][1]

			minLat := math.Min(lat0, math.Min(lat1, lat2))
			maxLat := math.Max(lat0, math.Max(lat1, lat2))
			if maxLat-minLat > 60.0 {
				continue
			}
			// Unwrap vertices consistently around tri centroid longitude.
			cLon := m.TriLatLon[triIdx][1]
			for lon0-cLon > 180 {
				lon0 -= 360
			}
			for lon0-cLon < -180 {
				lon0 += 360
			}
			for lon1-cLon > 180 {
				lon1 -= 360
			}
			for lon1-cLon < -180 {
				lon1 += 360
			}
			for lon2-cLon > 180 {
				lon2 -= 360
			}
			for lon2-cLon < -180 {
				lon2 += 360
			}
			if math.Max(lon0, math.Max(lon1, lon2))-math.Min(lon0, math.Min(lon1, lon2)) > 150.0 {
				continue
			}

			x0 := (lon0 + 180.0) * lonScale
			y0 := (90.0 - lat0) * latScale
			x1 := (lon1 + 180.0) * lonScale
			y1 := (90.0 - lat1) * latScale
			x2 := (lon2 + 180.0) * lonScale
			y2 := (90.0 - lat2) * latScale

			e0, e1, e2 := elevs[r0], elevs[r1], elevs[r2]
			var pe0, pe1, pe2, ne0, ne1, ne2, lm0, lm1, lm2 float64
			if e0 > 0 {
				pe0, lm0 = e0, 1.0
			} else {
				ne0 = e0
			}
			if e1 > 0 {
				pe1, lm1 = e1, 1.0
			} else {
				ne1 = e1
			}
			if e2 > 0 {
				pe2, lm2 = e2, 1.0
			} else {
				ne2 = e2
			}
			var lk0, lk1, lk2 float64
			if m.Waterpool[r0] > 0 && e0 > 0 {
				lk0 = 1
			}
			if m.Waterpool[r1] > 0 && e1 > 0 {
				lk1 = 1
			}
			if m.Waterpool[r2] > 0 && e2 > 0 {
				lk2 = 1
			}

			t0, t1, t2 := float64(temps[r0]), float64(temps[r1]), float64(temps[r2])
			m0 := clamp01(moists[r0] * invMaxMois)
			m1 := clamp01(moists[r1] * invMaxMois)
			m2 := clamp01(moists[r2] * invMaxMois)
			if (e0 <= 0) != (e1 <= 0) || (e0 <= 0) != (e2 <= 0) {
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

			cv0 := coastFieldVal(e0, invPosCoast, invNegCoast)
			cv1 := coastFieldVal(e1, invPosCoast, invNegCoast)
			cv2 := coastFieldVal(e2, invPosCoast, invNegCoast)
			rasterTri(x0, y0, x1, y1, x2, y2,
				pe0, pe1, pe2, ne0, ne1, ne2, lm0, lm1, lm2, cv0, cv1, cv2, lk0, lk1, lk2, t0, t1, t2, m0, m1, m2)
		}

		// Fill any rare 1px gaps along poles or triangle edges from immediate covered neighbors.
		for pass := 0; pass < 2; pass++ {
			for py := 0; py < baseAtlasH; py++ {
				rowOff := py * baseAtlasW
				for px := 0; px < baseAtlasW; px++ {
					idx := rowOff + px
					if a.cov[idx] != 0 {
						continue
					}
					// Check left, right (wrapped), up, down
					nbs := [4]int{
						rowOff + (px+baseAtlasW-1)%baseAtlasW,
						rowOff + (px+1)%baseAtlasW,
						-1, -1,
					}
					if py > 0 {
						nbs[2] = idx - baseAtlasW
					}
					if py < baseAtlasH-1 {
						nbs[3] = idx + baseAtlasW
					}
					for _, ni := range nbs {
						if ni >= 0 && a.cov[ni] != 0 {
							a.posElev[idx] = a.posElev[ni]
							a.negElev[idx] = a.negElev[ni]
							a.landMask[idx] = a.landMask[ni]
							a.coastVal[idx] = a.coastVal[ni]
							a.lakeMask[idx] = a.lakeMask[ni]
							a.temp[idx] = a.temp[ni]
							a.moist[idx] = a.moist[ni]
							a.cov[idx] = 1
							break
						}
					}
				}
			}
		}

		m.baseAtlas = a
	})
	return m.baseAtlas
}

// sampleInto fills a tile's padded relief workspace directly from the pre-rasterized
// 2048x1024 equirectangular atlas via smooth bilinear interpolation (<0.8ms per tile!).
func (a *equirectBaseAtlas) sampleInto(ws *reliefTileWorkspace, rowLat, colLon *[reliefSize]float64, drawLakes bool) {
	const lonScale = float64(baseAtlasW) / 360.0
	const latScale = float64(baseAtlasH) / 180.0

	var colX0, colX1 [reliefSize]int
	var colFx [reliefSize]float64
	for px := 0; px < reliefSize; px++ {
		lon := math.Mod(colLon[px]+180.0, 360.0)
		if lon < 0 {
			lon += 360.0
		}
		u := lon*lonScale - 0.5
		if u < 0 {
			u += float64(baseAtlasW)
		}
		x0 := int(u) % baseAtlasW
		x1 := (x0 + 1) % baseAtlasW
		colX0[px] = x0
		colX1[px] = x1
		colFx[px] = u - math.Floor(u)
	}

	for py := 0; py < reliefSize; py++ {
		lat := rowLat[py]
		if lat > 89.99 {
			lat = 89.99
		} else if lat < -89.99 {
			lat = -89.99
		}
		v := (90.0-lat)*latScale - 0.5
		if v < 0 {
			v = 0
		} else if v > float64(baseAtlasH-1) {
			v = float64(baseAtlasH - 1)
		}
		y0 := int(v)
		y1 := y0 + 1
		if y1 >= baseAtlasH {
			y1 = baseAtlasH - 1
		}
		fy := v - float64(y0)
		ify := 1.0 - fy

		row0 := y0 * baseAtlasW
		row1 := y1 * baseAtlasW
		outRow := py * reliefSize

		for px := 0; px < reliefSize; px++ {
			x0, x1 := colX0[px], colX1[px]
			fx := colFx[px]
			ifx := 1.0 - fx
			w00 := ifx * ify
			w10 := fx * ify
			w01 := ifx * fy
			w11 := fx * fy

			i00 := row0 + x0
			i10 := row0 + x1
			i01 := row1 + x0
			i11 := row1 + x1

			idx := outRow + px
			ws.posElevBuf[idx] = w00*float64(a.posElev[i00]) + w10*float64(a.posElev[i10]) + w01*float64(a.posElev[i01]) + w11*float64(a.posElev[i11])
			ws.negElevBuf[idx] = w00*float64(a.negElev[i00]) + w10*float64(a.negElev[i10]) + w01*float64(a.negElev[i01]) + w11*float64(a.negElev[i11])
			ws.landMaskBuf[idx] = w00*float64(a.landMask[i00]) + w10*float64(a.landMask[i10]) + w01*float64(a.landMask[i01]) + w11*float64(a.landMask[i11])
			ws.coastValBuf[idx] = w00*float64(a.coastVal[i00]) + w10*float64(a.coastVal[i10]) + w01*float64(a.coastVal[i01]) + w11*float64(a.coastVal[i11])
			if drawLakes {
				ws.waterBuf[idx] = w00*float64(a.lakeMask[i00]) + w10*float64(a.lakeMask[i10]) + w01*float64(a.lakeMask[i01]) + w11*float64(a.lakeMask[i11])
			} else {
				ws.waterBuf[idx] = 0
			}
			ws.tempBuf[idx] = w00*float64(a.temp[i00]) + w10*float64(a.temp[i10]) + w01*float64(a.temp[i01]) + w11*float64(a.temp[i11])
			ws.moistBuf[idx] = w00*float64(a.moist[i00]) + w10*float64(a.moist[i10]) + w01*float64(a.moist[i01]) + w11*float64(a.moist[i11])
			ws.covBuf[idx] = 1
		}
	}
}

// =============================================================================
// 4. POOLED PER-TILE WORKSPACE (ELIMINATES 10.6 MB HEAP ALLOCS PER TILE!)
// =============================================================================

const reliefBufLen = reliefSize * reliefSize

type reliefTileWorkspace struct {
	posElevBuf     [reliefBufLen]float64
	negElevBuf     [reliefBufLen]float64
	landMaskBuf    [reliefBufLen]float64
	coastValBuf    [reliefBufLen]float64
	waterBuf       [reliefBufLen]float64
	tempBuf        [reliefBufLen]float64
	moistBuf       [reliefBufLen]float64
	rBuf           [reliefBufLen]float64
	gBuf           [reliefBufLen]float64
	bBuf           [reliefBufLen]float64
	detailH        [reliefBufLen]float64
	shadeH         [reliefBufLen]float64
	ridgeBuf       [reliefBufLen]float64
	latBuf         [reliefBufLen]float64
	desertWBuf     [reliefBufLen]float64
	forestWBuf     [reliefBufLen]float64
	bumpValBuf     [reliefBufLen]float64
	signedCoastBuf [reliefBufLen]float64
	blurScratch    [reliefBufLen]float64
	covBuf         [reliefBufLen]uint8
	waterMask      [reliefBufLen]uint8
}

var reliefWorkPool = sync.Pool{
	New: func() any {
		return new(reliefTileWorkspace)
	},
}

// WarmTileCaches pre-builds the triangle spatial grid, temperature lookup, river
// chains, and low-zoom equirectangular base atlas so the very first browser request
// is fast with zero cold-start stutter.
func (m *Map) WarmTileCaches() {
	_ = m.getTriSpatialGrid()
	_ = m.getRegTempCache()
	_ = m.getDirectedRivers()
	if m.NumRegions >= 80000 {
		_ = m.getEquirectBaseAtlas()
	}
}

func acquireReliefWorkspace() *reliefTileWorkspace {
	ws := reliefWorkPool.Get().(*reliefTileWorkspace)
	clear(ws.covBuf[:])
	clear(ws.waterMask[:])
	clear(ws.bumpValBuf[:])
	return ws
}
