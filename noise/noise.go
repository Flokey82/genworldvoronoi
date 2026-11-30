package noise

import (
	"math"

	"github.com/ojrac/opensimplex-go"
)

// Noise is a wrapper for opensimplex.Noise, initialized with
// a given seed, persistence, and number of octaves.
type Noise struct {
	Octaves         int
	Persistence     float64
	Amplitudes      []float64
	Seed            int64
	OS              opensimplex.Noise
	sumOfAmplitudes float64
}

// NewNoise returns a new Noise.
func NewNoise(octaves int, persistence float64, seed int64) *Noise {
	n := &Noise{
		Octaves:     octaves,
		Persistence: persistence,
		Amplitudes:  make([]float64, octaves),
		Seed:        seed,
		OS:          opensimplex.NewNormalized(seed),
	}

	// Initialize the amplitudes and precompute their sum.
	for i := range n.Amplitudes {
		amp := math.Pow(persistence, float64(i))
		n.Amplitudes[i] = amp
		n.sumOfAmplitudes += amp
	}

	return n
}

func (n *Noise) amplitudeSum() float64 {
	if n.sumOfAmplitudes != 0 {
		return n.sumOfAmplitudes
	}
	var sum float64
	for octave := 0; octave < n.Octaves && octave < len(n.Amplitudes); octave++ {
		sum += n.Amplitudes[octave]
	}
	if sum == 0 {
		return 1
	}
	n.sumOfAmplitudes = sum
	return sum
}

// Eval3 returns the noise value at the given point.
func (n *Noise) Eval3(x, y, z float64) float64 {
	var sum float64
	for octave := 0; octave < n.Octaves; octave++ {
		fFreq := float64(int(1) << octave)
		sum += n.Amplitudes[octave] * n.OS.Eval3(x*fFreq, y*fFreq, z*fFreq)
	}
	return sum / n.amplitudeSum()
}

// Eval2 returns the noise value at the given point.
func (n *Noise) Eval2(x, y float64) float64 {
	var sum float64
	for octave := 0; octave < n.Octaves; octave++ {
		fFreq := float64(int(1) << octave)
		sum += n.Amplitudes[octave] * n.OS.Eval2(x*fFreq, y*fFreq)
	}
	return sum / n.amplitudeSum()
}

// PlusOneOctave returns a new Noise with one more octave.
func (n *Noise) PlusOneOctave() *Noise {
	return NewNoise(n.Octaves+1, n.Persistence, n.Seed)
}
