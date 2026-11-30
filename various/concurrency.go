package various

import (
	"runtime"
	"sync"
)

// KickOffChunkWorkers splits totalItems across worker goroutines sized to
// runtime.NumCPU() and waits for all chunks to complete.
func KickOffChunkWorkers(totalItems int, fn func(start, end int)) {
	if totalItems <= 0 {
		return
	}
	numWorkers := runtime.NumCPU()
	if numWorkers < 1 {
		numWorkers = 1
	}
	if numWorkers > totalItems {
		numWorkers = totalItems
	}

	var wg sync.WaitGroup
	var chunkStart int
	chunkSize := (totalItems + numWorkers - 1) / numWorkers
	for i := 0; i < numWorkers && chunkStart < totalItems; i++ {
		curChunk := chunkSize
		if rem := totalItems - chunkStart; rem < curChunk {
			curChunk = rem
		}
		wg.Add(1)
		go func(start, end int) {
			defer wg.Done()
			fn(start, end)
		}(chunkStart, chunkStart+curChunk)
		chunkStart += curChunk
	}
	wg.Wait()
}
