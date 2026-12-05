//go:build live

package warp

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// go test -tags live -run Live ./internal/warp/ -v
func TestLive(t *testing.T) {
	name, ob, err := Register(context.Background(), &http.Client{Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	peer := ob["peers"].([]any)[0].(map[string]any)
	t.Logf("%s address=%v peer=%v:%v reserved=%v", name, ob["address"], peer["address"], peer["port"], peer["reserved"])
}
