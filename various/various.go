package various

import (
	"math"
	"sort"

	"github.com/Flokey82/go_gens/utils"
)

// IsInIntList returns true if the given int is in the given slice.
func IsInIntList(l []int, i int) bool {
	for _, v := range l {
		if v == i {
			return true
		}
	}
	return false
}

// RoundToDecimals rounds the given float to the given number of decimals.
func RoundToDecimals(v, d float64) float64 {
	m := math.Pow(10, d)
	return math.Round(v*m) / m
}

// MergeIndexSegments matches up the ends of undirected segments (region pairs)
// in O(E) time and returns continuous chains of connected regions, stopping
// chains at junctions (degree != 2).
func MergeIndexSegments(segs [][2]int) [][]int {
	if len(segs) == 0 {
		return nil
	}
	type edgeRef struct {
		to  int
		idx int
	}
	adj := make(map[int][]edgeRef, len(segs))
	for i, seg := range segs {
		adj[seg[0]] = append(adj[seg[0]], edgeRef{to: seg[1], idx: i})
		adj[seg[1]] = append(adj[seg[1]], edgeRef{to: seg[0], idx: i})
	}
	used := make([]bool, len(segs))
	var paths [][]int

	nextUnused := func(node int) (int, int, bool) {
		if len(adj[node]) != 2 {
			return 0, 0, false
		}
		for _, e := range adj[node] {
			if !used[e.idx] {
				return e.to, e.idx, true
			}
		}
		return 0, 0, false
	}

	for i, seg := range segs {
		if used[i] {
			continue
		}
		used[i] = true

		// Extend backward from seg[0].
		var prefix []int
		cur := seg[0]
		for {
			next, eIdx, ok := nextUnused(cur)
			if !ok {
				break
			}
			used[eIdx] = true
			prefix = append(prefix, next)
			cur = next
		}

		// Build path: reversed(prefix) + [seg[0], seg[1]] + forward extension.
		path := make([]int, 0, len(prefix)+2)
		for j := len(prefix) - 1; j >= 0; j-- {
			path = append(path, prefix[j])
		}
		path = append(path, seg[0], seg[1])

		cur = seg[1]
		for {
			next, eIdx, ok := nextUnused(cur)
			if !ok {
				break
			}
			used[eIdx] = true
			path = append(path, next)
			cur = next
		}
		paths = append(paths, path)
	}
	return paths
}

// MergeDirectedSegments takes a slice of directed edges (from -> to) and returns
// ordered paths following the direction of flow (upstream -> downstream).
// It preserves edge direction, starts traces at nodes with no incoming edges,
// and handles remaining edges (including cycles) as best-effort paths.
func MergeDirectedSegments(segs [][2]int) [][]int {
	// Build outgoing adjacency and incoming counts.
	out := make(map[int][]int)
	inCnt := make(map[int]int)
	nodes := make(map[int]bool)
	for _, s := range segs {
		a, b := s[0], s[1]
		out[a] = append(out[a], b)
		inCnt[b]++
		nodes[a] = true
		nodes[b] = true
	}

	// Track visited directed edges to avoid duplicating paths.
	visited := make(map[int]map[int]bool)
	markVisited := func(a, b int) {
		if visited[a] == nil {
			visited[a] = make(map[int]bool)
		}
		visited[a][b] = true
	}
	isVisited := func(a, b int) bool {
		if visited[a] == nil {
			return false
		}
		return visited[a][b]
	}

	var paths [][]int

	// 1) Start traces at nodes with no incoming edges (true sources).
	for n := range nodes {
		if inCnt[n] != 0 {
			continue
		}
		outs := out[n]
		if len(outs) == 0 {
			continue
		}
		for _, nb := range outs {
			if isVisited(n, nb) {
				continue
			}
			path := []int{n, nb}
			markVisited(n, nb)
			cur := nb
			seen := map[int]bool{n: true, nb: true}
			for {
				nbs := out[cur]
				if len(nbs) != 1 {
					break
				}
				nx := nbs[0]
				if isVisited(cur, nx) {
					break
				}
				if seen[nx] {
					// cycle detected; append and stop
					path = append(path, nx)
					markVisited(cur, nx)
					break
				}
				path = append(path, nx)
				markVisited(cur, nx)
				seen[nx] = true
				cur = nx
			}
			paths = append(paths, path)
		}
	}

	// 2) Handle any remaining unvisited edges (cycles, components without sources).
	for _, s := range segs {
		a, b := s[0], s[1]
		if isVisited(a, b) {
			continue
		}
		path := []int{a, b}
		markVisited(a, b)
		cur := b
		seen := map[int]bool{a: true, b: true}
		for {
			nbs := out[cur]
			if len(nbs) != 1 {
				break
			}
			nx := nbs[0]
			if isVisited(cur, nx) {
				break
			}
			if seen[nx] {
				path = append(path, nx)
				markVisited(cur, nx)
				break
			}
			path = append(path, nx)
			markVisited(cur, nx)
			seen[nx] = true
			cur = nx
		}
		paths = append(paths, path)
	}

	return paths
}

// ConvToMap converts a slice of ints into a map of ints to bools.
func ConvToMap(in []int) map[int]bool {
	res := make(map[int]bool)
	for _, v := range in {
		res[v] = true
	}
	return res
}

// ConvToArray converts a map of ints to bools into a slice of ints.
func ConvToArray(in map[int]bool) []int {
	var res []int
	for v := range in {
		res = append(res, v)
	}
	sort.Ints(res)
	return res
}

// InitFloatSlice returns a slice of floats of the given size, initialized to -1.
func InitFloatSlice(size int) []float64 {
	return InitSlice[float64](size)
}

// InitRegionSlice returns a slice of ints of the given size, initialized to -1.
func InitRegionSlice(size int) []int {
	return InitSlice[int](size)
}

// InitTimeSlice returns a slice of int64s of the given size, initialized to -1.
func InitTimeSlice(size int) []int64 {
	return InitSlice[int64](size)
}

// InitSlice returns a slice of the given type of the given size, initialized to -1.
func InitSlice[V utils.Number](size int) []V {
	res := make([]V, size)
	for i := range res {
		res[i] = -1
	}
	return res
}
