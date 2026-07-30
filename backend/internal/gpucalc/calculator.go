package gpucalc

import (
	"fmt"
	"math"
	"slices"
)

func CalculateSizing(req CalculateRequest, models []LLMModel, gpus []GpuHardware) []SizingResult {
	gpusSorted := slices.Clone(gpus)
	slices.SortFunc(gpusSorted, func(a, b GpuHardware) int {
		if a.VRAMGB < b.VRAMGB {
			return -1
		}
		if a.VRAMGB > b.VRAMGB {
			return 1
		}
		return 0
	})

	results := make([]SizingResult, 0, len(models))

	for _, m := range models {
		targetRPS := req.TargetRPS
		if targetRPS <= 0 {
			targetRPS = m.DefaultRPS
		}
		avgLatency := req.AvgLatency
		if avgLatency <= 0 {
			avgLatency = m.DefaultLatency
		}
		ctxLen := req.ContextLen
		if ctxLen <= 0 {
			ctxLen = m.DefaultCtxLen
		}

		requiredBatch := int(math.Ceil(targetRPS * avgLatency))
		if requiredBatch < 1 {
			requiredBatch = 1
		}

		quant := req.Quant
		if quant <= 0 {
			quant = 4
		}

		bytesPerElement := float64(quant) / 8.0

		weightsBytes := float64(m.Params) * bytesPerElement
		weightsGB := weightsBytes / (1024 * 1024 * 1024)

		kvCache := (2.0 * float64(m.Layers) * float64(m.KVHeads) * float64(m.HeadDim) * float64(ctxLen) * float64(requiredBatch) * bytesPerElement) / (1024 * 1024 * 1024)

		overhead := weightsGB * 0.05
		totalVRAM := weightsGB + kvCache + overhead

		vcpu := 4 + (requiredBatch/4)*2
		if m.Params > 20e9 {
			vcpu += 4
		}

		ramGB := int(math.Ceil(totalVRAM*1.1 + 8))

		var suitable *GpuHardware
		for i := range gpusSorted {
			if gpusSorted[i].VRAMGB >= totalVRAM {
				suitable = &gpusSorted[i]
				break
			}
		}

		gpuType := ""
		numGPUs := 1
		if suitable != nil {
			gpuType = suitable.Name
		} else if len(gpusSorted) > 0 {
			largest := gpusSorted[len(gpusSorted)-1]
			numGPUs = int(math.Ceil(totalVRAM / largest.VRAMGB))
			gpuType = formatMultiGPU(numGPUs, largest.Name)
		}

		results = append(results, SizingResult{
			ModelName:  m.Name,
			WeightsGB:  math.Round(weightsGB*100) / 100,
			KVCacheGB:  math.Round(kvCache*100) / 100,
			TotalVRAM:  math.Round(totalVRAM*100) / 100,
			VCPU:       vcpu,
			RAMGB:      ramGB,
			GPUType:    gpuType,
			BatchSize:  requiredBatch,
			NumGPUs:    numGPUs,
			AvgLatency: math.Round(avgLatency*100) / 100,
			Quant:      quant,
		})
	}

	return results
}

func formatMultiGPU(numGPUs int, baseName string) string {
	if len(baseName) > 3 && baseName[:3] == "1x " {
		baseName = baseName[3:]
	}
	return intToString(numGPUs) + "x " + baseName
}

func intToString(n int) string {
	return fmt.Sprintf("%d", n)
}
