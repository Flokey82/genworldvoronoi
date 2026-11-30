// Package genworldvoronoi provides a spherical Voronoi planetary world
// generator combining geology, climate, biology, and civilization simulation
// with 2D TMS map tiles, GeoJSON overlays, 3D quantized-mesh/heightmap tiles,
// and PNG/SVG/WebP/OBJ exporters.
//
// Tile Coordinates:
// GetTile, GetHeightMapTile, and Get3DTile use TMS (Tile Map Service) Y
// coordinates where y=0 is the southern edge of the map (matching Leaflet's
// tms: true and Cesium's {reverseY}).
package genworldvoronoi
