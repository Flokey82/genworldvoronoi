package noise

import (
	"encoding/binary"
	"io"

	"github.com/Flokey82/genworldvoronoi/various"
	"github.com/ojrac/opensimplex-go"
)

var byteorder = binary.LittleEndian

// WriteTo serializes the Noise configuration to w, implementing io.WriterTo.
func (n *Noise) WriteTo(w io.Writer) (int64, error) {
	cw := &countingWriter{w: w}
	if err := binary.Write(cw, byteorder, int64(n.Octaves)); err != nil {
		return cw.n, err
	}
	if err := binary.Write(cw, byteorder, n.Persistence); err != nil {
		return cw.n, err
	}
	if err := binary.Write(cw, byteorder, n.Seed); err != nil {
		return cw.n, err
	}
	if err := various.WriteFloatSlice(cw, n.Amplitudes); err != nil {
		return cw.n, err
	}
	return cw.n, nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	written, err := c.w.Write(p)
	c.n += int64(written)
	return written, err
}

// ReadNoise deserializes a Noise configuration from r.
func ReadNoise(r io.Reader) (*Noise, error) {
	n := &Noise{}

	// Read the number of octaves, persistence, and amplitudes, as well as the
	// seed. From this, we can reconstruct the noise function.
	var octaves int64
	if err := binary.Read(r, byteorder, &octaves); err != nil {
		return nil, err
	}
	n.Octaves = int(octaves)
	if err := binary.Read(r, byteorder, &n.Persistence); err != nil {
		return nil, err
	}
	if err := binary.Read(r, byteorder, &n.Seed); err != nil {
		return nil, err
	}

	// Read the amplitudes.
	amps, err := various.ReadFloatSlice(r)
	if err != nil {
		return nil, err
	}
	n.Amplitudes = amps
	for _, amp := range amps {
		n.sumOfAmplitudes += amp
	}

	n.OS = opensimplex.NewNormalized(n.Seed)

	return n, nil
}
