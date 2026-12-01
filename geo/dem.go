package geo

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
)

// LoadEarthHeightmapImages loads an equirectangular planetary topography image
// (and optional bathymetry image, e.g. NASA Visible Earth / GEBCO 5400x2700)
// and samples it cleanly onto the spherical mesh coordinates in latLon.
//
// Image conventions (matching NASA Blue Marble GEBCO):
//   - Equirectangular projection: x=0 -> -180° lon, x=W -> +180° lon; y=0 -> +90° lat, y=H -> -90° lat.
//   - Topography: 0 = sea level / ocean, 255 = highest peaks (~6400-8848m).
//   - Bathymetry (optional): 255 = land / sea level, 0 = deepest trenches (~-10900m).
//
// Uses sign-preserving 3x3 Gaussian anti-aliasing so coastlines stay razor-sharp
// while eliminating 8-bit quantization staircasing on lowland basins & shelves.
func LoadEarthHeightmapImages(latLon [][2]float64, topoPath, bathyPath string) ([]float64, error) {
	topoGray, tw, th, err := loadGrayscaleImage(topoPath)
	if err != nil {
		return nil, fmt.Errorf("load topography image %q: %w", topoPath, err)
	}

	var bathyGray []uint8
	var bw, bh int
	if bathyPath != "" {
		bathyGray, bw, bh, err = loadGrayscaleImage(bathyPath)
		if err != nil {
			return nil, fmt.Errorf("load bathymetry image %q: %w", bathyPath, err)
		}
	}

	elevs := make([]float64, len(latLon))
	// 3x3 Gaussian weights for smooth anti-aliased same-sign elevation sampling.
	var kOff = [9][2]int{
		{-1, -1}, {0, -1}, {1, -1},
		{-1, 0}, {0, 0}, {1, 0},
		{-1, 1}, {0, 1}, {1, 1},
	}
	var kWt = [9]float64{
		1, 2, 1,
		2, 4, 2,
		1, 2, 1,
	}

	sampleByte := func(buf []uint8, w, h, x, y int) uint8 {
		x %= w
		if x < 0 {
			x += w
		}
		if y < 0 {
			y = 0
		} else if y >= h {
			y = h - 1
		}
		return buf[y*w+x]
	}

	isLandAt := func(tx, ty, bx, by int) bool {
		tv := sampleByte(topoGray, tw, th, tx, ty)
		if bathyGray == nil {
			return tv >= 2
		}
		bv := sampleByte(bathyGray, bw, bh, bx, by)
		return tv >= 2 || bv >= 255
	}

	for r, ll := range latLon {
		lat, lon := ll[0], ll[1]
		for lon > 180 {
			lon -= 360
		}
		for lon < -180 {
			lon += 360
		}
		u := (lon + 180.0) / 360.0
		v := (90.0 - lat) / 180.0
		if v < 0 {
			v = 0
		} else if v > 1 {
			v = 1
		}

		tx := int(math.Floor(u*float64(tw))) % tw
		if tx < 0 {
			tx += tw
		}
		ty := int(math.Floor(v * float64(th)))
		if ty >= th {
			ty = th - 1
		}

		bx, by := tx, ty
		if bathyGray != nil && (bw != tw || bh != th) {
			bx = int(math.Floor(u*float64(bw))) % bw
			if bx < 0 {
				bx += bw
			}
			by = int(math.Floor(v * float64(bh)))
			if by >= bh {
				by = bh - 1
			}
		}

		if isLandAt(tx, ty, bx, by) {
			var sum, wSum float64
			for i := 0; i < 9; i++ {
				ox, oy := kOff[i][0], kOff[i][1]
				if isLandAt(tx+ox, ty+oy, bx+ox, by+oy) {
					tv := float64(sampleByte(topoGray, tw, th, tx+ox, ty+oy))
					sum += tv * kWt[i]
					wSum += kWt[i]
				}
			}
			avg := sum / math.Max(wSum, 1.0)
			// Normalize to [0.002 .. 1.0] (strictly positive so sea-level lowlands stay dry land).
			e := avg / 255.0
			if e < 0.002 {
				e = 0.002
			}
			elevs[r] = e
		} else if bathyGray != nil {
			var sum, wSum float64
			for i := 0; i < 9; i++ {
				ox, oy := kOff[i][0], kOff[i][1]
				if !isLandAt(tx+ox, ty+oy, bx+ox, by+oy) {
					bv := float64(sampleByte(bathyGray, bw, bh, bx+ox, by+oy))
					sum += bv * kWt[i]
					wSum += kWt[i]
				}
			}
			avg := sum / math.Max(wSum, 1.0)
			// Normalize to [-1.0 .. -0.003] (255 = sea level -> 0 = deepest ocean trench).
			e := -(255.0 - avg) / 255.0
			if e > -0.003 {
				e = -0.003
			}
			elevs[r] = e
		} else {
			elevs[r] = -0.45
		}
	}
	return elevs, nil
}

func loadGrayscaleImage(path string) ([]uint8, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, 0, 0, err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	out := make([]uint8, w*h)

	switch src := img.(type) {
	case *image.Gray:
		for y := 0; y < h; y++ {
			off := (y + bounds.Min.Y - src.Rect.Min.Y) * src.Stride
			row := out[y*w : (y+1)*w]
			copy(row, src.Pix[off+bounds.Min.X-src.Rect.Min.X:off+bounds.Min.X-src.Rect.Min.X+w])
		}
	case *image.YCbCr:
		// Fast path for NASA JPEG images: Y channel is the exact grayscale luminance!
		for y := 0; y < h; y++ {
			off := (y + bounds.Min.Y - src.Rect.Min.Y) * src.YStride
			row := out[y*w : (y+1)*w]
			copy(row, src.Y[off+bounds.Min.X-src.Rect.Min.X:off+bounds.Min.X-src.Rect.Min.X+w])
		}
	default:
		for y := 0; y < h; y++ {
			rowOff := y * w
			for x := 0; x < w; x++ {
				r, g, b, _ := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
				// Standard Rec.601 luminance in [0..255].
				lum := (299*r + 587*g + 114*b + 500) / 1000
				out[rowOff+x] = uint8(lum >> 8)
			}
		}
	}
	return out, w, h, nil
}
