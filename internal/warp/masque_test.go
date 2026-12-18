package warp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegisterMASQUE(t *testing.T) {
	endpoint, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	endpointDER, _ := x509.MarshalPKIXPublicKey(&endpoint.PublicKey)
	endpointPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: endpointDER}))
	var enrolledKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/reg" && body["key"] != "" && body["tunnel_type"] == "wireguard" && body["tos"] != "":
			w.Write([]byte(`{"id":"dev-1","token":"tok-1","config":{}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/reg/dev-1" && r.Header.Get("Authorization") == "Bearer tok-1" &&
			body["key_type"] == "secp256r1" && body["tunnel_type"] == "masque":
			enrolledKey, _ = body["key"].(string)
			answer, _ := json.Marshal(map[string]any{"id": "dev-1", "config": map[string]any{
				"peers":     []any{map[string]any{"public_key": endpointPEM, "endpoint": map[string]any{"v4": "162.159.198.7:0", "v6": "[2606:4700:103::1]:0"}}},
				"interface": map[string]any{"addresses": map[string]any{"v4": "172.16.0.2", "v6": "2606:4700:110:8a36::1"}},
			}})
			w.Write(answer)
		default:
			http.Error(w, "bad", 400)
		}
	}))
	defer srv.Close()
	MASQUEAPI = srv.URL
	names, obs, err := RegisterMASQUE(context.Background(), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || len(obs) != 2 || names[0] == names[1] {
		t.Fatalf("names %v, %d nodes", names, len(obs))
	}
	h3, h2 := obs[0], obs[1]
	if h3["type"] != "masque-client" || h3["server"] != "162.159.198.7" || h3["server_port"] != 443 || h3["version"] != nil {
		t.Errorf("HTTP/3 node: %v", h3)
	}
	if h2["server"] != "162.159.198.2" || h2["version"] != 2 {
		t.Errorf("HTTP/2 node: %v", h2)
	}
	if addrs := h3["address"].([]any); len(addrs) != 2 || addrs[0] != "172.16.0.2/32" || addrs[1] != "2606:4700:110:8a36::1/128" {
		t.Errorf("addresses %v", addrs)
	}
	cf := h3["cloudflare"].(map[string]any)
	if cf["public_key"] != base64.StdEncoding.EncodeToString(endpointDER) {
		t.Errorf("endpoint key %v", cf["public_key"])
	}
	// the key that was enrolled is the one the node holds
	der, err := base64.StdEncoding.DecodeString(cf["private_key"].(string))
	if err != nil {
		t.Fatal(err)
	}
	device, err := x509.ParseECPrivateKey(der)
	if err != nil {
		t.Fatal(err)
	}
	public, _ := x509.MarshalPKIXPublicKey(&device.PublicKey)
	if enrolledKey == "" || enrolledKey != base64.StdEncoding.EncodeToString(public) {
		t.Errorf("enrolled %q", enrolledKey)
	}
	if h2["cloudflare"].(map[string]any)["private_key"] != cf["private_key"] {
		t.Error("the two nodes are not the same device")
	}

	// an answer without the endpoint's key
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Write([]byte(`{"id":"dev-1","token":"tok-1"}`))
			return
		}
		w.Write([]byte(`{"config":{"peers":[{"public_key":"nonsense"}],"interface":{"addresses":{"v4":"172.16.0.2"}}}}`))
	}))
	defer bad.Close()
	MASQUEAPI = bad.URL
	if _, _, err := RegisterMASQUE(context.Background(), bad.Client()); err == nil {
		t.Error("an answer without a usable key was accepted")
	}
}
