package various

import (
	"math"

	"github.com/Flokey82/go_gens/vectors"
)

var Zero2 = [2]float64{0, 0}

// Dist2 returns the eucledian distance between two points.
func Dist2(a, b [2]float64) float64 {
	xDiff := a[0] - b[0]
	yDiff := a[1] - b[1]
	return math.Sqrt(xDiff*xDiff + yDiff*yDiff)
}

// Dot2 returns the dot product of two vectors.
func Dot2(a, b [2]float64) float64 {
	return a[0]*b[0] + a[1]*b[1]
}

// Len2 returns the length of the given vector.
func Len2(a [2]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1])
}

// Normalize2 returns the unit-length vector in the direction of a, or {0, 0}
// if a has zero length.
func Normalize2(a [2]float64) [2]float64 {
	mag := Len2(a)
	if mag == 0 {
		return [2]float64{}
	}
	inv := 1.0 / mag
	return [2]float64{
		a[0] * inv,
		a[1] * inv,
	}
}

// Angle2 returns the angle in radians between two vectors, or 0 if either
// vector has zero length.
func Angle2(a, b [2]float64) float64 {
	denom := Len2(a) * Len2(b)
	if denom == 0 {
		return 0
	}
	cos := Dot2(a, b) / denom
	if cos > 1 {
		cos = 1
	} else if cos < -1 {
		cos = -1
	}
	return math.Acos(cos)
}

// Add2 returns the sum of two vectors.
func Add2(a, b [2]float64) [2]float64 {
	return [2]float64{
		a[0] + b[0],
		a[1] + b[1],
	}
}

// Scale2 returns the scaled vector of the given vector.
func Scale2(v [2]float64, s float64) [2]float64 {
	return [2]float64{
		v[0] * s,
		v[1] * s,
	}
}

func SetMagnitude2(v [2]float64, mag float64) [2]float64 {
	oldMag := math.Sqrt(v[0]*v[0] + v[1]*v[1])
	if oldMag == 0 {
		return v
	}
	return [2]float64{v[0] * mag / oldMag, v[1] * mag / oldMag}
}

// Normal2 returns the unit-length vector in the direction of v, or {0, 0}
// if v has zero length.
func Normal2(v [2]float64) [2]float64 {
	return Normalize2(v)
}

// Rotate2 returns the rotated vector of the given vector.
func Rotate2(v [2]float64, angle float64) [2]float64 {
	sin := math.Sin(angle)
	cos := math.Cos(angle)
	return [2]float64{
		v[0]*cos - v[1]*sin,
		v[0]*sin + v[1]*cos,
	}
}

// Cross2 returns the cross product of two vectors.
func Cross2(a, b [2]float64) float64 {
	return a[0]*b[1] - a[1]*b[0]
}

// Sub2 returns the difference of two vectors.
func Sub2(a, b [2]float64) [2]float64 {
	return [2]float64{
		a[0] - b[0],
		a[1] - b[1],
	}
}

// DistToSegment2 returns the distance between a point p and a line
// segment defined by the points v and w.
func DistToSegment2(v, w, p [2]float64) float64 {
	l2 := Dist2(v, w)
	if l2 == 0 {
		// If the line segment has a length of 0, we can just return
		// the distance between the point and any of the two line
		// segment points.
		return Dist2(p, v)
	}
	t := math.Max(0, math.Min(1, ((p[0]-v[0])*(w[0]-v[0])+(p[1]-v[1])*(w[1]-v[1]))/(l2*l2)))
	return Dist2(p, [2]float64{v[0] + t*(w[0]-v[0]), v[1] + t*(w[1]-v[1])})
}

// ConvToVec3 converts a float slice containing 3 values into a vectors.Vec3.
func ConvToVec3(xyz []float64) vectors.Vec3 {
	return vectors.Vec3{
		X: xyz[0],
		Y: xyz[1],
		Z: xyz[2],
	}
}
