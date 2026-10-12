package passport

import (
	"encoding/json"
	"os"
	"testing"
)

// TestDetectPlatformFile runs the detector on a real PRD:
// PASSPORT_PRD=/path/to/prd.md go test ./internal/passport -run File -v
func TestDetectPlatformFile(t *testing.T) {
	path := os.Getenv("PASSPORT_PRD")
	if path == "" {
		t.Skip("PASSPORT_PRD not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.MarshalIndent(DetectPlatform(string(b)), "", "  ")
	t.Log(string(out))
}
