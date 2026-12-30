package api

import (
	"encoding/json"
	"net/http"

	"arcspace/backend/internal/gpucalc"
)

// EstimateRequest — запрос на расчёт сметы.
type EstimateRequest struct {
	ModelName     string  `json:"modelName"`
	TotalGPUs     int     `json:"totalGpus"`
	Replicas      int     `json:"replicas"`
	Provider      string  `json:"provider"`
	Platform      string  `json:"platform"`
	PricePerHour  float64 `json:"pricePerHour"`
	RequestsPerMonth int64 `json:"requestsPerMonth"`
}

// EstimateHandler — хендлер для расчёта сметы.
func EstimateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		JSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req EstimateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Создаём результат сайзинга из запроса
	result := gpucalc.SizingResult{
		ModelName:  req.ModelName,
		TotalGPUs:  req.TotalGPUs,
		Replicas:   req.Replicas,
	}

	// Создаём тарифное предложение
	offer := gpucalc.VmOffer{
		Provider:     req.Provider,
		Platform:     req.Platform,
		PricePerHour: req.PricePerHour,
		Currency:     "RUB",
		IsActive:     true,
	}

	// Рассчитываем смету
	estimate := gpucalc.EstimateSizing(result, offer, req.RequestsPerMonth)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(estimate)
}

// CompareModesRequest — запрос на сравнение режимов.
type CompareModesRequest struct {
	ModelName        string  `json:"modelName"`
	TotalGPUs        int     `json:"totalGpus"`
	Replicas         int     `json:"replicas"`
	RequestsPerMonth int64   `json:"requestsPerMonth"`
	Offers           []gpucalc.VmOffer `json:"offers"`
}

// CompareModesHandler — хендлер для сравнения режимов.
func CompareModesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		JSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CompareModesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Создаём базовый результат сайзинга
	baseResult := gpucalc.SizingResult{
		ModelName:  req.ModelName,
		TotalGPUs:  req.TotalGPUs,
		Replicas:   req.Replicas,
	}

	// Сравниваем режимы
	comparison := gpucalc.CompareModes(baseResult, req.RequestsPerMonth, req.Offers)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(comparison)
}

// ReserveN1Request — запрос на расчёт резерва N+1.
type ReserveN1Request struct {
	BaseReplicas   int     `json:"baseReplicas"`
	GPUPerReplica  int     `json:"gpuPerReplica"`
	PricePerGPUHour float64 `json:"pricePerGPUHour"`
}

// ReserveN1Handler — хендлер для расчёта резерва N+1.
func ReserveN1Handler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		JSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ReserveN1Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Рассчитываем резерв
	reserve := gpucalc.CalculateReserveN1(req.BaseReplicas, req.GPUPerReplica, req.PricePerGPUHour)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reserve)
}

// SensitivityRequest — запрос на анализ чувствительности.
type SensitivityRequest struct {
	BaseRPS      float64 `json:"baseRps"`
	BaseReplicas int     `json:"baseReplicas"`
	PricePerMonth float64 `json:"pricePerMonth"`
}

// SensitivityHandler — хендлер для анализа чувствительности.
func SensitivityHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		JSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SensitivityRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Анализируем чувствительность
	analysis := gpucalc.CalculateSensitivity(req.BaseRPS, req.BaseReplicas, req.PricePerMonth)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(analysis)
}