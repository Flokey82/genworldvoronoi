package genworldvoronoi

import (
	"image/color"
	"math"

	"github.com/Flokey82/genworldvoronoi/various"
)

var initRegionSlice = various.InitRegionSlice

func clampUnit(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// genBlue returns a blue color with the given intensity (0.0-1.0).
func genBlue(intensity float64) color.NRGBA {
	v := uint8(clampUnit(intensity) * 255)
	return color.NRGBA{
		R: v,
		G: v,
		B: 255,
		A: 255,
	}
}

// genGreen returns a green color with the given intensity (0.0-1.0).
func genGreen(intensity float64) color.NRGBA {
	c := clampUnit(intensity)
	return color.NRGBA{
		R: uint8(c * 255),
		B: uint8((1 - c) * 255),
		G: 255,
		A: 255,
	}
}

// genColor scales col's RGB channels by intensity (clamped to [0, 1]).
func genColor(col color.Color, intensity float64) color.Color {
	scale := clampUnit(intensity)
	cr, cg, cb, _ := col.RGBA()
	return color.NRGBA{
		R: uint8(scale * float64(cr>>8)),
		G: uint8(scale * float64(cg>>8)),
		B: uint8(scale * float64(cb>>8)),
		A: 255,
	}
}
