package link

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func parsed(t *testing.T, raw string) *Node {
	t.Helper()
	n, err := Parse(raw)
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return n
}

// again exports a node and reads the link back: the same node must come out.
func again(t *testing.T, n *Node) string {
	t.Helper()
	out, err := Export(n.Name, n.Outbound)
	if err != nil {
		t.Fatal(err)
	}
	back := parsed(t, out)
	if !sameJSON(back.Outbound, n.Outbound) || back.Name != n.Name {
		a, _ := json.Marshal(n.Outbound)
		b, _ := json.Marshal(back.Outbound)
		t.Errorf("after export and import:\n%s %s\nbecame\n%s %s\nlink: %s", n.Name, a, back.Name, b, out)
	}
	return out
}

func TestMieruSimpleLink(t *testing.T) {
	// the example of mieru's documentation
	n := parsed(t, "mierus://baozi:manlianpenfen@1.2.3.4?mtu=1400&multiplexing=MULTIPLEXING_HIGH&port=6666&port=9998-9999&port=6489&port=4896&profile=default&protocol=TCP&protocol=TCP&protocol=UDP&protocol=UDP")
	want := map[string]any{
		"type": "mieru", "server": "1.2.3.4", "server_port": 6666, "username": "baozi", "password": "manlianpenfen",
		"mtu": 1400, "multiplexing": "high",
		"port_bindings": []any{
			map[string]any{"port": 6666, "transport": "tcp"},
			map[string]any{"port_range": "9998-9999", "transport": "tcp"},
			map[string]any{"port": 6489, "transport": "udp"},
			map[string]any{"port": 4896, "transport": "udp"},
		},
	}
	if !sameJSON(n.Outbound, want) || n.Name != "default" {
		got, _ := json.Marshal(n.Outbound)
		t.Fatalf("%s %s", n.Name, got)
	}
	again(t, n)

	// one port: nothing but the port and, when it is not TCP, the transport
	n = parsed(t, "mierus://u:p@mieru.example.com?profile=x&port=2027&protocol=UDP&handshake-mode=HANDSHAKE_NO_WAIT&traffic-pattern=COLS1AkQAQ%3D%3D#%E9%A6%99%E6%B8%AF%2001")
	want = map[string]any{
		"type": "mieru", "server": "mieru.example.com", "server_port": 2027, "transport": "udp", "username": "u", "password": "p",
		"handshake_mode": "no_wait", "traffic_pattern": "COLS1AkQAQ==",
	}
	if !sameJSON(n.Outbound, want) || n.Name != "香港 01" {
		got, _ := json.Marshal(n.Outbound)
		t.Fatalf("%s %s", n.Name, got)
	}
	again(t, n)
	n = parsed(t, "mierus://u:p@[2001:db8::1]?profile=six&port=2012&protocol=TCP&multiplexing=MULTIPLEXING_DEFAULT")
	if !sameJSON(n.Outbound, map[string]any{"type": "mieru", "server": "2001:db8::1", "server_port": 2012, "username": "u", "password": "p"}) {
		t.Errorf("%v", n.Outbound)
	}
	again(t, n)
	// one range alone is a binding, shown by its first port
	n = parsed(t, "mierus://u:p@1.2.3.4?profile=r&port=2090-2099&protocol=UDP")
	if n.Outbound["server_port"] != 2090 || n.Outbound["transport"] != "udp" || !sameJSON(n.Outbound["port_bindings"], []any{map[string]any{"port_range": "2090-2099", "transport": "udp"}}) {
		t.Errorf("%v", n.Outbound)
	}
	again(t, n)

	for raw, want := range map[string]string{
		"mierus://u:p@1.2.3.4?profile=x&port=1&port=2&protocol=TCP": "个数",
		"mierus://u:p@1.2.3.4?profile=x":                            "端口",
		"mierus://u@1.2.3.4?profile=x&port=1&protocol=TCP":          "密码",
		"mierus://u:p@1.2.3.4?profile=x&port=1&protocol=SCTP":       "SCTP",
		"mierus://u:p@1.2.3.4?profile=x&port=9-1&protocol=TCP":      "端口",
		"mierus://u:p@1.2.3.4?profile=x&port=70000&protocol=TCP":    "端口",
	} {
		if _, err := Parse(raw); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want it to mention %s", raw, err, want)
		}
	}
}

// A standard link made by mieru's own code (proto.Marshal of a ClientConfig
// with two profiles, the second the active one and with two servers).
func TestMieruStandardLink(t *testing.T) {
	const raw = "mieru://Ci0KBW90aGVyEhEKBm5vYm9keRIHbm90aGluZxoRCgkxOTIuMC4yLjEaBAgBEAIKcwoHZGVmYXVsdBIWCgViYW96aRINbWFubGlhbnBlbmZlbhopEhFtaWVydS5leGFtcGxlLmNvbRoNEAIaCTIwMTItMjAyMhoFCOsPEAEaEwoLMjAwMTpkYjg6OjEaBAgJEAIg+AoqAggEMAI6Bwji0tQJEAESB2RlZmF1bHQYhEYguAg="
	n := parsed(t, raw)
	want := map[string]any{
		"type": "mieru", "server": "mieru.example.com", "server_port": 2012, "username": "baozi", "password": "manlianpenfen",
		"mtu": 1400, "multiplexing": "high", "handshake_mode": "no_wait", "traffic_pattern": "COLS1AkQAQ==",
		"port_bindings": []any{
			map[string]any{"port_range": "2012-2022", "transport": "tcp"},
			map[string]any{"port": 2027, "transport": "udp"},
		},
	}
	if !sameJSON(n.Outbound, want) || n.Name != "default" {
		got, _ := json.Marshal(n.Outbound)
		t.Fatalf("%s %s", n.Name, got)
	}
	again(t, n)
	if n := parsed(t, raw+"#my%20node"); n.Name != "my node" {
		t.Error(n.Name)
	}
	for _, bad := range []string{"mieru://", "mieru://!!!", "mieru://" + base64.StdEncoding.EncodeToString([]byte("not a message")), "mieru://" + base64.StdEncoding.EncodeToString([]byte{0x12, 0x01, 'x'})} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%s: read without an error", bad)
		}
	}
}

func TestJuicityLink(t *testing.T) {
	n := parsed(t, "juicity://11111111-2222-3333-4444-555555555555:my%20pass@203.0.113.1:23182?congestion_control=bbr&sni=www.example.com&allow_insecure=1&pinned_certchain_sha256=aQc4fdF4Nh1PD6MsCB3eofRyfRz5R8jJ1afgr37ABZs%3D#J%2001")
	want := map[string]any{
		"type": "juicity", "server": "203.0.113.1", "server_port": 23182,
		"uuid": "11111111-2222-3333-4444-555555555555", "password": "my pass", "congestion_control": "bbr",
		"pinned_certchain_sha256": "aQc4fdF4Nh1PD6MsCB3eofRyfRz5R8jJ1afgr37ABZs=",
		"tls":                     map[string]any{"enabled": true, "server_name": "www.example.com", "insecure": true},
	}
	if !sameJSON(n.Outbound, want) || n.Name != "J 01" {
		got, _ := json.Marshal(n.Outbound)
		t.Fatalf("%s %s", n.Name, got)
	}
	again(t, n)
	// without sni the server's name is the certificate's; an address has none
	n = parsed(t, "juicity://11111111-2222-3333-4444-555555555555:p@juicity.example.com:443#a")
	if !sameJSON(n.Outbound["tls"], map[string]any{"enabled": true, "server_name": "juicity.example.com"}) || n.Outbound["congestion_control"] != nil {
		t.Errorf("%v", n.Outbound)
	}
	for _, bad := range []string{"juicity://11111111-2222-3333-4444-555555555555@h.example.com:443", "juicity://u:p@h.example.com", "juicity://u:p@:443"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%s: read without an error", bad)
		}
	}
}

func ttLink(fields ...[]byte) string {
	var b []byte
	for index := 0; index < len(fields); index += 2 {
		b = append(b, fields[index]...)
		b = ttWriteInt(b, uint64(len(fields[index+1])))
		b = append(b, fields[index+1]...)
	}
	return "tt://?" + base64.RawURLEncoding.EncodeToString(b)
}

func TestTrustTunnelLink(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "vpn.example.com"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	first, _ := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	template.SerialNumber = big.NewInt(2)
	second, _ := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)

	// the example of the deep link specification (hostname, an address, a custom SNI, has_ipv6, the
	// credentials, a certificate chain, http2), with fields a client need not know in between
	raw := ttLink(
		[]byte{0x00}, []byte{2},
		[]byte{0x01}, []byte("vpn.example.com"),
		[]byte{0x02}, []byte("1.2.3.4:443"),
		[]byte{0x02}, []byte("[2001:db8::1]:8443"),
		[]byte{0x03}, []byte("example.org"),
		[]byte{0x04}, []byte{1},
		[]byte{0x05}, []byte("premium"),
		[]byte{0x06}, []byte("s3cretPass"),
		[]byte{0x08}, append(append([]byte{}, first...), second...),
		[]byte{0x09}, []byte{1},
		[]byte{0x0B}, []byte("aabb/ffff"),
		[]byte{0x0D}, []byte{7, '1', '.', '1', '.', '1', '.', '1'},
		[]byte{0x40, 0x7f}, []byte("a field with a two-byte number, from the future"),
		[]byte{0x10}, []byte{0},
	)
	n := parsed(t, raw)
	tls := obj(n.Outbound, "tls")
	if n.Name != "vpn.example.com" || n.Outbound["type"] != "trusttunnel" || n.Outbound["server"] != "1.2.3.4" || n.Outbound["server_port"] != 443 ||
		n.Outbound["username"] != "premium" || n.Outbound["password"] != "s3cretPass" || n.Outbound["upstream_protocol"] != nil ||
		str(tls, "server_name") != "example.org" || boolean(tls, "insecure") {
		got, _ := json.Marshal(n.Outbound)
		t.Fatalf("%s %s", n.Name, got)
	}
	// the chain, as two certificates in PEM
	pemText := strings.Join(strList(tls, "certificate"), "\n")
	if strings.Count(pemText, "BEGIN CERTIFICATE") != 2 {
		t.Fatalf("certificate = %q", pemText)
	}
	out := again(t, n)
	if !strings.HasPrefix(out, "tt://?") || strings.ContainsAny(out[6:], "+/=#") {
		t.Errorf("link = %s", out)
	}

	// HTTP/3, no verification, a display name; the server's name alone
	n = parsed(t, ttLink([]byte{0x01}, []byte("h3.example.com"), []byte{0x02}, []byte("h3.example.com:443"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p"),
		[]byte{0x07}, []byte{1}, []byte{0x09}, []byte{2}, []byte{0x0C}, []byte("日本 01")))
	want := map[string]any{
		"type": "trusttunnel", "server": "h3.example.com", "server_port": 443, "username": "u", "password": "p", "upstream_protocol": "http3",
		"tls": map[string]any{"enabled": true, "server_name": "h3.example.com", "insecure": true},
	}
	if !sameJSON(n.Outbound, want) || n.Name != "日本 01" {
		got, _ := json.Marshal(n.Outbound)
		t.Fatalf("%s %s", n.Name, got)
	}
	again(t, n)

	for name, bad := range map[string]string{
		"no payload":        "tt://",
		"not base64":        "tt://?***",
		"cut off":           "tt://?AQ8",
		"no credentials":    ttLink([]byte{0x01}, []byte("h"), []byte{0x02}, []byte("1.2.3.4:443")),
		"no address":        ttLink([]byte{0x01}, []byte("h"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p")),
		"address":           ttLink([]byte{0x02}, []byte("1.2.3.4"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p")),
		"subscription only": ttLink([]byte{0x00}, []byte{2}, []byte{0x0E}, []byte("https://example.com/sub")),
		"bad certificate":   ttLink([]byte{0x02}, []byte("1.2.3.4:443"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p"), []byte{0x08}, []byte("junk")),
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%s: read without an error", name)
		}
	}
	// "auto" cannot be written into a link
	n.Outbound["upstream_protocol"] = "auto"
	if _, err := Export("x", n.Outbound); err == nil {
		t.Error("a link was written for upstream_protocol auto")
	}

	// the integers of the format, as QUIC writes them
	for _, value := range []uint64{0, 63, 64, 16383, 16384, 1<<30 - 1, 1 << 30, 1<<62 - 1} {
		got, rest, ok := ttReadInt(append(ttWriteInt(nil, value), 0xAA))
		if !ok || got != value || len(rest) != 1 {
			t.Errorf("%d read back as %d", value, got)
		}
	}
}

func TestNewProtocolsFromClash(t *testing.T) {
	text := clashHead + `proxies:
  - {name: m1, type: mieru, server: 1.2.3.4, port: 2999, transport: TCP, username: user, password: pass, multiplexing: MULTIPLEXING_LOW}
  - {name: m2, type: mieru, server: mieru.example.com, port-range: 2090-2099, transport: UDP, username: user, password: pass, handshake-mode: HANDSHAKE_NO_WAIT}
  - {name: m3, type: mieru, server: 1.2.3.4, port: 2999, port-range: 2090-2099, transport: TCP, username: user, password: pass}
  - {name: m4, type: mieru, server: 1.2.3.4, port: 2999, transport: TCP, username: user}
  - {name: t1, type: trusttunnel, server: vpn.example.com, port: 443, username: user, password: pass, udp: true}
  - {name: t2, type: trusttunnel, server: 203.0.113.9, port: 8443, username: user, password: pass, sni: vpn.example.com, skip-cert-verify: true, quic: true}
  - {name: w1, type: masque, server: 162.159.198.1, port: 443, private-key: ` + warpPrivate + `, public-key: ` + warpPublic + `, ip: 172.16.0.2, ipv6: "2606:4700:110:84c0:163a:4914:a0ad:3342", mtu: 1280, udp: true}
  - {name: w2, type: masque, server: 162.159.198.2, port: 443, private-key: ` + warpPrivate + `, public-key: ` + warpPublic + `, ip: 172.16.0.2/32, network: h2, sni: masque.example.com, uri: "https://access.example.com/ip"}
  - {name: w3, type: masque, server: 162.159.198.1, port: 443, private-key: ` + warpPrivate + `, public-key: ` + warpPublic + `, network: h3-l4proxy}
  - {name: w4, type: masque, server: 162.159.198.1, port: 443, private-key: ` + warpPrivate + `, public-key: ` + warpPublic + `}
`
	nodes, skipped, err := ParseContent(text)
	if err != nil || len(nodes) != 7 || len(skipped) != 3 || !strings.Contains(skipped[0], "m4") || !strings.Contains(skipped[1], "w3") || !strings.Contains(skipped[2], "w4") {
		t.Fatalf("nodes = %d, skipped = %v, err = %v", len(nodes), skipped, err)
	}
	want := []map[string]any{
		{"type": "mieru", "server": "1.2.3.4", "server_port": 2999, "username": "user", "password": "pass", "multiplexing": "low"},
		{"type": "mieru", "server": "mieru.example.com", "server_port": 2090, "transport": "udp", "username": "user", "password": "pass", "handshake_mode": "no_wait",
			"port_bindings": []any{map[string]any{"port_range": "2090-2099", "transport": "udp"}}},
		{"type": "mieru", "server": "1.2.3.4", "server_port": 2999, "username": "user", "password": "pass",
			"port_bindings": []any{map[string]any{"port": 2999, "transport": "tcp"}, map[string]any{"port_range": "2090-2099", "transport": "tcp"}}},
		{"type": "trusttunnel", "server": "vpn.example.com", "server_port": 443, "username": "user", "password": "pass", "tls": map[string]any{"enabled": true, "server_name": "vpn.example.com"}},
		{"type": "trusttunnel", "server": "203.0.113.9", "server_port": 8443, "username": "user", "password": "pass", "upstream_protocol": "http3",
			"tls": map[string]any{"enabled": true, "server_name": "vpn.example.com", "insecure": true}},
		{"type": "masque-client", "server": "162.159.198.1", "server_port": 443, "cloudflare": map[string]any{"private_key": warpPrivate, "public_key": warpPublic},
			"address": []any{"172.16.0.2/32", "2606:4700:110:84c0:163a:4914:a0ad:3342/128"}, "mtu": 1280},
		{"type": "masque-client", "server": "162.159.198.2", "server_port": 443, "cloudflare": map[string]any{"private_key": warpPrivate, "public_key": warpPublic},
			"address": []any{"172.16.0.2/32"}, "version": 2, "tls": map[string]any{"enabled": true, "server_name": "masque.example.com"},
			"headers": map[string]any{"Host": "access.example.com"}, "path": "/ip"},
	}
	for index, n := range nodes {
		if !sameJSON(n.Outbound, want[index]) {
			got, _ := json.Marshal(n.Outbound)
			t.Errorf("%s = %s", n.Name, got)
		}
	}
	// WARP over MASQUE is an endpoint: the core takes what was read
	core, _ := filepath.Abs("../../build/bin/core/NextBoxCore.exe")
	if _, err := os.Stat(core); err != nil {
		t.Skip("no core at ", core)
	}
	for _, n := range nodes[5:] {
		endpoint := ForCore(n.Outbound)
		endpoint["tag"] = "t"
		content, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "endpoints": []any{endpoint}})
		file := filepath.Join(t.TempDir(), "w.json")
		os.WriteFile(file, content, 0o600)
		if out, err := exec.Command(core, "check", "-c", file).CombinedOutput(); err != nil || strings.Contains(string(out), "deprecated") {
			t.Errorf("%s: the core says: %s\n%s", n.Name, strings.TrimSpace(string(out)), content)
		}
	}
}

// A device key and an endpoint key made for the tests (enrolled nowhere).
var warpPrivate, warpPublic = func() (string, string) {
	device, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	endpoint, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	private, _ := x509.MarshalECPrivateKey(device)
	public, _ := x509.MarshalPKIXPublicKey(&endpoint.PublicKey)
	return base64.StdEncoding.EncodeToString(private), base64.StdEncoding.EncodeToString(public)
}()

func TestOverUDP(t *testing.T) {
	for raw, want := range map[string]bool{
		"juicity://11111111-2222-3333-4444-555555555555:p@h.example.com:443":                                                       true,
		"mierus://u:p@1.2.3.4?profile=x&port=1&protocol=UDP":                                                                       true,
		"mierus://u:p@1.2.3.4?profile=x&port=1&protocol=TCP":                                                                       false,
		"mierus://u:p@1.2.3.4?profile=x&port=1&protocol=UDP&port=2&protocol=UDP":                                                   true,
		"mierus://u:p@1.2.3.4?profile=x&port=1&protocol=UDP&port=2&protocol=TCP":                                                   false,
		"vless://" + xhttpID + "@example.com:443?security=tls&alpn=h3&type=xhttp&path=%2Fx":                                        true,
		"vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&path=%2Fx":                                                false,
		ttLink([]byte{0x02}, []byte("1.2.3.4:443"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p")):                          false,
		ttLink([]byte{0x02}, []byte("1.2.3.4:443"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p"), []byte{0x09}, []byte{2}): true,
	} {
		if got := OverUDP(parsed(t, raw).Outbound); got != want {
			t.Errorf("%s: over UDP = %v", raw, got)
		}
	}
}

// Every form the importer writes for these protocols must be one the core
// accepts.
func TestNewProtocolsCoreAccepts(t *testing.T) {
	core, _ := filepath.Abs("../../build/bin/core/NextBoxCore.exe")
	if _, err := os.Stat(core); err != nil {
		t.Skip("no core at ", core)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "vpn.example.com"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	certificate, _ := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	links := map[string]string{
		"mieru":                   "mierus://u:p@1.2.3.4?profile=x&port=2012&protocol=TCP",
		"mieru udp":               "mierus://u:p@mieru.example.com?profile=x&port=2027&protocol=UDP&mtu=1300&handshake-mode=HANDSHAKE_NO_WAIT&multiplexing=MULTIPLEXING_OFF",
		"mieru bindings":          "mierus://baozi:manlianpenfen@1.2.3.4?mtu=1400&multiplexing=MULTIPLEXING_HIGH&port=6666&port=9998-9999&port=6489&port=4896&profile=default&protocol=TCP&protocol=TCP&protocol=UDP&protocol=UDP&traffic-pattern=COLS1AkQAQ%3D%3D",
		"mieru standard":          "mieru://Ci0KBW90aGVyEhEKBm5vYm9keRIHbm90aGluZxoRCgkxOTIuMC4yLjEaBAgBEAIKcwoHZGVmYXVsdBIWCgViYW96aRINbWFubGlhbnBlbmZlbhopEhFtaWVydS5leGFtcGxlLmNvbRoNEAIaCTIwMTItMjAyMhoFCOsPEAEaEwoLMjAwMTpkYjg6OjEaBAgJEAIg+AoqAggEMAI6Bwji0tQJEAESB2RlZmF1bHQYhEYguAg=",
		"juicity":                 "juicity://11111111-2222-3333-4444-555555555555:p@juicity.example.com:443?congestion_control=cubic#a",
		"juicity pinned":          "juicity://11111111-2222-3333-4444-555555555555:p@203.0.113.1:23182?congestion_control=bbr&sni=www.example.com&allow_insecure=1&pinned_certchain_sha256=aQc4fdF4Nh1PD6MsCB3eofRyfRz5R8jJ1afgr37ABZs%3D#a",
		"trusttunnel":             ttLink([]byte{0x01}, []byte("vpn.example.com"), []byte{0x02}, []byte("1.2.3.4:443"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p")),
		"trusttunnel h3":          ttLink([]byte{0x01}, []byte("vpn.example.com"), []byte{0x02}, []byte("1.2.3.4:443"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p"), []byte{0x09}, []byte{2}, []byte{0x07}, []byte{1}),
		"trusttunnel certificate": ttLink([]byte{0x01}, []byte("vpn.example.com"), []byte{0x02}, []byte("1.2.3.4:443"), []byte{0x05}, []byte("u"), []byte{0x06}, []byte("p"), []byte{0x08}, certificate),
	}
	dir := t.TempDir()
	for name, raw := range links {
		n, err := Parse(raw)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		ob := ForCore(n.Outbound)
		ob["tag"] = "t"
		content, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "outbounds": []any{ob}})
		file := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".json")
		os.WriteFile(file, content, 0o600)
		out, err := exec.Command(core, "check", "-c", file).CombinedOutput()
		if err != nil || strings.Contains(string(out), "deprecated") {
			t.Errorf("%s: the core says: %s\n%s", name, strings.TrimSpace(string(out)), content)
		}
	}
	// "auto", which only the editor can set
	n := parsed(t, links["trusttunnel"])
	n.Outbound["upstream_protocol"] = "auto"
	content, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "outbounds": []any{n.Outbound}})
	file := filepath.Join(dir, "auto.json")
	os.WriteFile(file, content, 0o600)
	if out, err := exec.Command(core, "check", "-c", file).CombinedOutput(); err != nil {
		t.Errorf("auto: the core says: %s", out)
	}
	_ = reflect.DeepEqual
}
