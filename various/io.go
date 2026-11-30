package various

import (
	"encoding/binary"
	"io"
	"sort"
)

var byteorder = binary.LittleEndian

func WriteMapIntInt(w io.Writer, m map[int]int) error {
	if err := binary.Write(w, byteorder, int64(len(m))); err != nil {
		return err
	}
	// Get the sorted keys.
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	// Write the keys and values.
	for _, k := range keys {
		if err := binary.Write(w, byteorder, int64(k)); err != nil {
			return err
		}
		if err := binary.Write(w, byteorder, int64(m[k])); err != nil {
			return err
		}
	}
	return nil
}

func ReadMapIntInt(r io.Reader) (map[int]int, error) {
	m := make(map[int]int)
	var num int64
	if err := binary.Read(r, byteorder, &num); err != nil {
		return nil, err
	}
	for i := 0; i < int(num); i++ {
		var k, v int64
		if err := binary.Read(r, byteorder, &k); err != nil {
			return nil, err
		}
		if err := binary.Read(r, byteorder, &v); err != nil {
			return nil, err
		}
		m[int(k)] = int(v)
	}
	return m, nil
}

func WriteMapIntFloat64(w io.Writer, m map[int]float64) error {
	if err := binary.Write(w, byteorder, int64(len(m))); err != nil {
		return err
	}
	// Get the sorted keys.
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	// Write the keys and values.
	for _, k := range keys {
		if err := binary.Write(w, byteorder, int64(k)); err != nil {
			return err
		}
		if err := binary.Write(w, byteorder, m[k]); err != nil {
			return err
		}
	}
	return nil
}

func ReadMapIntFloat64(r io.Reader) (map[int]float64, error) {
	m := make(map[int]float64)
	var num int64
	if err := binary.Read(r, byteorder, &num); err != nil {
		return nil, err
	}
	for i := 0; i < int(num); i++ {
		var k int64
		var v float64
		if err := binary.Read(r, byteorder, &k); err != nil {
			return nil, err
		}
		if err := binary.Read(r, byteorder, &v); err != nil {
			return nil, err
		}
		m[int(k)] = v
	}
	return m, nil
}

func WriteMapIntBool(w io.Writer, m map[int]bool) error {
	if err := binary.Write(w, byteorder, int64(len(m))); err != nil {
		return err
	}
	// Get the sorted keys.
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	// Write the keys and values.
	for _, k := range keys {
		if err := binary.Write(w, byteorder, int64(k)); err != nil {
			return err
		}
		if err := binary.Write(w, byteorder, m[k]); err != nil {
			return err
		}
	}
	return nil
}

func ReadMapIntBool(r io.Reader) (map[int]bool, error) {
	m := make(map[int]bool)
	var num int64
	if err := binary.Read(r, byteorder, &num); err != nil {
		return nil, err
	}
	for i := 0; i < int(num); i++ {
		var k int64
		var v bool
		if err := binary.Read(r, byteorder, &k); err != nil {
			return nil, err
		}
		if err := binary.Read(r, byteorder, &v); err != nil {
			return nil, err
		}
		m[int(k)] = v
	}
	return m, nil
}

// WriteFloatSlice serializes a float64 slice with a leading int64 length.
func WriteFloatSlice(w io.Writer, s []float64) error {
	if err := binary.Write(w, byteorder, int64(len(s))); err != nil {
		return err
	}
	if len(s) == 0 {
		return nil
	}
	return binary.Write(w, byteorder, s)
}

// ReadFloatSlice deserializes a float64 slice written by WriteFloatSlice.
func ReadFloatSlice(r io.Reader) ([]float64, error) {
	var num int64
	if err := binary.Read(r, byteorder, &num); err != nil {
		return nil, err
	}
	s := make([]float64, num)
	if num == 0 {
		return s, nil
	}
	if err := binary.Read(r, byteorder, s); err != nil {
		return nil, err
	}
	return s, nil
}

// Write2FloatSlice serializes a [][2]float64 slice with a leading int64 length.
func Write2FloatSlice(w io.Writer, s [][2]float64) error {
	if err := binary.Write(w, byteorder, int64(len(s))); err != nil {
		return err
	}
	if len(s) == 0 {
		return nil
	}
	return binary.Write(w, byteorder, s)
}

// Read2FloatSlice deserializes a [][2]float64 slice written by Write2FloatSlice.
func Read2FloatSlice(r io.Reader) ([][2]float64, error) {
	var num int64
	if err := binary.Read(r, byteorder, &num); err != nil {
		return nil, err
	}
	s := make([][2]float64, num)
	if num == 0 {
		return s, nil
	}
	if err := binary.Read(r, byteorder, s); err != nil {
		return nil, err
	}
	return s, nil
}

// WriteIntSlice serializes an int slice as int64 values with a leading int64 length.
func WriteIntSlice(w io.Writer, s []int) error {
	if err := binary.Write(w, byteorder, int64(len(s))); err != nil {
		return err
	}
	if len(s) == 0 {
		return nil
	}
	buf := make([]int64, len(s))
	for i, v := range s {
		buf[i] = int64(v)
	}
	return binary.Write(w, byteorder, buf)
}

// ReadIntSlice deserializes an int slice written by WriteIntSlice.
func ReadIntSlice(r io.Reader) ([]int, error) {
	var num int64
	if err := binary.Read(r, byteorder, &num); err != nil {
		return nil, err
	}
	s := make([]int, num)
	if num == 0 {
		return s, nil
	}
	buf := make([]int64, num)
	if err := binary.Read(r, byteorder, buf); err != nil {
		return nil, err
	}
	for i, v := range buf {
		s[i] = int(v)
	}
	return s, nil
}
