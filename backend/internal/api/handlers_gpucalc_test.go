package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"arcspace/backend/internal/gpucalc"
)

func TestEstimateHandler(t *testing.T) {
	req := EstimateRequest{
		ModelName:        "Llama 3 70B",
		TotalGPUs:        4,
		Replicas:         2,
		Provider:         "Cloud.ru",
		Platform:         "CI2",
		PricePerHour:     450.0,
		RequestsPerMonth: 43200000,
	}

	body, _ := json.Marshal(req)
	r := httptest.NewRequest(http.MethodPost, "/api/gpu-calc/estimate", bytes.NewReader(body))
	w := httptest.NewRecorder()

	EstimateHandler(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var estimate map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &estimate); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if estimate["modelName"] != "Llama 3 70B" {
		t.Errorf("Expected modelName 'Llama 3 70B', got %v", estimate["modelName"])
	}
}

func TestEstimateHandlerMethodNotAllowed(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/gpu-calc/estimate", nil)
	w := httptest.NewRecorder()

	EstimateHandler(w, r)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status 405, got %d", w.Code)
	}
}

func TestCompareModesHandler(t *testing.T) {
	req := CompareModesRequest{
		ModelName:        "Llama 3 70B",
		TotalGPUs:        4,
		Replicas:         2,
		RequestsPerMonth: 43200000,
		Offers:           []gpucalc.VmOffer{},
	}

	body, _ := json.Marshal(req)
	r := httptest.NewRequest(http.MethodPost, "/api/gpu-calc/compare-modes", bytes.NewReader(body))
	w := httptest.NewRecorder()

	CompareModesHandler(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var comparison map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &comparison); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if comparison["modelName"] != "Llama 3 70B" {
		t.Errorf("Expected modelName 'Llama 3 70B', got %v", comparison["modelName"])
	}
}

func TestReserveN1Handler(t *testing.T) {
	req := ReserveN1Request{
		BaseReplicas:    2,
		GPUPerReplica:   2,
		PricePerGPUHour: 450.0,
	}

	body, _ := json.Marshal(req)
	r := httptest.NewRequest(http.MethodPost, "/api/gpu-calc/reserve-n1", bytes.NewReader(body))
	w := httptest.NewRecorder()

	ReserveN1Handler(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var reserve map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &reserve); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if reserve["baseReplicas"] != float64(2) {
		t.Errorf("Expected baseReplicas 2, got %v", reserve["baseReplicas"])
	}
}

func TestSensitivityHandler(t *testing.T) {
	req := SensitivityRequest{
		BaseRPS:      10.0,
		BaseReplicas: 2,
		PricePerMonth: 1314900.0,
	}

	body, _ := json.Marshal(req)
	r := httptest.NewRequest(http.MethodPost, "/api/gpu-calc/sensitivity", bytes.NewReader(body))
	w := httptest.NewRecorder()

	SensitivityHandler(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var analysis map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &analysis); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if analysis["baseRps"] != float64(10.0) {
		t.Errorf("Expected baseRps 10.0, got %v", analysis["baseRps"])
	}
}