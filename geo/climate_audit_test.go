package geo

import (
	"math"
	"testing"

	"github.com/Flokey82/genbiome"
)

func TestHydrologyMassBalanceAndResolutionInvariance(t *testing.T) {
	// 1. Compare seed=12345 across 10k, 20k, and 40k regions to verify:
	//    - Atmospheric mass conservation (net evaporation vs net runoff/rainout)
	//    - Small inland lakes do not saturate air like open oceans
	//    - River evaporation stays strictly bounded by actual river discharge
	//    - Biome percentages and mean land moisture remain stable across resolutions
	resolutions := []int{10000, 20000, 40000}
	var meanMoists []float64

	for _, nPts := range resolutions {
		cfg := NewGeoConfig()
		cfg.NumPoints = nPts
		cfg.NumPlates = 25
		cfg.NumVolcanoes = 10
		g, err := NewGeo(12345, cfg)
		if err != nil {
			t.Fatal(err)
		}
		g.GenerateGeology()
		budget := g.assignRainfallBasic()

		elevs := g.Elevation.GetValues()
		moist := g.Moisture.GetValues()
		rain := g.Rainfall.GetValues()
		bf := g.GetRegWhittakerModBiomeFunc()

		var landN, oceanN int
		var sumLandRain, sumLandMoist, maxLandMoist float64
		var smallLakeRainSum, openOceanRainSum float64
		var smallLakeN, openOceanN int
		oceanRef := float64(g.NumRegions) * 0.02
		biomeCounts := make(map[int]int)
		for r, e := range elevs {
			if e <= 0 {
				oceanN++
				if float64(g.GetRegLakeOrWaterBodySize(r)) >= oceanRef {
					openOceanRainSum += rain[r]
					openOceanN++
				} else {
					smallLakeRainSum += rain[r]
					smallLakeN++
				}
			} else {
				landN++
				sumLandRain += rain[r]
				sumLandMoist += moist[r]
				if moist[r] > maxLandMoist {
					maxLandMoist = moist[r]
				}
				biomeCounts[bf(r)]++
			}
		}

		meanLandMoist := sumLandMoist / float64(landN)
		meanLandRain := sumLandRain / float64(landN)
		meanMoists = append(meanMoists, meanLandMoist)

		totalSurfaceEvap := budget.OceanEvap + budget.LakeEvap + budget.RiverEvap
		totalSurfaceSink := budget.OceanPrecip + budget.LandNetRunoff
		swampPct := 100.0 * float64(biomeCounts[genbiome.WhittakerModBiomeHotSwamp]+biomeCounts[genbiome.WhittakerModBiomeWetlands]) / float64(landN)
		tropRFPct := 100.0 * float64(biomeCounts[genbiome.WhittakerModBiomeTropicalRainforest]) / float64(landN)
		tempRFPct := 100.0 * float64(biomeCounts[genbiome.WhittakerModBiomeTemperateRainforest]) / float64(landN)
		desertPct := 100.0 * float64(biomeCounts[genbiome.WhittakerModBiomeSubtropicalDesert]+biomeCounts[genbiome.WhittakerModBiomeColdDesert]) / float64(landN)

		t.Logf("N=%5d | land=%5d meanRain=%.3f meanMoist=%.3f maxLandMoist=%.3f | tropRF=%.1f%% tempRF=%.1f%% desert=%.1f%% swamp+wet=%.1f%%",
			nPts, landN, meanLandRain, meanLandMoist, maxLandMoist, tropRFPct, tempRFPct, desertPct, swampPct)
		t.Logf("        | BUDGET: oceanEvap=%.2f lakeEvap=%.2f riverEvap=%.2f (surfaceEvap=%.2f) | oceanP=%.2f landRunoff=%.2f (surfaceSink=%.2f) | maxRiverEvapFr=%.4f divLand=%d",
			budget.OceanEvap, budget.LakeEvap, budget.RiverEvap, totalSurfaceEvap,
			budget.OceanPrecip, budget.LandNetRunoff, totalSurfaceSink,
			budget.MaxRiverEvapFr, budget.DivergenceLand)
		if smallLakeN > 0 && openOceanN > 0 {
			t.Logf("        | WATER: smallLakeCells=%d (meanRain=%.3f) vs openOceanCells=%d (meanRain=%.3f)",
				smallLakeN, smallLakeRainSum/float64(smallLakeN), openOceanN, openOceanRainSum/float64(openOceanN))
		}

		if nPts == 20000 {
			for b := 0; b < 20; b++ {
				if c := biomeCounts[b]; c > 0 {
					t.Logf("        | BIOME [%2d] %-28s: %5d (%.1f%%)", b, genbiome.WhittakerModBiomeToString(b), c, 100*float64(c)/float64(landN))
				}
			}
		}

		// Assertions:
		// 1. River evaporation must never exceed 5% of local river discharge in a single cell.
		if budget.MaxRiverEvapFr > 0.05 {
			t.Errorf("N=%d: river evaporation exceeded 5%% of discharge: %.4f", nPts, budget.MaxRiverEvapFr)
		}
		// 2. Swamp + wetlands should remain a minor fraction (< 5% of global land), not dominating coasts.
		if swampPct > 5.0 {
			t.Errorf("N=%d: excessive swamps/wetlands: %.1f%%", nPts, swampPct)
		}
		// 3. Total land moisture should stay bounded in [0, 1] without artificial buildup.
		if maxLandMoist > 1.0001 {
			t.Errorf("N=%d: maxLandMoist exceeded 1.0: %.4f", nPts, maxLandMoist)
		}
		// 4. Lake evaporation must be a small fraction of ocean evaporation.
		if budget.OceanEvap > 0 && budget.LakeEvap > 0.15*budget.OceanEvap {
			t.Errorf("N=%d: small lake evaporation too large relative to ocean: lake=%.2f ocean=%.2f", nPts, budget.LakeEvap, budget.OceanEvap)
		}
		// 5. Global surface hydrological water budget must close within 10% (surface evap vs precip+runoff).
		if totalSurfaceSink > 0 && math.Abs(totalSurfaceEvap-totalSurfaceSink)/totalSurfaceSink > 0.10 {
			t.Errorf("N=%d: global water mass budget imbalance: surfaceEvap=%.2f vs surfaceSink=%.2f", nPts, totalSurfaceEvap, totalSurfaceSink)
		}
	}

	// Resolution invariance: mean land moisture at 10k vs 40k should agree within 25%.
	diff := math.Abs(meanMoists[0] - meanMoists[len(meanMoists)-1])
	if meanMoists[0] > 0 && diff/meanMoists[0] > 0.25 {
		t.Errorf("mean land moisture drifted too much across resolutions (10k=%.3f, 20k=%.3f, 40k=%.3f)",
			meanMoists[0], meanMoists[1], meanMoists[2])
	}
}
