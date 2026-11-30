package various

import (
	"bytes"
	"math"
	"testing"
)

func TestBinarySliceRoundTrip(t *testing.T) {
	ints := []int{-5, 0, 1, 42, 400000}
	var buf bytes.Buffer
	if err := WriteIntSlice(&buf, ints); err != nil {
		t.Fatalf("WriteIntSlice: %v", err)
	}
	gotInts, err := ReadIntSlice(&buf)
	if err != nil {
		t.Fatalf("ReadIntSlice: %v", err)
	}
	if len(gotInts) != len(ints) {
		t.Fatalf("len mismatch: got %d, want %d", len(gotInts), len(ints))
	}
	for i := range ints {
		if gotInts[i] != ints[i] {
			t.Fatalf("index %d: got %d, want %d", i, gotInts[i], ints[i])
		}
	}

	floats := []float64{-1.5, 0, 3.14159}
	buf.Reset()
	if err := WriteFloatSlice(&buf, floats); err != nil {
		t.Fatalf("WriteFloatSlice: %v", err)
	}
	gotFloats, err := ReadFloatSlice(&buf)
	if err != nil {
		t.Fatalf("ReadFloatSlice: %v", err)
	}
	for i := range floats {
		if gotFloats[i] != floats[i] {
			t.Fatalf("float index %d: got %v, want %v", i, gotFloats[i], floats[i])
		}
	}
}

func TestMergeIndexSegments(t *testing.T) {
	// Single segment must not be dropped.
	single := MergeIndexSegments([][2]int{{1, 2}})
	if len(single) != 1 || len(single[0]) != 2 {
		t.Fatalf("single segment failed: %+v", single)
	}

	// Unordered chain 1-2-3-4 should merge into one 4-node path.
	chain := MergeIndexSegments([][2]int{{2, 3}, {1, 2}, {3, 4}})
	if len(chain) != 1 || len(chain[0]) != 4 {
		t.Fatalf("expected 1 path of len 4, got %+v", chain)
	}
}

func TestVectorSafety(t *testing.T) {
	z := Normalize2([2]float64{0, 0})
	if math.IsNaN(z[0]) || math.IsNaN(z[1]) {
		t.Fatalf("Normalize2(0,0) returned NaN: %v", z)
	}
	a := Angle2([2]float64{0, 0}, [2]float64{1, 0})
	if math.IsNaN(a) || a != 0 {
		t.Fatalf("Angle2 with zero vector returned %v, want 0", a)
	}
	same := Angle2([2]float64{1, 0}, [2]float64{1, 0})
	if math.IsNaN(same) {
		t.Fatalf("Angle2 identical vectors returned NaN")
	}
}
