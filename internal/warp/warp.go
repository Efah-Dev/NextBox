// Package warp creates a Cloudflare WARP device and turns it into a WireGuard
// node, the way the WARP client registers: a new key pair is sent to
// Cloudflare's client API, which answers with the addresses and the peer.
// The node is free WARP (no WARP+ licence). Shared by NextBox for Windows and
// NextBox for Android; scripts/sync-android.ps1 copies it.
package warp

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"nextbox/internal/i18n"
)

// API is the client API root; tests point it at a local server.
var API = "https://api.cloudflareclient.com/v0a2158"

// Port is the WireGuard port of Cloudflare's endpoints.
const Port = 2408

// Register creates a device and returns its node: a name and the outbound
// (a WireGuard endpoint, see config.withEndpoints). client carries the
// request, through the proxy while connected.
func Register(ctx context.Context, client *http.Client) (string, map[string]any, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, err
	}
	body, _ := json.Marshal(map[string]any{
		"key":        base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()),
		"install_id": "",
		"fcm_token":  "",
		"tos":        time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"model":      "PC",
		"type":       "Android",
		"locale":     "en_US",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, API+"/reg", bytes.NewReader(body))
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("User-Agent", "okhttp/3.12.1")
	req.Header.Set("CF-Client-Version", "a-6.30-3596")
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf(i18n.T("连接 Cloudflare 失败：%w"), err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf(i18n.T("Cloudflare 拒绝了注册（HTTP %d），请稍后再试"), resp.StatusCode)
	}
	var reg struct {
		Config struct {
			ClientID string `json:"client_id"`
			Peers    []struct {
				PublicKey string `json:"public_key"`
				Endpoint  struct {
					V4   string `json:"v4"`
					Host string `json:"host"`
				} `json:"endpoint"`
			} `json:"peers"`
			Interface struct {
				Addresses struct {
					V4 string `json:"v4"`
					V6 string `json:"v6"`
				} `json:"addresses"`
			} `json:"interface"`
		} `json:"config"`
	}
	if err := json.Unmarshal(raw, &reg); err != nil || len(reg.Config.Peers) == 0 || reg.Config.Interface.Addresses.V4 == "" {
		return "", nil, errors.New(i18n.T("Cloudflare 的回复无法识别"))
	}
	peer := reg.Config.Peers[0]
	// the endpoint by address: engage.cloudflareclient.com is often not
	// resolved correctly
	host := "engage.cloudflareclient.com"
	if h, _, err := net.SplitHostPort(peer.Endpoint.V4); err == nil && net.ParseIP(h) != nil {
		host = h
	}
	addrs := []any{reg.Config.Interface.Addresses.V4 + "/32"}
	if v6 := reg.Config.Interface.Addresses.V6; v6 != "" {
		addrs = append(addrs, v6+"/128")
	}
	ob := map[string]any{
		"type":        "wireguard",
		"address":     addrs,
		"private_key": base64.StdEncoding.EncodeToString(key.Bytes()),
		"mtu":         1280,
		"peers": []any{map[string]any{
			"address":     host,
			"port":        Port,
			"public_key":  peer.PublicKey,
			"allowed_ips": []any{"0.0.0.0/0", "::/0"},
			"reserved":    reserved(reg.Config.ClientID),
		}},
	}
	return "WARP " + time.Now().Format("0102") + "-" + strconv.Itoa(int(time.Now().Unix()%1000)), ob, nil
}

// reserved is the client ID as the three reserved bytes of WireGuard packets
// (Cloudflare routes by them).
func reserved(clientID string) []any {
	b, err := base64.StdEncoding.DecodeString(clientID)
	if err != nil || len(b) < 3 {
		return []any{0, 0, 0}
	}
	return []any{int(b[0]), int(b[1]), int(b[2])}
}
