package core

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"nextbox/internal/store"
)

// TestWARPMASQUELatency measures a WARP MASQUE node the way 测延迟 does:
// a core of its own is started and asked at once. NEXTBOX_WARP_E2E_NODE is
// the file with a registered device's node (its outbound as JSON).
func TestWARPMASQUELatency(t *testing.T) {
	file := os.Getenv("NEXTBOX_WARP_E2E_NODE")
	if file == "" {
		t.Skip("NEXTBOX_WARP_E2E_NODE is not set")
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var outbound map[string]any
	if err := json.Unmarshal(content, &outbound); err != nil {
		t.Fatal(err)
	}
	node := store.Profile{ID: 7, Name: "WARP MASQUE", Type: "masque-client", Outbound: outbound}
	if !URLOnly(node) {
		t.Fatal("a MASQUE node cannot be measured by a TCP ping")
	}
	var results []LatencyResult
	TestURL(context.Background(), coreBin(t), t.TempDir(), store.DefaultSettings(), []store.Profile{node}, Progress{
		Start:  func(int64) {},
		Result: func(r LatencyResult) { results = append(results, r) },
	})
	if len(results) != 1 || results[0].Latency <= 0 {
		t.Fatalf("results: %+v", results)
	}
	t.Logf("%d ms", results[0].Latency)
}
