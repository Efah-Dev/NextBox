package warp

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

// WARP over MASQUE: the device is registered as for WireGuard, then a second
// key is enrolled for it, an ECDSA one, with which it is let into Cloudflare's
// MASQUE endpoints (the way the open clients do it, usque first). The node is
// a "masque-client" endpoint with NextBox-core's "cloudflare" option.

// MASQUEAPI is the client API root for the MASQUE registration (a later
// version than the one the WireGuard registration has always used); tests
// point it at a local server.
var MASQUEAPI = "https://api.cloudflareclient.com/v0a4471"

// The endpoints. The one for HTTP/3 comes with the registration; the one for
// HTTP/2 is not part of it.
const (
	MASQUEPort      = 443
	masqueHTTP3Host = "162.159.198.1"
	masqueHTTP2Host = "162.159.198.2"
)

func masqueRequest(ctx context.Context, client *http.Client, method, path, token string, body any, into any) error {
	content, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, method, MASQUEAPI+path, bytes.NewReader(content))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("User-Agent", "WARP for Android")
	req.Header.Set("CF-Client-Version", "a-6.35-4471")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf(i18n.T("连接 Cloudflare 失败：%w"), err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(i18n.T("Cloudflare 拒绝了注册（HTTP %d），请稍后再试"), resp.StatusCode)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return errors.New(i18n.T("Cloudflare 的回复无法识别"))
	}
	return nil
}

// RegisterMASQUE creates a device, enrols a MASQUE key for it and returns its
// nodes: over HTTP/3 (QUIC), and over HTTP/2 for networks that let no UDP
// through. Both are the same device. client carries the requests, through
// the proxy while connected.
func RegisterMASQUE(ctx context.Context, client *http.Client) (names []string, outbounds []map[string]any, err error) {
	// the registration wants a WireGuard key, as the app sends one; it is not used afterwards
	wgKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	var created struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	err = masqueRequest(ctx, client, http.MethodPost, "/reg", "", map[string]any{
		"key":           base64.StdEncoding.EncodeToString(wgKey.PublicKey().Bytes()),
		"install_id":    "",
		"fcm_token":     "",
		"tos":           time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"model":         "PC",
		"serial_number": "",
		"os_version":    "",
		"key_type":      "curve25519",
		"tunnel_type":   "wireguard",
		"locale":        "en_US",
	}, &created)
	if err != nil {
		return nil, nil, err
	}
	if created.ID == "" || created.Token == "" {
		return nil, nil, errors.New(i18n.T("Cloudflare 的回复无法识别"))
	}

	deviceKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	public, err := x509.MarshalPKIXPublicKey(&deviceKey.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	private, err := x509.MarshalECPrivateKey(deviceKey)
	if err != nil {
		return nil, nil, err
	}
	var enrolled struct {
		Config struct {
			Peers []struct {
				PublicKey string `json:"public_key"`
				Endpoint  struct {
					V4 string `json:"v4"`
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
	err = masqueRequest(ctx, client, http.MethodPatch, "/reg/"+created.ID, created.Token, map[string]any{
		"key":         base64.StdEncoding.EncodeToString(public),
		"key_type":    "secp256r1",
		"tunnel_type": "masque",
	}, &enrolled)
	if err != nil {
		return nil, nil, err
	}
	if len(enrolled.Config.Peers) == 0 || enrolled.Config.Interface.Addresses.V4 == "" {
		return nil, nil, errors.New(i18n.T("Cloudflare 的回复无法识别"))
	}
	peer := enrolled.Config.Peers[0]
	// the endpoint's key comes as PEM; kept as the Base64 of what is inside
	endpointKey := strings.TrimSpace(peer.PublicKey)
	if block, _ := pem.Decode([]byte(endpointKey)); block != nil {
		endpointKey = base64.StdEncoding.EncodeToString(block.Bytes)
	}
	if der, err := base64.StdEncoding.DecodeString(endpointKey); err != nil {
		return nil, nil, errors.New(i18n.T("Cloudflare 的回复无法识别"))
	} else if _, err := x509.ParsePKIXPublicKey(der); err != nil {
		return nil, nil, errors.New(i18n.T("Cloudflare 的回复无法识别"))
	}
	// the endpoint as "address:0"
	host := masqueHTTP3Host
	if h, _, err := net.SplitHostPort(peer.Endpoint.V4); err == nil && net.ParseIP(h) != nil {
		host = h
	}
	addrs := []any{enrolled.Config.Interface.Addresses.V4 + "/32"}
	if v6 := enrolled.Config.Interface.Addresses.V6; v6 != "" {
		addrs = append(addrs, v6+"/128")
	}
	node := func(server string, version int) map[string]any {
		ob := map[string]any{
			"type":        "masque-client",
			"server":      server,
			"server_port": MASQUEPort,
			"cloudflare": map[string]any{
				"private_key": base64.StdEncoding.EncodeToString(private),
				"public_key":  endpointKey,
			},
			"address": append([]any{}, addrs...),
			"mtu":     1280,
		}
		if version != 0 {
			ob["version"] = version
		}
		return ob
	}
	name := "WARP MASQUE " + time.Now().Format("0102") + "-" + strconv.Itoa(int(time.Now().Unix()%1000))
	return []string{name, name + " (HTTP/2)"}, []map[string]any{node(host, 0), node(masqueHTTP2Host, 2)}, nil
}
