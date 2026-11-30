package geo

// assignWaterbodies finds all continous waterbodies and assigns them a unique ID
// and takes note of their respective sizes.
func (m *BaseObject) assignWaterbodies() {
	// Make note of oceans.
	m.Waterbodies = m.getWaterBodies()

	// Note ocean sizes (and small waterbodies below sea level)
	wbSize := make(map[int]int)
	for _, wb := range m.Waterbodies {
		if wb >= 0 {
			wbSize[wb]++ // Only count regions that are set to a valid ID.
		}
	}
	m.WaterbodySize = wbSize
}

// getWaterBodies returns a slice which all regions to enumerated waterbodies/oceans.
//
// NOTE: For regions that are not part of an ocean (elevation above sea level)
// a value of -2 is assigned.
func (m *BaseObject) getWaterBodies() []int {
	elevs := m.Elevation.GetValues()
	// Initialize the waterbody (ocean) mapping.
	done := make([]int, m.SphereMesh.NumRegions)
	for i := range done {
		if elevs[i] > 0 {
			done[i] = -2 // Non-ocean regions above sealevel.
		} else {
			done[i] = -1 // Ocean regions that have not been visited yet.
		}
	}

	out_r := make([]int, 0, 8)
	queue := make([]int, 0, 1024)
	for r := range done {
		// Skip regions that have already been visited or that are non-ocean / above sea level.
		if done[r] != -1 {
			continue
		}
		// Iterative BFS flood fill to assign waterbody ID r without risking stack overflow.
		done[r] = r
		queue = append(queue[:0], r)
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			for _, nb := range m.R_circulate_r(out_r, cur) {
				if elevs[nb] > 0 || done[nb] != -1 {
					continue
				}
				done[nb] = r
				queue = append(queue, nb)
			}
		}
	}
	return done
}

// getLakeSizes returns a mapping of drainage region to the number of regions that
// drain to this point, effectively summing up the size of each lake.
func (m *BaseObject) getLakeSizes() map[int]int {
	lakeSize := make(map[int]int)
	for _, drain := range m.Drainage {
		if drain != -1 {
			lakeSize[drain]++ // Only count regions that have a drainage point assigned.
		}
	}
	return lakeSize
}

// GetRegLakeOrWaterBodySize returns the size of the lake or waterbody that the
// provided region is part of.
func (m *BaseObject) GetRegLakeOrWaterBodySize(r int) int {
	if m.Waterbodies[r] >= 0 {
		return m.WaterbodySize[m.Waterbodies[r]]
	}
	if m.Drainage[r] >= 0 {
		return m.LakeSize[m.Drainage[r]]
	}
	return 0
}
