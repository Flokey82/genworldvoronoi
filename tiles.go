package genworldvoronoi

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"sort"

	"github.com/Flokey82/genbiome"
	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/geoquad"
	"github.com/Flokey82/go_gens/utils"
	"github.com/Flokey82/go_gens/vectors"
	"github.com/davvo/mercator"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/mazznoer/colorgrad"

	civ "github.com/Flokey82/genworldvoronoi/civ2"
	geojson "github.com/paulmach/go.geojson"
)

// Display modes for tile rendering.
const (
	DisplayModeDefault          = 0
	DisplayModeOceanPressure    = 1
	DisplayModeMoisture         = 2
	DisplayModeRainfall         = 3
	DisplayModeFlux             = 4
	DisplayModeCompression      = 5
	DisplayModeEarthquake       = 6
	DisplayModeVolcano          = 7
	DisplayModeRockSlide        = 8
	DisplayModeFlood            = 9
	DisplayModeErosion          = 10
	DisplayModeErosion2         = 11
	DisplayModeSteepness        = 12
	DisplayModeSlope            = 13
	DisplayModeCityStates       = 14
	DisplayModeEmpires          = 15
	DisplayModeCultures         = 16
	DisplayModeReligions        = 17
	DisplayModeSpecies          = 18
	DisplayModePlates           = 19
	DisplayModeElevation        = 20
	DisplayModeAirTemperature   = 21
	DisplayModeOceanTemperature = 22
	DisplayModeInsolation       = 23
	DisplayModePopulation       = 24
	DisplayModeSuitability      = 25
	DisplayModeSoilExhaustion    = 26
	DisplayModeTribes            = 27
	DisplayModeCloudCover        = 28
	DisplayModeEffectiveSunlight = 29
	DisplayModeDrought           = 30
)

// GetTile returns the image of the tile at the given coordinates and zoom level.
func (m *Map) GetTile(x, y, zoom, displayMode, vectorMode int, drawRivers, drawTradeRoutes, drawLakes, drawShadows, aspectShading bool) image.Image {
	// NOTE:
	//
	// For now we don't use the LOD logic until we have figured out how to handle triangles.
	// While regions simply have n*step as their ID, triangles aren't stable as they are
	// generated from the voronoi diagram from scratch. This means their order changes...
	// Which also means we can't easily re-use the pre-computed triangle values from the
	// primary mesh.
	//
	// mesh, step := m.getCoarseForZoom(zoom)
	mesh := m.SphereMesh
	step := 1

	elevs := m.Elevation.GetValues()

	var colorFunc func(int, float64) color.Color
	switch displayMode {
	case DisplayModeCityStates, DisplayModeEmpires, DisplayModeCultures, DisplayModeReligions, DisplayModeSpecies, DisplayModePlates:
		colorGrad := colorgrad.Rainbow()
		terrToColor := make(map[int]int)
		var territory []int
		var terrLen int
		if displayMode == DisplayModeCityStates {
			terr := m.CityStates.Objects
			terrLen = len(terr)
			for i, c := range terr {
				terrToColor[c.ID] = i
			}
			territory = m.CityStates.Regions
		} else if displayMode == DisplayModeEmpires {
			terr := m.Empires.Objects
			terrLen = len(terr)
			for i, c := range terr {
				terrToColor[c.ID] = i
			}
			territory = m.Empires.Regions
		} else if displayMode == DisplayModeCultures {
			terr := m.Cultures.Objects
			terrLen = len(terr)
			for i, c := range terr {
				terrToColor[c.ID] = i
			}
			territory = m.Cultures.Regions
		} else if displayMode == DisplayModeReligions {
			terr := m.Religions.Objects
			terrLen = len(terr)
			for i, c := range terr {
				terrToColor[c.ID] = i
			}
			territory = m.Religions.Regions
		} else if displayMode == DisplayModeSpecies {
			territory = initRegionSlice(m.NumRegions)
			for i, s := range m.Species.Objects {
				for r := range territory {
					if m.Species.ObjectToRegion[s.ID][r] {
						territory[r] = s.ID
						terrToColor[s.ID] = i
					}
				}
			}
			terrLen = len(m.Species.Objects)
		} else {
			terr := m.PlateRegs
			terrLen = len(terr)
			for i, c := range terr {
				terrToColor[c] = i
			}
			territory = m.RegionToPlate
		}

		minElev, maxElev := m.Elevation.Min, m.Elevation.Max
		moists := m.Moisture.GetValues()
		maxMois := m.Moisture.Max
		cols := colorGrad.Colors(uint(terrLen) + 1)
		colorFunc = func(i int, n float64) color.Color {
			// Calculate the color of the region.
			elev := elevs[i]
			val := (elev - minElev) / (maxElev - minElev)

			// If we have a territory, return the color of the territory.
			if territory[i] != -1 {
				terrID := terrToColor[territory[i]]
				return genColor(cols[terrID], math.Pow(val, 1/n))
			}

			// Return blue for water (oceans and lakes).
			if elev <= 0 || (m.Waterpool[i] > 0 && drawLakes) {
				return genBlue(val)
			}

			// Return the biome color for land.
			rLat := m.LatLon[i][0]
			valElev := elev / maxElev
			valMois := moists[i] / maxMois
			return geo.GetWhittakerModBiomeColor(rLat, valElev, valMois, math.Pow(val, 1/n))
		}
	case DisplayModeElevation, DisplayModeAirTemperature, DisplayModeOceanTemperature: // Temperatures and elevation.
		// Create a blue to red color gradient.
		colorGrad := colorgrad.NewGradient()
		colorGrad.HtmlColors(
			"#0000ff",
			"#00ffff",
			"#00ff00",
			"#ffff00",
			"#ff0000",
		)
		cb, err := colorGrad.Build()
		if err != nil {
			cb = colorgrad.Rainbow()
		}

		if displayMode == DisplayModeElevation { // Elevation.
			max := m.Elevation.Max

			// Create the color function.
			colorFunc = func(i int, n float64) color.Color {
				// Calculate the color of the region.
				val := elevs[i] / max
				return genColor(cb.At(val), math.Pow(val, 1/n))
			}
		} else if displayMode == DisplayModeAirTemperature { // Air temperature.
			temp := m.AirTemperature
			minTemp, maxTemp := utils.MinMax(temp)

			// Create the color function.
			colorFunc = func(i int, n float64) color.Color {
				// Calculate the color of the region.
				val := (temp[i] - minTemp) / (maxTemp - minTemp)
				return genColor(cb.At(val), math.Pow(val, 1/n))
			}
		} else if displayMode == DisplayModeOceanTemperature { // Ocean temperature.
			temp := m.OceanTemperature
			minTemp, maxTemp := math.Inf(1), math.Inf(-1)
			for r, t := range temp {
				if elevs[r] <= 0 {
					if t < minTemp {
						minTemp = t
					}
					if t > maxTemp {
						maxTemp = t
					}
				}
			}
			if math.IsInf(minTemp, 1) || maxTemp <= minTemp {
				minTemp, maxTemp = -2.0, 32.0
			}

			// Create the color function.
			colorFunc = func(i int, n float64) color.Color {
				if elevs[i] > 0 {
					return color.NRGBA{R: 52, G: 62, B: 56, A: 255}
				}
				val := (temp[i] - minTemp) / (maxTemp - minTemp)
				return genColor(cb.At(val), math.Pow(val, 1/n))
			}
		}
	case DisplayModeCloudCover:
		// Satellite-style view: terrain/ocean underneath blended with live cloud deck.
		clouds := m.GetLiveCloudCoverSlice()
		maxElevs := m.Elevation.Max
		colorFunc = func(i int, n float64) color.Color {
			elev := elevs[i]
			var baseR, baseG, baseB float64
			if elev <= 0 || (m.Waterpool[i] > 0 && drawLakes) {
				baseR, baseG, baseB = 26, 62, 134
			} else {
				valElev := math.Max(0, math.Min(1, elev/maxElevs))
				bc := m.GetRegWhittakerModBiomeColor(i, 0.72+0.28*valElev)
				baseR, baseG, baseB = float64(bc.R), float64(bc.G), float64(bc.B)
			}
			c := math.Max(0, math.Min(1, clouds[i]))
			alpha := math.Pow(c, 0.85) * 0.92
			return color.NRGBA{
				R: uint8(baseR*(1-alpha) + 250*alpha),
				G: uint8(baseG*(1-alpha) + 252*alpha),
				B: uint8(baseB*(1-alpha) + 255*alpha),
				A: 255,
			}
		}
	case DisplayModeEffectiveSunlight:
		// Cloud-modulated annual sunlight: dark overcast slate -> warm amber -> bright gold.
		sunGrad, err := colorgrad.NewGradient().HtmlColors("#1e293b", "#3b82f6", "#eab308", "#fef08a").Build()
		if err != nil {
			sunGrad = colorgrad.Rainbow()
		}
		sun := m.EffectiveSunlight
		colorFunc = func(i int, n float64) color.Color {
			v := 0.0
			if i < len(sun) {
				v = math.Max(0, math.Min(1, sun[i]))
			}
			r, g, b, _ := sunGrad.At(v).RGBA()
			return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
		}
	case DisplayModeDrought:
		// Active regional drought severity overlaid cleanly on land.
		drought := m.GetDroughtSlice()
		droughtGrad, err := colorgrad.NewGradient().HtmlColors("#2d6a4f", "#d9ed92", "#f59e0b", "#dc2626").Build()
		if err != nil {
			droughtGrad = colorgrad.Rainbow()
		}
		colorFunc = func(i int, n float64) color.Color {
			if elevs[i] <= 0 || (m.Waterpool[i] > 0 && drawLakes) {
				return color.NRGBA{R: 32, G: 68, B: 132, A: 255}
			}
			v := math.Max(0, math.Min(1, drought[i]))
			r, g, b, _ := droughtGrad.At(v).RGBA()
			return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
		}
	default:
		vals := m.Elevation.GetValues()
		if displayMode == DisplayModeOceanPressure {
			vals = m.CalcCurrentPressure(m.RegionToOceanVec)
		} else if displayMode == DisplayModeMoisture {
			vals = m.Moisture.GetValues()
		} else if displayMode == DisplayModeRainfall {
			vals = m.Rainfall.GetValues()
		} else if displayMode == DisplayModeFlux {
			vals = m.Flux.GetValues()
		} else if displayMode == DisplayModeCompression {
			vals = m.Compression
		} else if displayMode == DisplayModeEarthquake {
			vals = m.GetEarthquakeChance()
		} else if displayMode == DisplayModeVolcano {
			vals = m.GetVolcanoEruptionChance()
		} else if displayMode == DisplayModeRockSlide {
			vals = m.GetRockSlideAvalancheChance()
		} else if displayMode == DisplayModeFlood {
			vals = m.GetFloodChance()
		} else if displayMode == DisplayModeErosion {
			vals = m.GetErosionRate()
		} else if displayMode == DisplayModeErosion2 {
			vals = m.GetErosionRate2()
		} else if displayMode == DisplayModeSteepness {
			vals = m.GetSteepness()
		} else if displayMode == DisplayModeSlope {
			vals = m.GetSlope()
		} else if displayMode == DisplayModeInsolation {
			vals = m.Geo.AvgInsolation
		} else if displayMode == DisplayModePopulation { // Population.
			vals = make([]float64, m.NumRegions)
			for i, pop := range m.Population {
				if pop <= 0 {
					vals[i] = 0
				} else {
					vals[i] = float64(pop)
				}
			}
		} else if displayMode == DisplayModeSuitability {
			vals = make([]float64, m.NumRegions)
			copy(vals, m.Suitability)
		} else if displayMode == DisplayModeSoilExhaustion {
			vals = make([]float64, m.NumRegions)
			copy(vals, m.SoilExhaustion)
		} else if displayMode == DisplayModeTribes { // Tribes.
			vals = make([]float64, m.NumRegions)
			for _, tribe := range m.Tribes.Objects {
				vals[tribe.RegionID] = float64(tribe.Population)
				if tribe.Path != nil {
					for _, p := range tribe.Path.Steps {
						vals[p] = float64(tribe.Population) * 2
					}
				}
			}
		}

		// Calculate the min and maxElevs elevation.
		maxElevs := m.Elevation.Max
		minVal, maxVal := utils.MinMax(vals)
		colorFunc = func(i int, n float64) color.Color {
			// Calculate the color of the region.
			elev := elevs[i]
			val := (vals[i] - minVal) / (maxVal - minVal)

			// Return blue for water (oceans and lakes).
			if elev <= 0 || (m.Waterpool[i] > 0 && drawLakes) {
				return genBlue(val)
			}

			// Return the biome color for land.
			valElev := elev / maxElevs
			intensity := math.Pow(val, 1/n)
			if displayMode == DisplayModeDefault {
				// Normalize land brightness above sea level (0..maxElev) rather than
				// against ocean trench depths, so lowland deserts, plains, and forests
				// render cleanly without appearing overly dark or swampy.
				clampedElev := math.Max(0, math.Min(1, valElev))
				intensity = 0.72 + 0.28*math.Pow(clampedElev, 0.75/n)
			}
			return m.GetRegWhittakerModBiomeColor(i, intensity)
		}
	}

	// Wrap the tile coordinates.
	x, y = wrapTileCoordinates(x, y, zoom)

	// Calculate an approximation of the distance between regions.
	distRegion := math.Sqrt(4 * math.Pi / float64(m.NumRegions))

	// Convert into degrees.
	distRegionDeg := distRegion * 180 / math.Pi

	// Calculate the bounds of the tile.
	tbb := newTileBoundingBox(x, y, zoom)
	la1, lo1, la2, lo2 := tbb.toLatLon()
	zoomDiv := float64(zoom)
	if zoomDiv < 1 {
		zoomDiv = 1
	}
	latLonMargin := math.Max(20/zoomDiv, distRegionDeg*10)

	// Calculate the bounds with margin for the tile.
	la1Margin := la1 - latLonMargin //math.Max(-90, math.Min(90, la1-latLonMargin))
	la2Margin := la2 + latLonMargin //math.Max(-90, math.Min(90, la2+latLonMargin))
	lo1Margin := lo1 - latLonMargin
	lo2Margin := lo2 + latLonMargin

	// Check if we are within the tile with a small margin, taking
	// into account that we might have wrapped around the world.
	isLatLonInBounds := func(lat, lon float64) bool {
		if lat < la1Margin || lat > la2Margin || lon < lo1Margin || lon > lo2Margin {
			// Check if the tile and the region we are looking at is adjecent to +/- 180 degrees and
			// NOTE: This could be improved by checking if one of the corners of the region is within the tile.
			if lo1 > -175 && lo2 < 175 || lon < 175 && lon > -175 {
				return false
			}
		}
		return true
	}

	// Since our mercator conversion gives us absolute pixel coordinates, we need to
	// remove the offset of the tile we are rendering from the path coordinates.
	dx, _ := latLonToPixels(la1, lo1, zoom)
	_, dy2 := latLonToPixels(la2, lo2, zoom)

	// Create a new image to draw the tile on.
	dest := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	gc := draw2dimg.NewGraphicContext(dest)

	// Get all regions that are within the tile bounds.
	var inQuadTreeRegs []int
	qds := mesh.RegQuadTree.FindPointsInRect(geoquad.Rect{
		MinLat: la1Margin,
		MaxLat: la2Margin,
		MinLon: lo1Margin,
		MaxLon: lo2Margin,
	})
	for _, qd := range qds {
		inQuadTreeRegs = append(inQuadTreeRegs, qd.Data.(int))
	}

	// Draw the regions.
	out_t := make([]int, 0, 6)
	gc.SetLineWidth(1)

	for _, i := range inQuadTreeRegs {
		// rLat := m.LatLon[i][0]
		rLon := mesh.LatLon[i][1]
		// Draw the path that outlines the region.
		var path [][2]float64
		for _, j := range mesh.R_circulate_t(out_t, i) {
			tLat := mesh.TriLatLon[j][0]
			tLon := mesh.TriLatLon[j][1]

			// Check if we have wrapped around the world.
			if tLon-rLon > 120 {
				tLon -= 360
			} else if tLon-rLon < -120 {
				tLon += 360
			}

			// Calculate the coordinates of the path point.
			x, y := latLonToPixels(tLat, tLon, zoom)
			path = append(path, [2]float64{(x - dx), (y - dy2)})
		}

		// Now check if the region we are looking at has wrapped around the world /
		// +- 180 degrees. If so, we need to adjust the points in the path.
		if lo1 < -175 && rLon > 175 {
			for i := range path {
				path[i][0] -= float64(sizeFromZoom(zoom))
			}
		} else if lo2 > 175 && rLon < -175 {
			for i := range path {
				path[i][0] += float64(sizeFromZoom(zoom))
			}
		}

		// Calculate the color of the region.
		col := colorFunc(i*step, 1.0)

		// If the path is empty, we can skip it.
		if len(path) == 0 {
			continue
		}

		// Draw the path.
		gc.SetStrokeColor(col)
		gc.SetFillColor(col)
		gc.BeginPath()
		for i, p := range path {
			if i == 0 {
				gc.MoveTo(p[0], p[1])
			} else {
				gc.LineTo(p[0], p[1])
			}
		}
		gc.Close()
		gc.FillStroke()
	}

	if drawShadows {
		// Get all triangles that are within the tile bounds.
		var inQuadTreeTris []int
		qds = m.TriQuadTree.FindPointsInRect(geoquad.Rect{
			MinLat: la1Margin,
			MaxLat: la2Margin,
			MinLon: lo1Margin,
			MaxLon: lo2Margin,
		})
		for _, qd := range qds {
			inQuadTreeTris = append(inQuadTreeTris, qd.Data.(int))
		}

		// Set the global light direction (upper left when looking at the map)
		lightDir := vectors.Vec3{X: -1.0, Y: 1.0, Z: 1.0}.Normalize()

		// Set our initial line width.
		gc.SetLineWidth(1)

	Loop:
		for _, i := range inQuadTreeTris {
			// Hacky way to filter paths/triangles that wrap around the entire SVG.
			triLat := m.TriLatLon[i][0]
			triLon := m.TriLatLon[i][1]

			// Check if we are within the tile with a small margin, taking
			// into account that we might have wrapped around the world.
			if !isLatLonInBounds(triLat, triLon) {
				continue
			}

			// Draw the path that outlines the region.
			var path [][2]float64
			for _, j := range m.T_circulate_r(out_t, i) {
				rLat := m.LatLon[j][0]
				rLon := m.LatLon[j][1]

				// Check if we the region is across the +/- 180 degrees longitude line
				// compared to the triangle.
				// In this case, the longitude is almost 360 degrees off, which means
				// we need to adjust the longitude.
				if rLon-triLon > 110 {
					rLon -= 360
				} else if rLon-triLon < -110 {
					rLon += 360
				}

				// Calculate the coordinates of the path point.
				x, y := latLonToPixels(rLat, rLon, zoom)
				p := [2]float64{(x - dx), (y - dy2)}

				// Check if we are way outside the tile.
				if p[0] < -1000 || p[0] > 1000 || p[1] < -1000 || p[1] > 1000 {
					continue Loop
				}
				path = append(path, p)
			}

			// Now check if the region we are looking at has wrapped around the world /
			// +- 180 degrees. If so, we need to adjust the points in the path.
			if lo1 < -175 && triLon > 175 {
				for i := range path {
					path[i][0] -= float64(sizeFromZoom(zoom))
				}
			} else if lo2 > 175 && triLon < -175 {
				for i := range path {
					path[i][0] += float64(sizeFromZoom(zoom))
				}
			}

			// Get the 3 regions of the triangle.
			regions := m.T_circulate_r(out_t, i)

			// Get the normal of the triangle.
			normal := m.RegTriNormal(i, regions)

			// Now take the dot product of the slope and our global light
			// direction to get the amount of light on the triangle.
			diffuseShading := math.Max(0, vectors.Dot3(normal, lightDir))

			// Brightness is the amount of light on the triangle.
			var brightness float64

			// If we have aspect shading enabled, calculate the aspect shading
			// and mix it with the diffuse shading.
			if aspectShading {
				// Calculate the slope angle from the normal vector as
				// a value between 0 and 1.
				slope := math.Abs(math.Acos(normal.Y) / (math.Pi / 2))

				// Get the azimuth of the light source vector3.
				azimuth := math.Atan2(lightDir.Z, lightDir.X)

				// Get the aspect of the triangle based on the normal vector.
				aspect := math.Atan2(normal.Z, normal.X)

				// Now calculate the aspect based shading.
				aspectShading := math.Max(0, math.Cos(azimuth-aspect))

				// Calculate the brightness of the triangle and mix
				// brightness and shade based on the slope angle.
				brightness = math.Min(1, math.Max(0, diffuseShading*(1-slope)+aspectShading*slope))
			} else {
				// Calculate the brightness of the triangle.
				brightness = diffuseShading
			}

			// We have already the coordinates of all 3 regions, so we can just use them.

			// We need to calculate the midpoint for each side of the triangle if one or two
			// of the regions are below the sea level.
			// We do this by calculating the intersection of the triangle segment
			// with the sea level plane and then calculate the new midpoint for the triangle.
			var midSides [3][2]float64

			// Calculate the midpoints of each side of the triangle,
			// given a possible intercept with the sea level plane.
			// We need to do this for each side of the triangle where
			// one of the regions is below the sea level.
			var regsBelowSeaLevel [3]bool
			var countBelowSeaLevel int
			for j := 0; j < 3; j++ {
				// Get the 2 regions of the triangle segment.
				r1 := regions[j]
				r2 := regions[(j+1)%3]
				// Get the 2 points of the triangle segment.
				x1, y1, z1 := path[j][0], path[j][1], elevs[r1]
				x2, y2, z2 := path[(j+1)%3][0], path[(j+1)%3][1], elevs[r2]

				if z1 <= 0 {
					regsBelowSeaLevel[j] = true
					countBelowSeaLevel++
				}

				// Check if we have a triangle segment that crosses the sea level plane.
				if (z1 <= 0) != (z2 <= 0) {
					// Calculate the intersection of the triangle segment with the sea level plane
					// (when z becomes zero).
					// We do this by calculating the ratio of the distance from the first point
					// to the intersection point to the distance between the first and second point.
					// We then use this ratio to calculate the coordinates of the intersection point.
					ratio := math.Abs(z1) / (math.Abs(z1) + math.Abs(z2))
					x := x1 + (x2-x1)*ratio
					y := y1 + (y2-y1)*ratio

					// Set the midpoint of the triangle segment to the intersection point.
					midSides[j][0] = x
					midSides[j][1] = y
				} else {
					// If the triangle segment does not cross the sea level plane,
					// we can just use the midpoint of the triangle segment.
					midSides[j][0] = (x1 + x2) / 2
					midSides[j][1] = (y1 + y2) / 2
				}
			}

			// Calculate the new midpoint of the triangle, which needs to be
			// at sea level if one or two of the regions are below the sea level.
			// - If one or two regions ar below the sea level, the midpoint of the triangle should
			// be set at the midpoint between the two midpoints of the triangle segments that
			// cross the sea level plane.
			// - If all regions are above the sea level, the midpoint of the triangle should
			// be set at the midpoint of the triangle.
			var midTriangle [2]float64

			// If only one region is below the sea level, the midpoint of the triangle should
			// be set at the midpoint between the two midpoints of the triangle segments that
			// cross the sea level plane.
			if countBelowSeaLevel == 1 {
				for j := 0; j < 3; j++ {
					if regsBelowSeaLevel[j] {
						midTriangle[0] = (midSides[(j+0)%3][0] + midSides[(j+2)%3][0]) / 2
						midTriangle[1] = (midSides[(j+0)%3][1] + midSides[(j+2)%3][1]) / 2
						break
					}
				}
			} else if countBelowSeaLevel == 2 {
				// If two regions are below the sea level, the midpoint of the triangle should
				// be set at the midpoint between the two midpoints of the triangle segments that
				// cross the sea level plane.
				for j := 0; j < 3; j++ {
					// If the current region is above the sea level, we can use the midpoint
					// of the triangle segments, which are the current segment and the previous segment.
					if !regsBelowSeaLevel[j] {
						midTriangle[0] = (midSides[(j+0)%3][0] + midSides[(j+2)%3][0]) / 2
						midTriangle[1] = (midSides[(j+0)%3][1] + midSides[(j+2)%3][1]) / 2
						break
					}
				}
			} else {
				// If all regions are above the sea level, the midpoint of the triangle should
				// be set at the midpoint of the triangle.
				midTriangle[0] = (path[0][0] + path[1][0] + path[2][0]) / 3
				midTriangle[1] = (path[0][1] + path[1][1] + path[2][1]) / 3
			}

			// Now we can draw the triangle using the adjusted midpoints.
			for j := 0; j < 3; j++ {
				// Set the color of the triangle shard.
				col := colorFunc(regions[j], brightness)
				gc.SetStrokeColor(col)
				gc.SetFillColor(col)

				// Get the 4 points of the triangle shard
				// One region is the original point of the triangle,
				// the other two are the midpoints of the triangle segment,
				// and the midpoint of the triangle.
				x1, y1 := path[j][0], path[j][1]
				x2, y2 := midSides[(j+0)%3][0], midSides[(j+0)%3][1]
				x3, y3 := midTriangle[0], midTriangle[1]
				x4, y4 := midSides[(j+2)%3][0], midSides[(j+2)%3][1]

				// Draw the triangle shard.
				gc.BeginPath()
				// First, we move to the first point of the triangle shard,
				gc.MoveTo(x1, y1)
				// then we draw a line to the midpoint of the first line segment,
				gc.LineTo(x2, y2)
				// then we draw a line to the midpoint of the triangle,
				gc.LineTo(x3, y3)
				// then we draw a line to the midpoint of the third line segment,
				gc.LineTo(x4, y4)
				// and finally we close the path.
				gc.Close()
				gc.FillStroke()
			}
		}
	}

	// Draw all the wind vectors on top.
	if vectorMode > 0 {
		vects := m.RegionToWindVec
		if vectorMode == 2 {
			vects = m.RegionToWindVecLocal
		} else if vectorMode == 3 {
			vects = m.RegionToOceanVec
		}
		// Set the color and line width of the wind vectors.
		gc.SetStrokeColor(color.NRGBA{0, 0, 0, 255})
		gc.SetLineWidth(1)
		for _, i := range inQuadTreeRegs {
			rLat := m.LatLon[i][0]
			rLon := m.LatLon[i][1]

			// Now draw the wind vector for the region.
			// NOTE: I'm not 100% sure if this is correct, but it seems to work.
			wLat, wLon := various.VectorToLatLong(various.Normalize2(vects[i]))
			windVec := various.Normalize2([2]float64{wLat, wLon})

			// Calculate the coordinates of the center of the region.
			x, y := latLonToPixels(rLat, rLon, zoom)
			x -= dx
			y -= dy2

			// Calculate the length of the wind vector.
			length := various.Len2(windVec)

			// Calculate the angle of the wind vector.
			angle := math.Atan2(windVec[1], windVec[0])

			// Calculate the coordinates of the end of the wind vector.
			// Since we are on a computer screen, we need to flip the y-axis.
			x2 := x + math.Cos(angle)*length*50
			y2 := y - math.Sin(angle)*length*50

			// Draw the wind vector.
			gc.BeginPath()
			gc.MoveTo(x, y)
			gc.LineTo(x2, y2)
			gc.Stroke()

			// Draw the arrow head.
			gc.BeginPath()
			gc.MoveTo(x2, y2)
			gc.LineTo(x2-math.Cos(angle+math.Pi/6)*5, y2+math.Sin(angle+math.Pi/6)*5)
			gc.Stroke()

			gc.BeginPath()
			gc.MoveTo(x2, y2)
			gc.LineTo(x2-math.Cos(angle-math.Pi/6)*5, y2+math.Sin(angle-math.Pi/6)*5)
			gc.Stroke()
		}
	}

	// Now we do something completely inefficient and
	// fetch all the rivers and filter them by the tile.
	// We should filter this stuff before we generate the rivers.
	if drawRivers {
		rivers := m.GetRiversInLatLonBB(0.001/float64(int(1)<<zoom), la1Margin, lo1Margin, la2Margin, lo2Margin)
		flux := m.Flux.GetValues()
		maxFlux := m.Flux.Max

		// Set our stroke color to a nice river blue.
		gc.SetStrokeColor(color.NRGBA{0, 0, 255, 255})

		for _, river := range rivers {
			// Set the initial line width.
			gc.SetLineWidth(1)
			gc.BeginPath()

			// Move to the first point.
			rLat, rLon := m.LatLon[river[0]][0], m.LatLon[river[0]][1]
			x, y := latLonToPixels(rLat, rLon, zoom)
			gc.MoveTo(x-dx, y-dy2)
			for i, p := range river[1:] {
				// Set the line width based on the flux of the river, averaged with the previous flux.
				gc.SetLineWidth(4 * math.Sqrt((flux[p]+flux[river[i]])/(2*maxFlux)))

				// Set the line width based on the flux of the river.
				rLat, rLon = m.LatLon[p][0], m.LatLon[p][1]

				// Now compare the longitude to the previous longitude.
				// If we have crossed the +- 180 degree boundary, we need to
				// draw to a fake point at the same latitude but on the same side of the world.
				if diff := rLon - m.LatLon[river[i]][1]; math.Abs(diff) > 110 {
					rLonFake := rLon - 360
					if diff < 0 {
						rLonFake = rLon + 360
					}
					// Draw to the fake point.
					x, y := latLonToPixels(rLat, rLonFake, zoom)
					gc.LineTo(x-dx, y-dy2)
					gc.Stroke()

					// Move to the real point and start a new path.
					x, y = latLonToPixels(rLat, rLon, zoom)
					gc.BeginPath()
					gc.MoveTo(x-dx, y-dy2)
				}

				x, y := latLonToPixels(rLat, rLon, zoom)
				x -= dx
				y -= dy2

				// If both points are in a pool or below sea level, we end the path,
				// move to the new point and start a new path.
				// TODO: Calculate intercept of the river with the sea level.
				if (elevs[p] <= 0 || m.Waterpool[p] > 0 && drawLakes) &&
					(elevs[river[i]] <= 0 || m.Waterpool[river[i]] > 0 && drawLakes) {
					// Draw from the last position to the midpoint.
					// This will cause the river to end at the sea level.
					gc.Stroke()
					gc.Close()

					// Move to the new point and start a new path.
					gc.BeginPath()
					gc.MoveTo(x, y)
				} else if elevs[p] <= 0 || (m.Waterpool[p] > 0 && drawLakes) {
					// If we are below sea level, interpolate the point with the previous point.
					// Draw from the last position to the midpoint.
					// This will cause the river to end at the sea level.
					lx, ly := gc.LastPoint()
					gc.LineTo((x+lx)/2, (y+ly)/2)

					// Move to the new point.
					gc.MoveTo(x, y)
				} else if elevs[river[i]] <= 0 || (m.Waterpool[river[i]] > 0 && drawLakes) {
					// If the previous point was below sea level, interpolate the point with the next point.
					// This will cause the river to start at the sea level.
					lx, ly := gc.LastPoint()
					gc.MoveTo((x+lx)/2, (y+ly)/2)

					// Draw to the new point.
					gc.LineTo(x, y)
				} else {
					gc.LineTo(x, y)
				}
				// TODO: Use steepness to determine the amplitude of meandering.
				// The less steep the river is, the more it meanders.
				// lx, ly := gc.LastPoint()
				// gc.CubicCurveTo((x+2*lx)/3, ly, lx, (ly+2*y)/3, x, y)
			}
			gc.Stroke()
			gc.Close()
		}
	}

	if drawTradeRoutes {
		// Get all the trade routes.
		traderoutes := m.GetTradeRoutesInLatLonBB(la1Margin, lo1Margin, la2Margin, lo2Margin)

		// Set our stroke color to a nice traderoute red.
		gc.SetStrokeColor(color.NRGBA{255, 0, 0, 255})

		for _, traderoute := range traderoutes {
			// Set the initial line width.
			gc.SetLineWidth(1)
			gc.BeginPath()
			for i, p := range traderoute {
				rLat, rLon := m.LatLon[p][0], m.LatLon[p][1]
				x, y := latLonToPixels(rLat, rLon, zoom)
				if i == 0 {
					// Move to the first point.
					gc.MoveTo(x-dx, y-dy2)
				} else {
					// Now compare the longitude to the previous longitude.
					// If we have crossed the +- 180 degree boundary, we need to
					// draw to a fake point at the same latitude but on the same side of the world.
					if diff := rLon - m.LatLon[traderoute[i-1]][1]; math.Abs(diff) > 110 {
						rLonFake := rLon - 360
						if diff < 0 {
							rLonFake = rLon + 360
						}
						// Draw to the fake point.
						x, y := latLonToPixels(rLat, rLonFake, zoom)
						gc.LineTo(x-dx, y-dy2)
						gc.Stroke()

						// Move to the real point and start a new path.
						x, y = latLonToPixels(rLat, rLon, zoom)
						gc.BeginPath()
						gc.MoveTo(x-dx, y-dy2)
					}
					// Draw to the next point.
					gc.LineTo(x-dx, y-dy2)
				}
			}
			gc.Stroke()
			gc.Close()
		}
	}

	return dest
}

func wrapTileCoordinates(x, y, zoom int) (int, int) {
	// Wrap the tile coordinates.
	x = x % (1 << uint(zoom))
	if x < 0 {
		x += 1 << uint(zoom)
	}
	y = y % (1 << uint(zoom))
	if y < 0 {
		y += 1 << uint(zoom)
	}
	return x, y
}

func wrapLatLon(la, lo float64) (float64, float64) {
	// Wrap the lat lon coordinates.
	la = math.Mod(la, 180)
	if la < -90 {
		la += 180
	} else if la > 90 {
		la -= 180
	}
	lo = math.Mod(lo, 360)
	if lo < -180 {
		lo += 360
	} else if lo > 180 {
		lo -= 360
	}
	return la, lo
}

func limitLatLon(la, lo float64) (float64, float64) {
	// Limit the lat lon coordinates.
	if la < -90 {
		la = -90
	} else if la > 90 {
		la = 90
	}
	if lo < -180 {
		lo = -180
	} else if lo > 180 {
		lo = 180
	}
	return la, lo
}

type latLonBounds struct {
	la1, lo1, la2, lo2 float64
}

// InBounds checks if the given lat lon coordinates are within the bounds.
// NOTE: We need to take in account that the bounds might have wrapped around the world.
func (b latLonBounds) InBounds(la, lo float64) bool {
	if b.la1 < b.la2 {
		// Normal case: la1 is south of la2.
		if la < b.la1 || la > b.la2 {
			return false
		}
	} else {
		// la1 is north of la2 (e.g. Mercator where y1 < y2).
		if la > b.la1 || la < b.la2 {
			return false
		}
	}
	if b.lo1 > b.lo2 {
		// We wrapped around east or west.
		if lo < b.lo1 && lo > b.lo2 {
			return false
		}
	} else {
		if lo < b.lo1 || lo > b.lo2 {
			return false
		}
	}
	return true
}

func wrapLatitude(la float64) float64 {
	// Wrap the latitude.
	la = math.Mod(la, 180)
	if la < -90 {
		la += 180
	} else if la > 90 {
		la -= 180
	}
	return la
}

func wrapLongitude(lo float64) float64 {
	// Wrap the longitude.
	lo = math.Mod(lo, 360)
	if lo < -180 {
		lo += 360
	} else if lo > 180 {
		lo -= 360
	}
	return lo
}

func limitLatitude(la float64) float64 {
	// Limit the latitude.
	if la < -90 {
		la = -90
	} else if la > 90 {
		la = 90
	}
	return la
}

func limitLongitude(lo float64) float64 {
	// Limit the longitude.
	if lo < -180 {
		lo = -180
	} else if lo > 180 {
		lo = 180
	}
	return lo
}

// GetCitiesInTile returns all cities within the given tile coordinates and zoom level.
func (m *Map) GetCitiesInTile(x, y, zoom int) []*civ.City {
	// Wrap the tile coordinates.
	x, y = wrapTileCoordinates(x, y, zoom)

	// Calculate the bounds of the tile.
	tbb := newTileBoundingBox(x, y, zoom)
	la1, lo1, la2, lo2 := tbb.toLatLon()

	// Wrap the lat lon coordinates.
	la1, lo1 = wrapLatLon(la1, lo1)
	la2, lo2 = wrapLatLon(la2, lo2)

	lbb := latLonBounds{la1, lo1, la2, lo2}
	var cities []*civ.City
	for _, c := range m.Cities.Objects {
		cLatLon := m.LatLon[c.ID]
		if !lbb.InBounds(cLatLon[0], cLatLon[1]) {
			continue
		}
		cities = append(cities, c)
	}
	return cities
}

// GetSettlementsInTile returns all settlements within the given tile coordinates and zoom level.
func (m *Map) GetSettlementsInTile(x, y, zoom int) []*civ.Settlement {
	// Wrap the tile coordinates.
	x, y = wrapTileCoordinates(x, y, zoom)

	// Calculate the bounds of the tile.
	tbb := newTileBoundingBox(x, y, zoom)
	la1, lo1, la2, lo2 := tbb.toLatLon()

	// Wrap the lat lon coordinates.
	la1, lo1 = wrapLatLon(la1, lo1)
	la2, lo2 = wrapLatLon(la2, lo2)

	lbb := latLonBounds{la1, lo1, la2, lo2}
	var settlements []*civ.Settlement
	for _, c := range m.Settlements.Objects {
		cLatLon := m.LatLon[c.ID]
		if !lbb.InBounds(cLatLon[0], cLatLon[1]) {
			continue
		}
		settlements = append(settlements, c)
	}
	return settlements
}

// GetGeoJSONCities returns all cities as GeoJSON within the given bounds and zoom level.
func (m *Map) GetGeoJSONCities(la1, lo1, la2, lo2 float64, zoom int) ([]byte, error) {
	geoJSON := geojson.NewFeatureCollection()
	// Wrap the latitude only if we see less than 180 degrees, otherwise just limit it.
	if math.Abs(la1-la2) < 180 {
		la1 = wrapLatitude(la1)
		la2 = wrapLatitude(la2)
	} else {
		la1 = limitLatitude(la1)
		la2 = limitLatitude(la2)
	}
	// Wrap the longitude only if we see less than 360 degrees.
	if math.Abs(lo1-lo2) < 360 {
		lo1 = wrapLongitude(lo1)
		lo2 = wrapLongitude(lo2)
	} else {
		lo1 = limitLongitude(lo1)
		lo2 = limitLongitude(lo2)
	}
	lbb := latLonBounds{la1, lo1, la2, lo2}

	// Get the last settled year.
	maxSettled := utils.MaxArray(m.Settled)

	biomeFunc := m.GetRegWhittakerModBiomeFunc()
	// Get the max elevation values.
	elev := m.Elevation.GetValues()
	maxElev := m.Elevation.Max
	moists := m.Moisture.GetValues()
	maxMois := m.Moisture.Max


	// Depending on the zoom level we want to show more or less cities.
	sortedCities := make([]*civ.City, len(m.Cities.Objects))
	copy(sortedCities, m.Cities.Objects)

	// Sort the cities by population (descending).
	sort.Slice(sortedCities, func(i, j int) bool {
		return sortedCities[i].Population > sortedCities[j].Population
	})

	showNumCities := 0

	// At zoom level 9 we want to show all cities.
	if zoom >= 9 {
		showNumCities = len(sortedCities)
	} else {
		// Show per tile and zoom level:
		showNumCities = 10 * (1 << uint(zoom))
	}

	log.Printf("Showing up to %d cities at zoom level %d", showNumCities, zoom)
	var numCitiesInTile int

	// Loop through all the cities and check if they are within the tile.
	// TODO: Just show the largest cities for lower zoom levels.
	for idx, c := range sortedCities {
		if idx >= showNumCities {
			break
		}

		cLat := m.LatLon[c.ID][0]
		cLon := m.LatLon[c.ID][1]

		// Check if we are within the tile with a small margin.
		if !lbb.InBounds(cLat, cLon) {
			continue
		}

		// Add the city to the GeoJSON as a feature.
		f := geojson.NewPointFeature([]float64{cLon, cLat})
		f.SetProperty("id", c.ID)
		f.SetProperty("name", c.Name)
		f.SetProperty("type", string(c.Type))
		if c.Culture != nil {
			f.SetProperty("culture", fmt.Sprintf("%s (%s)", c.Culture.Name, c.Culture.Type))
		}
		if r := m.GetReligion(c.ID); r != nil {
			f.SetProperty("religion", r.Name)
			if r.Deity != nil {
				f.SetProperty("deity", r.Deity.FullName())
			}
		}
		if e := m.GetEmpire(c.ID); e != nil {
			f.SetProperty("empire", e.Name)
		}
		if cs := m.GetCityState(c.ID); cs != nil {
			f.SetProperty("citystate", cs.Capital.Name)
		}
		f.SetProperty("population", c.Population)
		f.SetProperty("maxpop", c.MaxPopulation)
		f.SetProperty("agriculture", m.AgricultureScore[c.ID])
		f.SetProperty("trade", m.GetFitnessCityDefault()(c.ID))
		f.SetProperty("settled", maxSettled-c.Founded)
		temperature := m.GetRegTemperature(c.ID)
		precip := geo.MaxPrecipitation * moists[c.ID] / maxMois
		elev := geo.MaxAltitudeFactor * elev[c.ID] / maxElev
		f.SetProperty("biome", genbiome.WhittakerModBiomeToString(biomeFunc(c.ID))+
			fmt.Sprintf(" (%.1f°C, %.1fdm, %.1fm)", temperature, precip, elev))
		f.SetProperty("cloudCover", m.GetLiveCloudCover(c.ID))
		if c.ID < len(m.EffectiveSunlight) {
			f.SetProperty("sunlight", m.EffectiveSunlight[c.ID])
		}
		f.SetProperty("drought", m.GetDroughtSeverity(c.ID))
		f.SetProperty("harvestYield", m.GetHarvestMultiplier(c.ID))
		f.SetProperty("coordinates", fmt.Sprintf("lat %.2f, lon %.2f", cLat, cLon))
		f.SetProperty("flavortext", m.GenerateCityFlavorText(c))
		var sName string
		for _, sp := range m.Species.GetAt(c.ID) {
			sName += sp.Name + ", "
		}
		f.SetProperty("species", sName)
		var msgs []string
		hist := m.History.GetEvents(c.ID, civ.ObjectTypeCity)

		// Only show the last 10 events.
		numEvents := len(hist)
		if numEvents > 10 {
			numEvents = 10
		}
		for _, event := range hist[len(hist)-numEvents:] {
			msgs = append(msgs, fmt.Sprintf("%d: %s", event.Year, event.String()))
		}
		f.SetProperty("history", msgs)

		// Generate the list of local resources.
		var resources []string
		for _, res := range m.Resources {
			if m.Location[res][c.ID] {
				resources = append(resources, res.Name)
			}
		}
		f.SetProperty("reslist", resources)
		f.SetProperty("resources", float64(len(resources)))

		geoJSON.AddFeature(f)
		numCitiesInTile++
	}

	var numSettlementsInTile int

	log.Printf("%d out of %d cities in tile", len(geoJSON.Features), len(m.Cities.Objects))

	// Add settlements to the GeoJSON.
	for _, s := range m.Settlements.Objects {
		sLat := m.LatLon[s.ID][0]
		sLon := m.LatLon[s.ID][1]

		// Check if we are within the tile with a small margin.
		if !lbb.InBounds(sLat, sLon) {
			continue
		}

		// Add the settlement to the GeoJSON as a feature.
		f := geojson.NewPointFeature([]float64{sLon, sLat})
		f.SetProperty("id", s.ID)
		f.SetProperty("name", s.Name+" (settlement)")
		f.SetProperty("culture", fmt.Sprintf("%s (%s)", s.Culture.Name, s.Culture.Type))
		if r := m.GetReligion(s.ID); r != nil {
			f.SetProperty("religion", r.Name)
			f.SetProperty("deity", r.Deity.FullName())
		}
		if e := m.GetEmpire(s.ID); e != nil {
			f.SetProperty("empire", e.Name)
		}
		if cs := m.GetCityState(s.ID); cs != nil {
			f.SetProperty("citystate", cs.Capital.Name)
		}
		f.SetProperty("population", s.Population)
		//f.SetProperty("maxpop", s.MaxPopulation)
		//f.SetProperty("settled", maxSettled-s.Founded)
		temperature := m.GetRegTemperature(s.ID)
		precip := geo.MaxPrecipitation * moists[s.ID] / maxMois
		elev := geo.MaxAltitudeFactor * elev[s.ID] / maxElev
		f.SetProperty("biome", genbiome.WhittakerModBiomeToString(biomeFunc(s.ID))+
			fmt.Sprintf(" (%.1f°C, %.1fdm, %.1fm)", temperature, precip, elev))
		f.SetProperty("coordinates", fmt.Sprintf("lat %.2f, lon %.2f", sLat, sLon))
		//f.SetProperty("flavortext", m.GenerateCityFlavorText(s, regPropertyFunc(s.ID)))

		var sName string
		for _, sp := range m.Species.GetAt(s.ID) {
			sName += sp.Name + ", "
		}
		f.SetProperty("species", sName)

		// Generate the list of local resources.
		var resources []string
		for _, res := range m.Resources {
			if m.Location[res][s.ID] {
				resources = append(resources, res.Name)
			}
		}
		f.SetProperty("reslist", resources)
		f.SetProperty("resources", float64(len(resources)))

		geoJSON.AddFeature(f)
		numSettlementsInTile++
	}

	var numTribesInTile int
	// Add tribes to the GeoJSON.
	for _, t := range m.Tribes.Objects {
		tLat := m.LatLon[t.RegionID][0]
		tLon := m.LatLon[t.RegionID][1]

		// Check if we are within the tile with a small margin.
		if !lbb.InBounds(tLat, tLon) {
			continue
		}

		// Add the tribe to the GeoJSON as a feature.
		f := geojson.NewPointFeature([]float64{tLon, tLat})
		f.SetProperty("id", t.ID)
		f.SetProperty("name", t.Name())
		f.SetProperty("type", "tribe")
		f.SetProperty("culture", fmt.Sprintf("%s (%s)", t.Culture.Name, t.Culture.Type))
		f.SetProperty("population", t.Population)
		f.SetProperty("aggressive", t.Aggressive)
		f.SetProperty("settling", t.Settling)

		temperature := m.GetRegTemperature(t.RegionID)
		precip := geo.MaxPrecipitation * moists[t.RegionID] / maxMois
		elev := geo.MaxAltitudeFactor * elev[t.RegionID] / maxElev
		f.SetProperty("biome", genbiome.WhittakerModBiomeToString(biomeFunc(t.RegionID))+
			fmt.Sprintf(" (%.1f°C, %.1fdm, %.1fm)", temperature, precip, elev))
		f.SetProperty("coordinates", fmt.Sprintf("lat %.2f, lon %.2f", tLat, tLon))

		geoJSON.AddFeature(f)
		numTribesInTile++
	}

	log.Printf("%d features (%d cities, %d settlements, %d tribes) found among %d total cities, %d total settlements, and %d total tribes", 
		len(geoJSON.Features), numCitiesInTile, numSettlementsInTile, numTribesInTile, 
		len(m.Cities.Objects), len(m.Settlements.Objects), len(m.Tribes.Objects))

	// Now encode the GeoJSON.
	geoJSONBytes, err := geoJSON.MarshalJSON()
	if err != nil {
		return nil, err
	}
	return geoJSONBytes, nil
}

// GetGeoJSONBorders returns all borders as GeoJSON within the given bounds and zoom level.
func (m *Map) GetGeoJSONBorders(la1, lo1, la2, lo2 float64, zoom, displayMode int) ([]byte, error) {
	geoJSON := geojson.NewFeatureCollection()
	var borders [][]int
	switch displayMode {
	case 1:
		borders = m.GetCustomBorders(m.CityStates.Regions)
	case 2:
		borders = m.GetCustomBorders(m.Cultures.Regions)
	case 3:
		borders = m.GetCustomBorders(m.RegionToPlate)
	case 4:
		borders = m.GetCustomBorders(m.BiomeRegions)
	case 5:
		// Nothing.
	default:
		borders = m.GetCustomBorders(m.Empires.Regions)
	}

	// Get all borders and add them to the GeoJSON.
	// Right now we ignore the bounds and zoom level.
	for i, border := range borders {
		// Now get the coordinates for each point of the border.
		var borderLatLons [][]float64
		for _, p := range border {
			// Get the lat lon coordinates of the point.
			la := m.TriLatLon[p][0]
			lo := m.TriLatLon[p][1]

			// Check if we have crossed the 180 degree longitude line.
			// If so, we stop here, add the border to the GeoJSON and start a new one.
			if len(borderLatLons) > 0 && math.Abs(borderLatLons[len(borderLatLons)-1][0]-lo) > 180 {
				// Add the border to the GeoJSON as a feature.
				f := geojson.NewLineStringFeature(borderLatLons)
				f.ID = i
				geoJSON.AddFeature(f)

				// Start a new border.
				borderLatLons = nil
			}
			borderLatLons = append(borderLatLons, []float64{lo, la})
		}
		// Add the border to the GeoJSON as a feature.
		f := geojson.NewLineStringFeature(borderLatLons)
		f.ID = i
		geoJSON.AddFeature(f)
	}
	// Now encode the GeoJSON.
	geoJSONBytes, err := geoJSON.MarshalJSON()
	if err != nil {
		return nil, err
	}
	return geoJSONBytes, nil
}

const tileSize = 256

// sizeFromZoom returns the expected size of the world for the mercato projection used below.
func sizeFromZoom(zoom int) int {
	return int(math.Pow(2.0, float64(zoom)) * float64(tileSize))
}

func latLonToPixels(lat, lon float64, zoom int) (float64, float64) {
	return mercator.LatLonToPixels(-lat, lon, zoom)
}

// tileBoundingBox represents a bounding box in pixels for a tile.
type tileBoundingBox struct {
	x1, y1 float64
	x2, y2 float64
	zoom   int
	*merc
}

// toLatLon returns the lat lon coordinates of the north-west and
// south-east corners of the bounding box.
func (t *tileBoundingBox) toLatLon() (lat1, lon1, lat2, lon2 float64) {
	lat1, lon1 = t.PixelsToLatLon(t.x1, t.y1, t.zoom)
	lat2, lon2 = t.PixelsToLatLon(t.x2, t.y2, t.zoom)
	return
}

// newTileBoundingBox returns a new tile bounding box for the given tile coordinates
// and zoom level.
func newTileBoundingBox(tx, ty, zoom int) tileBoundingBox {
	return tileBoundingBox{
		x1:   float64(tx * 256),
		y1:   float64(ty * 256),
		x2:   float64((tx + 1) * 256),
		y2:   float64((ty + 1) * 256),
		zoom: zoom,
		merc: merc256,
	}
}

func newTileBoundingBox32(tx, ty, zoom int) tileBoundingBox {
	return tileBoundingBox{
		x1:   float64(tx * 32),
		y1:   float64(ty * 32),
		x2:   float64((tx + 1) * 32),
		y2:   float64((ty + 1) * 32),
		zoom: zoom,
		merc: merc32,
	}
}

var merc32 = newMerc(32)
var merc256 = newMerc(256)

type merc struct {
	tileSize          float64
	initialResolution float64
	originShift       float64
}

func newMerc(tileSize float64) *merc {
	return &merc{
		tileSize:          tileSize,
		initialResolution: 2 * math.Pi * 6378137 / tileSize,
		originShift:       2 * math.Pi * 6378137 / 2,
	}
}

// Resolution calculates the resolution (meters/pixel) for given zoom level (measured at Equator)
func (m *merc) Resolution(zoom int) float64 {
	return m.initialResolution / math.Pow(2, float64(zoom))
}

// PixelsToMeters converts pixel coordinates in given zoom level of pyramid to EPSG:900913
func (m *merc) PixelsToMeters(px, py float64, zoom int) (float64, float64) {
	res := m.Resolution(zoom)
	x := px*res - m.originShift
	y := py*res - m.originShift
	return x, y
}

// PixelsToLatLon converts pixel coordinates in given zoom level to lat/lon in WGS84 Datum
func (m *merc) PixelsToLatLon(px, py float64, zoom int) (float64, float64) {
	x, y := m.PixelsToMeters(px, py, zoom)
	return m.MetersToLatLon(x, y)
}

// MetersToLatLon converts XY point from Spherical Mercator EPSG:900913 to lat/lon in WGS84 Datum
func (m *merc) MetersToLatLon(x, y float64) (float64, float64) {
	lon := (x / m.originShift) * 180
	lat := (y / m.originShift) * 180
	lat = 180 / math.Pi * (2*math.Atan(math.Exp(lat*math.Pi/180)) - math.Pi/2)
	return lat, lon
}

// WeatherSnapshot is a JSON-serializable snapshot of live synoptic weather
// (active cyclones, extratropical storms, blizzards, droughts, and climate state).
type WeatherSnapshot struct {
	Year           int64              `json:"year"`
	DayOfYear      int                `json:"day_of_year"`
	SimDay         int                `json:"sim_day"`
	ClimateAnomaly float64            `json:"climate_anomaly"`
	Storms         []*geo.StormSystem `json:"storms"`
	Droughts       []*geo.DroughtZone `json:"droughts"`
}

// GetWeatherSnapshot returns the current live synoptic weather state.
func (m *Map) GetWeatherSnapshot() WeatherSnapshot {
	snap := WeatherSnapshot{
		Year:      m.Calendar.GetYear(),
		DayOfYear: m.Calendar.GetDayOfYear(),
	}
	if m.Weather != nil {
		snap.DayOfYear = m.Weather.DayOfYear
		snap.SimDay = m.Weather.Day
		snap.ClimateAnomaly = m.Weather.ClimateAnomaly
		snap.Storms = m.Weather.Storms
		snap.Droughts = m.Weather.Droughts
	}
	return snap
}
