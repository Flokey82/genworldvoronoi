package genworldvoronoi

import (
	"bytes"
	"encoding/binary"
	"math"

	"github.com/Flokey82/genworldvoronoi/geo"
	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/Flokey82/geoquad"
)

var byteorder = binary.LittleEndian

// GetHeightMapTile renders a 256x256 little-endian uint16 heightmap tile
// (height in 1/5 meter units above -1000m) for the given TMS tile coordinates.
func (m *Map) GetHeightMapTile(x, y, zoom int) []byte {
	const (
		height = 256
		width  = 256
	)

	heightMap := make([]uint16, height*width)

	x, y = wrapTileCoordinates(x, y, zoom)
	tbb := newTileBoundingBox(x, y, zoom)
	la1, lo1, la2, lo2 := tbb.toLatLon()
	tbbWidth := lo2 - lo1
	tbbHeight := la2 - la1
	elevs := m.Elevation.GetValues()

	various.KickOffChunkWorkers(height, func(startY, endY int) {
		outTri := make([]int, 0, 8)
		outRegs := make([]int, 0, 4)
		for yy := startY; yy < endY; yy++ {
			lat := la1 + float64(yy)*tbbHeight/float64(height-1)
			rowOffset := (height - yy - 1) * width
			for xx := 0; xx < width; xx++ {
				lon := lo1 + float64(xx)*tbbWidth/float64(width-1)
				px, py := latLonToPixels(lat, lon, zoom)
				p := [2]float64{px, py}

				var hVal float64
				if closestReg, ok := m.RegQuadTree.FindNearestNeighbor(geoquad.Point{Lat: lat, Lon: lon}); ok {
					cReg := closestReg.Data.(int)
					for _, tri := range m.SphereMesh.R_circulate_t(outTri, cReg) {
						regs := m.SphereMesh.T_circulate_r(outRegs, tri)
						p1x, p1y := latLonToPixels(m.LatLon[regs[0]][0], m.LatLon[regs[0]][1], zoom)
						p2x, p2y := latLonToPixels(m.LatLon[regs[1]][0], m.LatLon[regs[1]][1], zoom)
						p3x, p3y := latLonToPixels(m.LatLon[regs[2]][0], m.LatLon[regs[2]][1], zoom)
						p1 := [2]float64{p1x, p1y}
						p2 := [2]float64{p2x, p2y}
						p3 := [2]float64{p3x, p3y}
						if various.IsPointInTriangle(p1, p2, p3, p) {
							if m.TriElevation[tri] > 0 {
								h := various.CalcHeightInTriangle(p1, p2, p3, p, elevs[regs[0]], elevs[regs[1]], elevs[regs[2]])
								if h > 0 {
									hVal = 5 * geo.MaxAltitudeFactor * h
								}
							}
							break
						}
					}
				}
				heightMap[rowOffset+xx] = uint16(hVal + 1000)
			}
		}
	})

	buf := bytes.NewBuffer(make([]byte, 0, height*width*2))
	_ = binary.Write(buf, byteorder, heightMap)
	return buf.Bytes()
}

// Get3DTile returns the quantized 3D tile for the given x, y, and zoom.
// WARNING: THIS DOES NOT WORK YET!!!!!
func (m *Map) Get3DTile(x, y, zoom int) *Tile3D {
	// Wrap the tile coordinates.
	x, y = wrapTileCoordinates(x, y, zoom)

	// Calculate the bounds of the tile.
	tbb := newTileBoundingBox(x, y, zoom)
	// Get all regions within the tile.
	la1, lo1, la2, lo2 := tbb.toLatLon()

	isLatLonInBounds := func(lat, lon float64) bool {
		return lat >= la1 && lat <= la2 && lon >= lo1 && lon <= lo2
	}

	// Get elevation values.
	elevs := m.Elevation.GetValues()

	// Collect min max elevation of all regions in the tile.
	var minElev, maxElev float64
	var regionsInBounds []int
	for i := 0; i < m.SphereMesh.NumRegions; i++ {
		rLat := m.LatLon[i][0]
		rLon := m.LatLon[i][1]
		if isLatLonInBounds(rLat, rLon) {
			regionsInBounds = append(regionsInBounds, i)
			elev := elevs[i]
			if elev < minElev {
				minElev = elev
			}
			if elev > maxElev {
				maxElev = elev
			}
		}
	}

	t3d := new3DTile(x, y, zoom)

	// Set the minimum and maximum heights of the tile.
	t3d.Header.MinimumHeight = float32(minElev)
	t3d.Header.MaximumHeight = float32(maxElev)

	// The three arrays contain the delta from the previous value that is then zig-zag
	// encoded in order to make small integers, regardless of their sign, use a small
	// number of bits.
	t3d.Vertex.VertexCount = uint32(len(regionsInBounds))
	t3d.Vertex.U = make([]uint16, t3d.Vertex.VertexCount)
	t3d.Vertex.V = make([]uint16, t3d.Vertex.VertexCount)
	t3d.Vertex.Height = make([]uint16, t3d.Vertex.VertexCount)

	uBuffer := make([]int64, t3d.Vertex.VertexCount)
	vBuffer := make([]int64, t3d.Vertex.VertexCount)
	heightBuffer := make([]int64, t3d.Vertex.VertexCount)
	elevRange := maxElev - minElev
	for i, r := range regionsInBounds {
		u := int64((m.LatLon[r][1] - lo1) / (lo2 - lo1) * 32767)
		if u < 0 {
			u = 0
		} else if u > 32767 {
			u = 32767
		}
		v := int64((m.LatLon[r][0] - la1) / (la2 - la1) * 32767)
		if v < 0 {
			v = 0
		} else if v > 32767 {
			v = 32767
		}
		var h int64
		if elevRange > 0 {
			h = int64((elevs[r] - minElev) / elevRange * 32767)
			if h < 0 {
				h = 0
			} else if h > 32767 {
				h = 32767
			}
		}
		uBuffer[i] = u
		vBuffer[i] = v
		heightBuffer[i] = h
	}

	// Delta + zig-zag encode U, V, and Height per quantized-mesh-1.0 specification.
	var prevU, prevV, prevH int64
	for i := 0; i < int(t3d.Vertex.VertexCount); i++ {
		t3d.Vertex.U[i] = uint16(zigZagEncode(uBuffer[i] - prevU))
		t3d.Vertex.V[i] = uint16(zigZagEncode(vBuffer[i] - prevV))
		t3d.Vertex.Height[i] = uint16(zigZagEncode(heightBuffer[i] - prevH))
		prevU = uBuffer[i]
		prevV = vBuffer[i]
		prevH = heightBuffer[i]
	}

	// Build up an region to index map.
	regionToIndex := make(map[int]int)
	for i, r := range regionsInBounds {
		regionToIndex[r] = i
	}

	// Now we have to figure out which triangles we have in the tile.
	var trianglesInBounds []int
	outTri := make([]int, 0, 3)
	for i := 0; i < m.SphereMesh.NumTriangles; i++ {
		triLat := m.TriLatLon[i][0]
		triLon := m.TriLatLon[i][1]
		if isLatLonInBounds(triLat, triLon) {
			// Check if all three vertices are in the tile.
			allInBounds := true
			for _, r := range m.SphereMesh.T_circulate_r(outTri, i) {
				if _, ok := regionToIndex[r]; !ok {
					allInBounds = false
					break
				}
			}
			if allInBounds {
				trianglesInBounds = append(trianglesInBounds, i)
			}
		}
	}

	// The indices are used to specify which vertices are connected by triangles.
	// Each triangle is specified by three indices, which are used to look up the
	// corresponding vertices in the vertex array.
	t3d.Index.TriangleCount = uint32(len(trianglesInBounds))
	t3d.Index.Indices = make([]uint32, t3d.Index.TriangleCount*3)

	for i := 0; i < len(trianglesInBounds); i++ {
		tri := trianglesInBounds[i]
		// Get the three regions that make up the triangle.
		regionIndices := m.SphereMesh.T_circulate_r(outTri, tri)
		// Get the index of the triangle in the tile.
		triIndex := i * 3
		// Get the indices of the three regions in the tile.
		regionIndicesInTile := []int{
			regionToIndex[regionIndices[0]],
			regionToIndex[regionIndices[1]],
			regionToIndex[regionIndices[2]],
		}
		// Set the indices of the triangle.
		t3d.Index.Indices[triIndex] = uint32(regionIndicesInTile[0])
		t3d.Index.Indices[triIndex+1] = uint32(regionIndicesInTile[1])
		t3d.Index.Indices[triIndex+2] = uint32(regionIndicesInTile[2])
	}

	// Following the triangle indices is four more lists of indices.
	// These index lists enumerate the vertices that are on the edges
	// of the tile. It is helpful to know which vertices are on the edges
	// in order to add skirts to hide cracks between adjacent levels of detail.
	// Essentially we will add all the regions that do not have all their neighbors
	// in the tile and depending on where they are we will add them to the
	// appropriate edge list.

	centerLat := (la1 + la2) / 2
	centerLon := (lo1 + lo2) / 2

	for _, r := range regionsInBounds {
		// Get the neighbors of the region.
		neighbors := m.SphereMesh.R_circulate_r(nil, r)
		// Check if all the neighbors are in the tile.
		allInBounds := true
		for _, n := range neighbors {
			if _, ok := regionToIndex[n]; !ok {
				allInBounds = false
				break
			}
		}
		// If not all the neighbors are in the tile then we need to add the region
		// to the appropriate edge list.
		if !allInBounds {
			// Get the index of the region in the tile.
			regionIndex := regionToIndex[r]
			// Get the latitude and longitude of the region.
			//lat := m.LatLon[r][0]
			//lon := m.LatLon[r][1]
			// Check if the region is on the West edge.
			// For this we have to determine if the missing neighbor is to the
			// West of the region.
			for _, n := range neighbors {
				if _, ok := regionToIndex[n]; !ok {
					// Get the latitude and longitude of the neighbor.
					latN := m.LatLon[n][0]
					lonN := m.LatLon[n][1]

					deltaLat := latN - centerLat
					deltaLon := lonN - centerLon

					// Check which delta is larger.
					if math.Abs(deltaLat) > math.Abs(deltaLon) {
						// The delta latitude is larger so the region is on the North or South edge.
						if latN < centerLat {
							t3d.Edge.SouthIndices = append(t3d.Edge.SouthIndices, uint32(regionIndex))
							break
						} else {
							t3d.Edge.NorthIndices = append(t3d.Edge.NorthIndices, uint32(regionIndex))
							break
						}
					} else {
						// The delta longitude is larger so the region is on the East or West edge.
						if lonN < centerLon {
							t3d.Edge.WestIndices = append(t3d.Edge.WestIndices, uint32(regionIndex))
							break
						} else {
							t3d.Edge.EastIndices = append(t3d.Edge.EastIndices, uint32(regionIndex))
							break
						}
					}
				}
			}
		}
	}

	// Update the edge counts.
	t3d.Edge.WestVertexCount = uint32(len(t3d.Edge.WestIndices))
	t3d.Edge.SouthVertexCount = uint32(len(t3d.Edge.SouthIndices))
	t3d.Edge.EastVertexCount = uint32(len(t3d.Edge.EastIndices))
	t3d.Edge.NorthVertexCount = uint32(len(t3d.Edge.NorthIndices))

	return t3d
}

func zigZagEncode(value int64) int64 {
	return (value << 1) ^ (value >> 63)
}

func decodeZigZags(uBuffer, vBuffer, heightBuffer []uint16, vertexCount int) ([]int64, []int64, []int64) {
	var u int64
	var v int64
	var height int64

	uOut := make([]int64, vertexCount)
	for i, v := range uBuffer {
		uOut[i] = int64(v)
	}
	vOut := make([]int64, vertexCount)
	for i, v := range vBuffer {
		vOut[i] = int64(v)
	}
	heightOut := make([]int64, vertexCount)
	for i, v := range heightBuffer {
		heightOut[i] = int64(v)
	}

	zigZagDecode := func(value int64) int64 {
		return (value >> 1) ^ (-(value & 1))
	}

	for i := 0; i < vertexCount; i++ {
		u += zigZagDecode(uOut[i])
		v += zigZagDecode(vOut[i])
		height += zigZagDecode(heightOut[i])

		uOut[i] = u
		vOut[i] = v
		heightOut[i] = height
	}

	return uOut, vOut, heightOut
}
