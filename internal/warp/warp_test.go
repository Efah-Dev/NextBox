package warp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegister(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/reg" || body["key"] == "" {
			http.Error(w, "bad", 400)
			return
		}
		w.Write([]byte(`{"config":{"client_id":"AQID","peers":[{"public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=","endpoint":{"v4":"162.159.192.1:0","host":"engage.cloudflareclient.com:2408"}}],"interface":{"addresses":{"v4":"172.16.0.2","v6":"2606:4700:110:8a36::1"}}}}`))
	}))
	defer srv.Close()
	API = srv.URL
	name, ob, err := Register(context.Background(), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	peer := ob["peers"].([]any)[0].(map[string]any)
	if name == "" || peer["address"] != "162.159.192.1" || peer["port"] != Port {
		t.Errorf("%s %v", name, peer)
	}
	if r := peer["reserved"].([]any); r[0] != 1 || r[1] != 2 || r[2] != 3 {
		t.Errorf("reserved %v", r)
	}
	if addrs := ob["address"].([]any); len(addrs) != 2 || addrs[0] != "172.16.0.2/32" {
		t.Errorf("addresses %v", addrs)
	}
}
