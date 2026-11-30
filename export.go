package genworldvoronoi

import (
	"bufio"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"strings"

	"github.com/Flokey82/genbiome"
	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/go_gens/utils"
	"github.com/mazznoer/colorgrad"
	"github.com/sizeofint/webpanimation"

	svgo "github.com/ajstarks/svgo"
)

// ExportSVG exports the terrain as SVG to the given path.
// NOTE: This produces broken somewhat incomplete output due to the wraparound of the mesh.
func (m *Map) ExportSVG(path string) error {
	drawRiversA := true
	drawRiversB := false
	drawFlux := false
	drawDrains := false
	drawCities := true
	drawSinks := false
	drawPools := false
	drawErosion := false
	drawErosion2 := false
	drawHumidity := false
	drawWindOrder := false
	drawRainfall := false
	drawBorders := true
	drawLakeBorders := false
	drawBelow := false
	drawLandmassContour := true
	drawWindDir := false
	drawPlateCompression := false
	drawAltitude := false
	drawTemperature := false
	drawLatitudeDots := false
	drawCityscore := false
	drawRegionTerrain := true
	drawTradeRoutes := true
	drawResources := true
	drawMountains := false
	drawVolcanoes := false

	zoom := 3
	filterPathDist := 20.0
	size := sizeFromZoom(zoom)

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	bw := bufio.NewWriterSize(f, 256*1024)
	svg := svgo.New(bw)
	svg.Start(size, size)
	svg.Style("text/css",
		"path { fill: none; stroke-width: 0.5; }\n"+
			"path.contour{ stroke: black;}\n"+
			".river{ stroke: blue;}\n"+
			"path.lake{ fill: blue; stroke: blue; fill-opacity: 0.5;}\n"+
			"path.border{ stroke: red; stroke-width: 1;"+
			"stroke-linecap: butt;}\n"+
			"path.cityborder{ stroke: black; stroke-width: 1;"+
			"stroke-linecap: butt;}\n"+
			"path.terrain{ stroke: none;}\n"+
			"path.traderoute{"+
			"stroke: lime;"+
			"stroke-width: 0.5;}\n"+
			"text{"+
			"font-weight: bold;"+
			"font-family: \"Palatino Linotype\", \"Book Antiqua\", Palatino, serif;"+
			"fill: white;"+
			"stroke: black;"+
			"stroke-width: 2;"+
			"text-anchor: start;"+
			"stroke-linejoin: round;"+
			"paint-order: stroke;}\n"+
			"text.mine{"+
			"font-size: 6px;}\n"+
			"text.city{"+
			"font-size: 8px;}\n"+
			"text.capital{"+
			"font-size: 12px;}\n")
	em := m
	// Hack to test tile fetching
	// 113.48673955688815 180 139.02010193037987 225
	// 139.02010193037987 180 0 225
	// tbb := tileBoundingBox(0, 0, 0)
	// la1, lo1, la2, lo2 := tbb.ToLatLon()
	// re := m.getBB(la1, lo1, la2, lo2)
	// em, err := m.interpolate(re.r)
	// if err != nil {
	//	panic(err)
	// }
	// end hack

	elevs := m.Elevation.GetValues()

	// Use regions instead of triangles to render terrain.
	if drawRegionTerrain {
		//cities_r := m.cities_r
		//m.cities_r = nil
		//cityScore := m.rCityScore()
		//m.cities_r = cities_r
		//_, maxS := minMax(cityScore)
		//fitScore := m.genNoise()
		//_, maxFit := minMax(fitScore)
		//solarRad := m.calcSolarRadiation(172 / 2)
		//minSol, maxSol := minMax(solarRad)
		emElevs := em.Elevation.GetValues()
		minElev, maxElev := m.Elevation.Min, m.Elevation.Max
		moists := em.Moisture.GetValues()
		maxMoist := em.Moisture.Max
		out_t := make([]int, 0, 6)
		for i := 0; i < em.SphereMesh.NumRegions; i++ {
			rLat := em.LatLon[i][0]
			rLon := em.LatLon[i][1]
			rX, rY := latLonToPixels(rLat, rLon, zoom)
			var skip bool
			for _, j := range em.SphereMesh.R_circulate_t(out_t, i) {
				x, y := latLonToPixels(em.TriLatLon[j][0], em.TriLatLon[j][1], zoom)
				if various.Dist2([2]float64{x, y}, [2]float64{rX, rY}) > filterPathDist {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			var path [][2]float64
			for _, j := range em.SphereMesh.R_circulate_t(out_t, i) {
				x, y := latLonToPixels(em.TriLatLon[j][0], em.TriLatLon[j][1], zoom)
				path = append(path, [2]float64{x, y})
			}
			elev := emElevs[i]
			val := (elev - minElev) / (maxElev - minElev)
			//val = (solarRad[i] - minSol) / (maxSol - minSol)
			//val = cityScore[i] / maxS
			//val = fitScore[i] / maxFit
			var col color.NRGBA
			if elev <= 0 {
				col = genBlue(val)
			} else {
				valElev := elev / maxElev
				valMois := moists[i] / maxMoist
				col = geo.GetWhittakerModBiomeColor(rLat, valElev, valMois, val)
			}
			svg.Path(svgGenD(path), fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.G, col.B), "class=\"terrain\"")
		}
	} else {
		min, max := utils.MinMax(m.TriElevation)
		maxMois := utils.MaxArray(m.TriMoisture)
		for i := 0; i < len(em.SphereMesh.Triangles); i += 3 {
			// Hacky way to filter paths/triangles that wrap around the entire SVG.
			triLat := em.TriLatLon[i/3][0]
			triLon := em.TriLatLon[i/3][1]
			triX, triY := latLonToPixels(triLat, triLon, zoom)
			var skip bool
			var poolCount int
			for _, j := range em.SphereMesh.Triangles[i : i+3] {
				if em.Waterpool[j] > 0 {
					poolCount++
				}
				x, y := latLonToPixels(em.LatLon[j][0], em.LatLon[j][1], zoom)
				if various.Dist2([2]float64{x, y}, [2]float64{triX, triY}) > filterPathDist {
					skip = true
					break
				}
			}
			if skip {
				continue
			}

			var path [][2]float64
			for _, j := range em.SphereMesh.Triangles[i : i+3] {
				x, y := latLonToPixels(em.LatLon[j][0], em.LatLon[j][1], zoom)
				path = append(path, [2]float64{x, y})
			}
			elev := em.TriElevation[i/3]
			val := (elev - min) / (max - min)
			var col color.NRGBA
			if elev <= 0 || poolCount > 2 {
				col = genBlue(val)
			} else {
				valElev := elev / max
				// Hacky: Modify elevation based on latitude to compensate for colder weather at the poles and warmer weather at the equator.
				// valElev := math.Max(math.Min((elev/max)+(math.Sqrt(math.Abs(triLat)/90.0)-0.5), max), 0)
				valMois := em.TriMoisture[i/3] / maxMois
				col = geo.GetWhittakerModBiomeColor(triLat, valElev, valMois, val)
			}
			svg.Path(svgGenD(path), fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.G, col.B), "class=\"terrain\"")
		}
	}

	// drawCircle draws a circle at the given lat/lon coordinates.
	drawCircle := func(lat, lon float64, r int, color string) {
		x, y := latLonToPixels(lat, lon, zoom)
		svg.Circle(int(x), int(y), r, color)
	}

	drawText := func(lat, lon float64, text string, style ...string) {
		x, y := latLonToPixels(lat, lon, zoom)
		y -= 3
		svg.Text(int(x), int(y), text, style...)
	}

	// drawPath draws a bunch of paths with the given style attributes.
	drawPath := func(paths [][]int, useTriangles bool, style ...string) {
		latLon := m.LatLon
		if useTriangles {
			latLon = m.TriLatLon
		}
		for _, border := range paths {
			var path [][2]float64
			for _, borderSeg := range border {
				x, y := latLonToPixels(latLon[borderSeg][0], latLon[borderSeg][1], zoom)

				// This check prevents long lines across the SVG if the path happens to wrap around
				// 180° longitude.
				if len(path) >= 1 && various.Dist2(path[len(path)-1], [2]float64{x, y}) > filterPathDist {
					svg.Path(svgGenD(path), style...)
					path = nil
				}
				path = append(path, [2]float64{x, y})
			}
			svg.Path(svgGenD(path), style...)
		}
	}

	if drawLatitudeDots {
		drawCircle(43.0, -80.0, 4, "fill: rgb(123, 255, 23)")
		drawCircle(-43.0, 80.0, 4, "fill: rgb(123, 255, 23)")
		drawCircle(60.0, 0.0, 4, "fill: rgb(123, 255, 223)")
		drawCircle(30.0, 0.0, 4, "fill: rgb(123, 255, 223)")
		drawCircle(0.0, 0.0, 4, "fill: rgb(123, 255, 223)")
		drawCircle(-30.0, 0.0, 4, "fill: rgb(0, 255, 223)")
		drawCircle(-60.0, 0.0, 4, "fill: rgb(0, 255, 223)")
	}

	if drawBorders {
		log.Println("TODO: Place city states first and grow empires from city states?")
		drawPath(m.GetCustomBorders(m.CityStates.Regions), true, "class=\"cityborder\"")
		drawPath(m.GetCustomBorders(m.Empires.Regions), true, "class=\"border\"")
	}

	if drawLakeBorders {
		drawPath(m.GetLakeBorders(), true, "class=\"lake\"")
	}

	if drawLandmassContour {
		drawPath(m.GetLandmassBorders(), true, "class=\"contour\"")
	}

	// Rivers (based on regions)
	if drawRiversA {
		drawPath(m.GetRivers(0.001), false, "class=\"river\"")

		// Skip frozen regions
		// TODO: Fix maxElev caching!!!
		// if m.getRTemperature(rivseg, maxR) < 0 {
		//	continue
		// }
		//
		// Alternative:
		//
		// valMois := em.r_moisture[rivseg] / maxMois
		// if genbiome.GetWhittakerModBiome(int(m.getRTemperature(rivseg, maxR)), int(valMois*45)) == WhittakerModBiomeSnow {
		// 	continue
		// }
	}

	if drawTradeRoutes {
		paths, _ := m.GetTradeRoutes()
		drawPath(paths, false, "class=\"traderoute\"")
	}

	// Rivers (based on triangles)
	if drawRiversB {
		for i := 0; i < m.SphereMesh.NumSides; i++ {
			if m.SideFlow[i] < 10000 {
				continue
			}
			inner_t := m.SphereMesh.S_inner_t(i)
			outer_t := m.SphereMesh.S_outer_t(i)
			if m.TriElevation[inner_t] < 0 && m.TriElevation[outer_t] < 0 {
				continue
			}
			x1, y1 := latLonToPixels(m.TriLatLon[inner_t][0], m.TriLatLon[inner_t][1], zoom)
			x2, y2 := latLonToPixels(m.TriLatLon[outer_t][0], m.TriLatLon[outer_t][1], zoom)
			if math.Abs(x1-x2) > float64(size)/2 || math.Abs(y1-y2) > float64(size)/2 {
				continue
			}
			svg.Line(int(x1), int(y1), int(x2), int(y2), "class=\"river\"")
		}
	}

	// Sinks
	if drawSinks {
		dh := m.Downhill.GetValues()
		for r, rdh := range dh {
			if rdh < 0 && m.Drainage[r] < 0 && elevs[r] > 0 {
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 2, "fill: rgb(0, 255, 0)")
			}
		}
	}

	if drawWindOrder {
		wind_sort, ord := m.GetWindSortOrder()
		minFlux, maxFlux := utils.MinMax(wind_sort)
		for _, r := range ord {
			rdh := wind_sort[r]
			col := genGreen((rdh - minFlux) / (maxFlux - minFlux))
			drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.R, col.R))
		}
	}

	if drawWindDir {
		windAng := make([]float64, m.SphereMesh.NumRegions)
		for i, vec := range m.RegionToWindVec {
			windAng[i] = math.Atan2(vec[0], vec[1])
		}
		minFlux, maxFlux := utils.MinMax(windAng)
		for r, rdh := range windAng {
			col := genGreen((rdh - minFlux) / (maxFlux - minFlux))
			drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.R, col.R))
		}
	}

	if drawPlateCompression {
		var minComp, maxComp float64
		for _, comp := range m.RegionCompression {
			if comp < minComp {
				minComp = comp
			}
			if comp > maxComp {
				maxComp = comp
			}
		}
		for _, r := range m.Mountain_r {
			drawCircle(m.LatLon[r][0], m.LatLon[r][1], 2, "fill: rgb(255, 128, 128)")
		}
		for _, r := range m.Coastline_r {
			drawCircle(m.LatLon[r][0], m.LatLon[r][1], 2, "fill: rgb(128, 255, 128)")
		}
		for _, r := range m.Ocean_r {
			drawCircle(m.LatLon[r][0], m.LatLon[r][1], 2, "fill: rgb(128, 128, 255)")
		}
		for r := 0; r < m.SphereMesh.NumRegions; r++ {
			if m.RegionCompression[r] != 0 && maxComp > minComp {
				col := genGreen((m.RegionCompression[r] - minComp) / (maxComp - minComp))
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.R, col.R))
			}
		}
	}

	if drawFlux {
		flux := m.Flux.GetValues()
		maxFlux := m.Flux.Max
		if maxFlux > 0 {
			for r, rdh := range flux {
				if rdh > 0 {
					col := genGreen(rdh / maxFlux)
					drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.R, col.R))
				}
			}
		}
	}

	if drawHumidity {
		moists := m.Moisture.GetValues()
		minHumid, maxHumid := m.Moisture.Min, m.Moisture.Max
		for r, rdh := range moists {
			if rdh > 0 && maxHumid > minHumid {
				col := genGreen((rdh - minHumid) / (maxHumid - minHumid))
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.R, col.R))
			}
		}
	}

	if drawRainfall {
		rains := m.Rainfall.GetValues()
		minRain, maxRain := m.Rainfall.Min, m.Rainfall.Max
		for r, rdh := range rains {
			if rdh > 0 && maxRain > minRain {
				col := genGreen((rdh - minRain) / (maxRain - minRain))
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.R, col.R))
			}
		}
	}

	if drawErosion {
		er := m.GetErosionRate()
		minEr, maxEr := utils.MinMax(er)
		if maxEr > minEr {
			for r, val := range er {
				if val > 0 {
					col := genBlue((val - minEr) / (maxEr - minEr))
					drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.G, col.G))
				}
			}
		}
	}

	if drawErosion2 {
		er := m.GetErosionRate2()
		minEr, maxEr := utils.MinMax(er)
		if maxEr > minEr {
			for r, val := range er {
				if val > 0 {
					col := genBlue((val - minEr) / (maxEr - minEr))
					drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.G, col.G))
				}
			}
		}
	}

	if drawAltitude {
		minHeight, maxHeight := m.Elevation.Min, m.Elevation.Max
		minHeight = 0
		for r, rdh := range m.Elevation.GetValues() {
			if rdh > 0 && r%2 == 0 {
				col := genBlue((rdh - minHeight) / (maxHeight - minHeight))
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.G, col.G))
			}
		}
	}

	if drawTemperature {
		for r, rdh := range m.Elevation.GetValues() {
			if rdh > 0 && r%2 == 0 {
				t := m.GetRegTemperature(r)
				col := genBlue((t - geo.MinTemp) / (geo.MaxTemp - geo.MinTemp))
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.G, col.G))
			}
		}
	}

	if drawBelow {
		for r, pVal := range m.Elevation.GetValues() {
			if pVal <= 0 {
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 2, "fill: rgb(0, 0, 255)")
			}
		}
	}

	// Water pools
	if drawPools {
		for r, pVal := range m.Waterpool {
			if pVal > 0 {
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 2, "fill: rgb(0, 0, 255)")
			}
		}
	}

	if drawDrains {
		drains := make(map[int]bool)
		for r, drain := range m.Drainage {
			if drain >= 0 {
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, "fill: rgb(255, 0, 255)")
			}
			if drain != -1 {
				drains[drain] = true
			}
		}
		for r := range drains {
			drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, "fill: rgb(255, 255, 0)")
		}
	}

	if drawResources {

		// NOTE: This sucks right now.
		resources := m.Resources
		radius := 1
		count := make([]int, len(resources))
		grad := colorgrad.Rainbow()
		cols := grad.Colors(uint(len(resources)))
		for i, res := range resources {
			cr, cg, cb, _ := cols[i].RGBA()
			col := fmt.Sprintf("fill: rgb(%d, %d, %d)", cr/(0xffff/255), cg/(0xffff/255), cb/(0xffff/255))
			for r, t := range m.Location[res] {
				if t {
					count[i]++
					drawCircle(m.LatLon[r][0], m.LatLon[r][1], radius, col)
				}
			}
		}
		for i, res := range resources {
			log.Printf("Resource %s: %d", res.Name, count[i])
		}
	}

	// Cities
	if drawCities {
		for i, r := range m.Cities.Objects {
			radius := 2
			class := "class=\"city\""
			col := "fill: rgb(255, 165, 0)"

			// Capital cities are bigger!
			if i < m.NumEmpires {
				radius = 4
				class = "class=\"capital\""
				col = "fill: rgb(255, 0, 0)"
			}
			drawCircle(m.LatLon[r.ID][0], m.LatLon[r.ID][1], radius, col)
			drawText(m.LatLon[r.ID][0], m.LatLon[r.ID][1], r.Name, class)
		}
		// TODO: Move labels to avoid overlap.
	}

	if drawCityscore {
		scores := m.CalcCityScore(m.GetFitnessCityDefault(), func() []int { return nil })
		minScore, maxScore := utils.MinMax(scores)
		for r, score := range scores {
			col := genBlue((score - minScore) / (maxScore - minScore))
			drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, fmt.Sprintf("fill: rgb(%d, %d, %d)", col.R, col.G, col.G))
		}
	}

	if drawMountains {
		for r := 0; r < m.SphereMesh.NumRegions; r++ {
			if m.RegionIsMountain[r] {
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 1, "fill: rgb(0, 0, 0)")
			}
		}
	}

	if drawVolcanoes {
		for r := 0; r < m.SphereMesh.NumRegions; r++ {
			if m.RegionIsVolcano[r] {
				drawCircle(m.LatLon[r][0], m.LatLon[r][1], 2, "fill: rgb(235, 52, 155)")
			}
		}
	}

	svg.End()
	return bw.Flush()
}

func svgGenD(path [][2]float64) string {
	var b strings.Builder
	b.Grow(len(path) * 24)
	for i, p := range path {
		if i == 0 {
			fmt.Fprintf(&b, "M %f,%f", p[0], p[1])
			continue
		}
		fmt.Fprintf(&b, "L %f,%f", p[0], p[1])
	}
	return b.String()
}

// ExportWebp renders a 366-frame seasonal WebP animation and writes it to name.
// Note: This advances the map calendar/simulation by 366 ticks.
func (m *Map) ExportWebp(name string) error {
	zoom := 1
	size := sizeFromZoom(zoom)
	webpanim := webpanimation.NewWebpAnimation(size, size, 0)
	webpanim.WebPAnimEncoderOptions.SetKmin(9)
	webpanim.WebPAnimEncoderOptions.SetKmax(17)
	defer webpanim.ReleaseMemory()
	webpConfig := webpanimation.NewWebpConfig()
	webpConfig.SetLossless(1)

	timeline := 0
	timestep := 50

	for i := 0; i < 366; i++ {
		m.Tick()
		if err := webpanim.AddFrame(m.getImage(false, true), timeline, webpConfig); err != nil {
			return err
		}
		timeline += timestep
	}

	if err := webpanim.AddFrame(nil, timeline, webpConfig); err != nil {
		return err
	}

	f, err := os.Create(name)
	if err != nil {
		return err
	}
	if err = webpanim.Encode(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (m *Map) getImage(drawTerritories, drawSeasonalBiome bool) image.Image {
	colorGrad := colorgrad.Rainbow()
	terrToColor := make(map[int]int)
	terr := m.Cities.Objects[:min(m.NumCityStates, len(m.Cities.Objects))]
	territory := m.CityStates.Regions
	//terr := m.Cultures
	//territory := m.RegionToCulture
	for i, c := range terr {
		terrToColor[c.ID] = i
		// log.Printf("%d: %s %f", i, c.Type, c.Expansionism)
	}
	cols := colorGrad.Colors(uint(len(terr)))

	zoom := 1
	size := sizeFromZoom(zoom)
	// Create a colored image of the given width and height.
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	min, max := m.Elevation.Min, m.Elevation.Max
	elevs := m.Elevation.GetValues()
	rains := m.Rainfall.GetValues()
	maxRain := m.Rainfall.Max
	flux := m.Flux.GetValues()
	for r := 0; r < m.SphereMesh.NumRegions; r++ {
		lat := m.LatLon[r][0]
		lon := m.LatLon[r][1]
		// log.Println(lat, lon)
		x, y := latLonToPixels(lat, lon, zoom)
		val := (elevs[r] - min) / (max - min)
		var col color.NRGBA
		if elev := elevs[r]; elev <= 0 || m.Waterpool[r] > 0 || flux[r] > 1000 {
			col = genBlue(val)
		} else {
			valElev := elev / max
			// Hacky: Modify elevation based on latitude to compensate for colder weather at the poles and warmer weather at the equator.
			// valElev := math.Max(math.Min((elev/max)+(math.Sqrt(math.Abs(lat)/90.0)-0.5), max), 0)
			valMois := rains[r] / maxRain
			if drawTerritories && territory[r] > 0 {
				if cIdx, ok := terrToColor[territory[r]]; ok && cIdx < len(cols) {
					cr, cg, cb, _ := cols[cIdx].RGBA()
					col.R = uint8(cr >> 8)
					col.G = uint8(cg >> 8)
					col.B = uint8(cb >> 8)
					col.A = 255
				}
			} else if drawSeasonalBiome {
				temMin, temMax := m.GetMinMaxTemperature(lat)
				temAvg := (temMin + temMax) / 2
				col = genbiome.GetWhittakerModBiomeColor(int(temAvg-geo.GetTempFalloffFromAltitude(geo.MaxAltitudeFactor*valElev)), int(valMois*geo.MaxPrecipitation), val)
			} else {
				col = geo.GetWhittakerModBiomeColor(lat, valElev, valMois, val)
			}
			// col = GetWhittakerModBiomeColor(int(getMeanAnnualTemp(lat)-getTempFalloffFromAltitude(8850*valElev)), int(valMois*45), val)
		}
		// Above a certain latitude, we need to draw more pixels since the
		// distance between regions increases due to the mercator projection.
		// NOTE: I know this is dumb. Don't judge me.
		if math.Abs(lat) > 60 {
			img.Set(int(x)+1, int(y), col)
		}
		if math.Abs(lat) > 70 {
			img.Set(int(x)+2, int(y), col)
		}
		if math.Abs(lat) > 75 {
			img.Set(int(x)+3, int(y), col)
		}
		if math.Abs(lat) > 80 {
			img.Set(int(x)+4, int(y), col)
		}
		if math.Abs(lat) > 85 {
			img.Set(int(x)+5, int(y), col)
		}
		img.Set(int(x), int(y), col)
	}
	return img
}

// ExportPng renders a PNG overview of the map and writes it to name.
func (m *Map) ExportPng(name string) error {
	img := m.getImage(true, false)

	f, err := os.Create(name)
	if err != nil {
		return err
	}

	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}

	return f.Close()
}

// ExportOBJ exports the planetary mesh as a Wavefront OBJ file to path.
func (m *Map) ExportOBJ(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 256*1024)
	drawPlates := false
	drawRivers := false

	elevs := m.Elevation.GetValues()

	// Vertices
	for i := 0; i < len(m.XYZ); i += 3 {
		ve := various.ConvToVec3(m.XYZ[i:]).Mul(1.0 + 0.01*(elevs[i/3]+m.Waterpool[i/3]))
		if _, err := fmt.Fprintf(w, "v %f %f %f \n", ve.X, ve.Y, ve.Z); err != nil {
			return err
		}
	}

	// Triangle vertices
	if drawPlates || drawRivers {
		for i := 0; i < len(m.TriXYZ); i += 3 {
			ve := various.ConvToVec3(m.TriXYZ[i:]).Mul(1.03 + 0.01*m.TriElevation[i/3])
			if _, err := fmt.Fprintf(w, "v %f %f %f \n", ve.X, ve.Y, ve.Z); err != nil {
				return err
			}
		}
	}

	// Globe faces
	for i := 0; i < len(m.SphereMesh.Triangles); i += 3 {
		if _, err := fmt.Fprintf(w, "f %d %d %d \n", m.SphereMesh.Triangles[i]+1, m.SphereMesh.Triangles[i+1]+1, m.SphereMesh.Triangles[i+2]+1); err != nil {
			return err
		}
	}

	// Rivers
	if drawRivers {
		baseOffset := len(m.XYZ) / 3
		for i := 0; i < m.SphereMesh.NumSides; i++ {
			if m.SideFlow[i] > 1 {
				inner_t := m.SphereMesh.S_inner_t(i)
				outer_t := m.SphereMesh.S_outer_t(i)
				if m.TriElevation[inner_t] < 0 && m.TriElevation[outer_t] < 0 {
					continue
				}
				if _, err := fmt.Fprintf(w, "l %d %d \n", baseOffset+inner_t+1, baseOffset+outer_t+1); err != nil {
					return err
				}
			}
		}
	}

	// Plates
	if drawPlates {
		baseOffset := len(m.XYZ) / 3
		for s := 0; s < m.SphereMesh.NumSides; s++ {
			begin_r := m.SphereMesh.S_begin_r(s)
			end_r := m.SphereMesh.S_end_r(s)
			if m.RegionToPlate[begin_r] != m.RegionToPlate[end_r] {
				inner_t := m.SphereMesh.S_inner_t(s)
				outer_t := m.SphereMesh.S_outer_t(s)
				if _, err := fmt.Fprintf(w, "l %d %d \n", baseOffset+inner_t+1, baseOffset+outer_t+1); err != nil {
					return err
				}
			}
		}
	}
	return w.Flush()
}
