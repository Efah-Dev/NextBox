//go:build live

package unlock

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// go test -tags live -run Live ./internal/unlock/ -v
func TestLive(t *testing.T) {
	for _, r := range CheckWith(context.Background(), &http.Client{Timeout: 15 * time.Second}) {
		t.Logf("%-9s %-8s %s %s", r.Service, r.Status, r.Region, r.Note)
	}
}
