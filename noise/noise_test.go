package noise

import (
	"bytes"
	"math"
	"testing"
)

func TestNoiseRoundTripAndDeterminism(t *testing.T) {
	n := NewNoise(4, 0.5, 12345)
	v2 := n.Eval2(0.3, 0.7)
	v3 := n.Eval3(0.3, 0.7, -0.2)
	if math.IsNaN(v2) || math.IsNaN(v3) {
		t.Fatalf("noise evaluation returned NaN: v2=%v v3=%v", v2, v3)
	}

	var buf bytes.Buffer
	if _, err := n.WriteTo(&buf); err != nil {
		t.Fatalf("WriteTo failed: %v", err)
	}
	n2, err := ReadNoise(&buf)
	if err != nil {
		t.Fatalf("ReadNoise failed: %v", err)
	}
	if n2.Octaves != n.Octaves || n2.Seed != n.Seed || n2.Persistence != n.Persistence {
		t.Fatalf("round-trip metadata mismatch: got %+v, want %+v", n2, n)
	}
	if got := n2.Eval3(0.3, 0.7, -0.2); got != v3 {
		t.Fatalf("Eval3 mismatch after round-trip: got %v, want %v", got, v3)
	}
}
