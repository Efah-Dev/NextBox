package link

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Throwaway keys and certificates, made anew at every run. They have to be
// real ones: the parser refuses what the core could not load.
type ovpnTestPKI struct {
	caDER, certDER []byte
	// as the options hold them, a string for each line
	ca, cert, key, ta, v2 []string
}

var ovpnPKI = func() (p ovpnTestPKI) {
	lines := func(kind string, b []byte) []string {
		return strings.Split(strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: b}))), "\n")
	}
	random := func(n int) []byte {
		b := make([]byte, n)
		rand.Read(b)
		return b
	}
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "throwaway CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "throwaway client"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	var err error
	if p.caDER, err = x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey); err != nil {
		panic(err)
	}
	if p.certDER, err = x509.CreateCertificate(rand.Reader, template, caTemplate, &key.PublicKey, caKey); err != nil {
		panic(err)
	}
	keyDER, _ := x509.MarshalPKCS8PrivateKey(key)
	p.ca, p.cert, p.key = lines("CERTIFICATE", p.caDER), lines("CERTIFICATE", p.certDER), lines("PRIVATE KEY", keyDER)
	// a static key: 256 bytes in hex, 16 to a line
	p.ta = []string{"-----BEGIN OpenVPN Static key V1-----"}
	for h := hex.EncodeToString(random(256)); h != ""; h = h[32:] {
		p.ta = append(p.ta, h[:32])
	}
	p.ta = append(p.ta, "-----END OpenVPN Static key V1-----")
	// a tls-crypt-v2 client key: 256 bytes of keys and the part the server wrapped
	p.v2 = lines("OpenVPN tls-crypt-v2 client key", random(256+40))
	return p
}()

// ovpnBlock is lines as an inline block of a profile.
func ovpnBlock(name string, lines ...[]string) string {
	return "<" + name + ">\n" + strings.Join(slices.Concat(lines...), "\n") + "\n</" + name + ">\n"
}

// ovpnJ is lines as a JSON array, for what the options are expected to be.
func ovpnJ(lines ...[]string) string {
	b, _ := json.Marshal(slices.Concat(lines...))
	return string(b)
}

var (
	ovpnTestCA   = ovpnBlock("ca", ovpnPKI.ca)
	ovpnTestCert = ovpnBlock("cert", ovpnPKI.cert)
	ovpnTestKey  = ovpnBlock("key", ovpnPKI.key)
	ovpnTestTA   = strings.Join(ovpnPKI.ta, "\n") + "\n" // without the tags: it is tls-auth, tls-crypt and secret
)

// ovpnMinimal is the smallest TLS profile: a server and a CA.
var ovpnMinimal = "client\nremote vpn.example.com 1194\n" + ovpnTestCA

func ovpnParse(t *testing.T, text string) *OVPN {
	t.Helper()
	o, err := ParseOVPN(text)
	if err != nil {
		t.Fatalf("ParseOVPN: %v\n%s", err, text)
	}
	if o.Node == nil || o.Node.Name != "" || o.Node.Type() != "openvpn-client" {
		t.Fatalf("node: %+v", o.Node)
	}
	return o
}

// ovpnSame compares endpoint options with their JSON form.
func ovpnSame(t *testing.T, got map[string]any, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad expectation: %v", err)
	}
	b, _ := json.Marshal(got)
	var g any
	json.Unmarshal(b, &g)
	if !reflect.DeepEqual(g, w) {
		wb, _ := json.MarshalIndent(w, "", " ")
		gb, _ := json.MarshalIndent(g, "", " ")
		t.Errorf("options differ\n got: %s\nwant: %s", gb, wb)
	}
}

func TestOVPNFields(t *testing.T) {
	for line, want := range map[string][]string{
		`remote vpn.example.com 1194 udp`:        {"remote", "vpn.example.com", "1194", "udp"},
		"  remote\tvpn.example.com   443  ":      {"remote", "vpn.example.com", "443"},
		`# a comment`:                            nil,
		`; another`:                              nil,
		`remote a.example 1194 # the main one`:   {"remote", "a.example", "1194"},
		`remote a.example ;1194`:                 {"remote", "a.example"},
		`verify-x509-name "C=US, CN=srv" name`:   {"verify-x509-name", "C=US, CN=srv", "name"},
		`verify-x509-name 'it''s' name`:          {"verify-x509-name", "its", "name"},
		`ca "C:\\certs\\my ca.crt"`:              {"ca", `C:\certs\my ca.crt`},
		`ca 'C:\certs\ca.crt'`:                   {"ca", `C:\certs\ca.crt`},
		`ca my\ ca.crt`:                          {"ca", "my ca.crt"},
		`static-challenge "Enter #1; now" 1`:     {"static-challenge", "Enter #1; now", "1"},
		`setenv FORWARD_COMPATIBLE 1`:            {"setenv", "FORWARD_COMPATIBLE", "1"},
		`auth-user-pass ""`:                      {"auth-user-pass", ""},
		`http-proxy-option CUSTOM-HEADER a#b`:    {"http-proxy-option", "CUSTOM-HEADER", "a#b"},
		`remote 2001:db8::1 1194`:                {"remote", "2001:db8::1", "1194"},
		`pull-filter ignore "dhcp-option DNS"  `: {"pull-filter", "ignore", "dhcp-option DNS"},
	} {
		if got := ovpnFields(line); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

func TestLooksLikeOVPN(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want bool
	}{
		"profile":           {ovpnMinimal, true},
		"bom and crlf":      {"\uFEFFclient\r\ndev tun\r\nremote vpn.example.com 1194\r\n", true},
		"dashes":            {"--client\n--remote vpn.example.com\n", true},
		"comments first":    {"# https://example.com/how-to\n; made by a panel\nclient\nproto udp\nremote 192.0.2.1 1194\n", true},
		"static key":        {"dev tun\nremote 192.0.2.1\nifconfig 10.8.0.2 10.8.0.1\n<secret>\n" + ovpnTestTA + "</secret>\n", true},
		"connection blocks": {"client\n<connection>\nremote a.example 443 tcp\n</connection>\n" + ovpnTestCA, true},
		"ipv6 server":       {"client\nremote 2001:db8::1 1194\n", true},
		"server config":     {"port 1194\nproto udp\ndev tun\nserver 10.8.0.0 255.255.255.0\nca ca.crt\n", true},
		"cut off":           {"client\nremote vpn.example.com\n<ca>\n-----BEGIN CERTIFICATE-----\nQ0E=\n", true},
		"empty":             {"  \n", false},
		"links":             {"vless://uuid@a.example:443?security=tls#A\ntrojan://p@b.example:443#B\n", false},
		"base64":            {"dmxlc3M6Ly91dWlkQGEuZXhhbXBsZTo0NDM/c2VjdXJpdHk9dGxzI0E=", false},
		"clash":             {"mixed-port: 7890\nproxies:\n  - {name: a, type: ss, server: a.example, port: 443, cipher: aes-128-gcm, password: p}\n", false},
		"clash with dev":    {"port: 7890\ntun:\n  enable: true\n  dev tun\nproxies: []\n", false},
		"json":              {`{"outbounds": [{"type": "vless", "server": "remote", "tag": "client"}]}`, false},
		"surge":             {"[General]\nloglevel = notify\n[Proxy]\nHK = snell, hk.example, 8443, psk=secret, version=4\n", false},
		"ini":               {"remote = a.example\nclient = yes\n", false},
		"one word":          {"client\n", false},
		"prose":             {"remote work is fine\n", false},
	} {
		if got := LooksLikeOVPN(c.text); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// A profile as providers hand them out: everything inline, a UDP and a TCP
// server, a login to ask for, and the usual lines around it.
func TestParseOVPNFull(t *testing.T) {
	text := "\uFEFF# Example VPN, see https://example.com/setup\r\n" +
		"client\r\n" +
		"dev tun\r\n" +
		"proto udp\r\n" +
		"remote vpn1.example.com 1194\r\n" +
		"remote vpn2.example.com 443 tcp-client ; the way through firewalls\r\n" +
		"--remote 198.51.100.7\r\n" +
		"remote-random\r\n" +
		"resolv-retry infinite\r\nnobind\r\npersist-key\r\npersist-tun\r\nauth-nocache\r\nverb 3\r\nmute 20\r\nfloat\r\n" +
		"auth-user-pass\r\n" +
		"cipher aes-256-cbc\r\n" +
		"auth SHA512\r\n" +
		"comp-lzo\r\n" +
		"remote-cert-tls server\r\n" +
		"verify-x509-name \"C=US, O=Example, CN=vpn server\"\r\n" +
		"tls-version-min 1.2 or-highest\r\n" +
		"tls-cipher TLS-DHE-RSA-WITH-AES-256-GCM-SHA384:TLS-ECDHE-RSA-WITH-AES-256-GCM-SHA384:ECDHE-RSA-CHACHA20-POLY1305\r\n" +
		"tls-groups X25519:secp384r1:brainpoolP256r1\r\n" +
		"reneg-sec 0\r\n" +
		"keepalive 10 60\r\n" +
		"mssfix 1400\r\n" +
		"tun-mtu 1400\r\n" +
		"explicit-exit-notify 2\r\n" +
		"route-nopull\r\n" +
		"pull-filter ignore \"dhcp-option DNS\"\r\n" +
		"redirect-gateway def1 bypass-dhcp\r\nroute 10.0.0.0 255.0.0.0\r\ndhcp-option DNS 10.8.0.1\r\nblock-outside-dns\r\n" +
		"setenv CLIENT_CERT 0\r\nscript-security 2\r\n" +
		"http-proxy 10.0.0.1 3128\r\n" +
		"crl-verify crl.pem\r\n" +
		"tls-ciphersuites TLS_AES_256_GCM_SHA384\r\n" +
		"http-proxy 10.0.0.1 3128\r\n" +
		strings.ReplaceAll(ovpnTestCA+ovpnTestCert+ovpnTestKey+"<tls-crypt>\n#\n# 2048 bit OpenVPN static key\n#\n"+ovpnTestTA+"</tls-crypt>\n", "\n", "\r\n")
	o := ovpnParse(t, text)
	ovpnSame(t, o.Node.Outbound, `{
		"type": "openvpn-client",
		"network": "udp",
		"servers": [
			{"server": "vpn1.example.com", "server_port": 1194},
			{"server": "vpn2.example.com", "server_port": 443, "network": "tcp"},
			{"server": "198.51.100.7", "server_port": 1194}
		],
		"remote_random": true,
		"data_ciphers": ["AES-256-GCM", "AES-128-GCM", "CHACHA20-POLY1305", "AES-256-CBC"],
		"data_ciphers_fallback": "AES-256-CBC",
		"auth": "SHA512",
		"compression_lzo": "adaptive",
		"renegotiate_disabled": true,
		"ping_interval": "10s",
		"ping_restart": "60s",
		"mss_fix": 1400,
		"mtu": 1400,
		"explicit_exit_notify": 2,
		"route_no_pull": true,
		"pull_filters": [{"action": "ignore", "text": "dhcp-option DNS"}],
		"tls": {
			"certificate": `+ovpnJ(ovpnPKI.ca)+`,
			"client_certificate": `+ovpnJ(ovpnPKI.cert)+`,
			"client_key": `+ovpnJ(ovpnPKI.key)+`,
			"remote_certificate_tls": "server",
			"server_name": "C=US, O=Example, CN=vpn server",
			"server_name_type": "subject",
			"version_min": "1.2",
			"cipher": "TLS-ECDHE-RSA-WITH-AES-256-GCM-SHA384:ECDHE-RSA-CHACHA20-POLY1305",
			"groups": "X25519:secp384r1",
			"control_wrap": {
				"type": "tls_crypt",
				"key": `+ovpnJ(ovpnPKI.ta)+`
			}
		}
	}`)
	if !o.NeedsLogin {
		t.Error("the login is not asked for")
	}
	if want := []string{"http-proxy 10.0.0.1 3128", "crl-verify crl.pem", "tls-ciphersuites TLS_AES_256_GCM_SHA384"}; !slices.Equal(o.Ignored, want) {
		t.Errorf("ignored %q, want %q", o.Ignored, want)
	}
	if len(o.Files) != 0 {
		t.Errorf("files %q", o.Files)
	}
}

// The servers: their ports and transports, and where the defaults come from.
func TestParseOVPNRemotes(t *testing.T) {
	for name, c := range map[string]struct{ lines, want string }{
		"defaults": {"remote vpn.example.com",
			`{"server": "vpn.example.com", "server_port": 1194, "network": "udp"}`},
		"port and proto lines": {"proto tcp-client\nport 443\nremote vpn.example.com",
			`{"server": "vpn.example.com", "server_port": 443, "network": "tcp"}`},
		"defaults after the server": {"remote vpn.example.com\nrport 8443\nproto tcp6",
			`{"server": "vpn.example.com", "server_port": 8443, "network": "tcp6"}`},
		"its own": {"proto tcp\nport 443\nremote 192.0.2.1 53 udp4",
			`{"server": "192.0.2.1", "server_port": 53, "network": "udp4"}`},
		"ipv6": {"remote [2001:db8::1] 1194 udp6",
			`{"server": "2001:db8::1", "server_port": 1194, "network": "udp6"}`},
		"one server, random": {"remote-random\nremote a.example 1194 tcp4-client",
			`{"server": "a.example", "server_port": 1194, "network": "tcp4"}`},
		"several": {"proto tcp\nremote a.example 443\nremote b.example 1194 udp\nremote c.example",
			`{"network": "tcp", "servers": [{"server": "a.example", "server_port": 443},
			  {"server": "b.example", "server_port": 1194, "network": "udp"}, {"server": "c.example", "server_port": 1194}]}`},
		"connection blocks": {"port 1194\n<connection>\nremote a.example\nproto tcp\nport 443\n</connection>\n" +
			"<connection>\nremote b.example 53 udp\n</connection>\n<connection>\nremote c.example\n</connection>",
			`{"network": "udp", "servers": [{"server": "a.example", "server_port": 443, "network": "tcp"},
			  {"server": "b.example", "server_port": 53}, {"server": "c.example", "server_port": 1194}]}`},
	} {
		o := ovpnParse(t, c.lines+"\n"+ovpnTestCA)
		got := map[string]any{}
		for _, k := range []string{"server", "server_port", "network", "servers", "remote_random"} {
			if v, ok := o.Node.Outbound[k]; ok {
				got[k] = v
			}
		}
		t.Run(name, func(t *testing.T) { ovpnSame(t, got, c.want) })
	}
}

// The data ciphers. The core refuses "cipher" with TLS, so it becomes the
// fallback and one of those offered.
func TestParseOVPNCiphers(t *testing.T) {
	for name, c := range map[string]struct {
		lines    string
		ciphers  []string
		fallback string
		ignored  []string
	}{
		"none named":      {"", nil, "", nil},
		"one offered":     {"cipher AES-256-GCM", nil, "AES-256-GCM", nil},
		"an old one":      {"cipher bf-cbc", []string{"AES-256-GCM", "AES-128-GCM", "CHACHA20-POLY1305", "BF-CBC"}, "BF-CBC", nil},
		"a list":          {"data-ciphers AES-256-GCM:?chacha20-poly1305:?FUTURE-1", []string{"AES-256-GCM", "CHACHA20-POLY1305"}, "", nil},
		"a list and one":  {"data-ciphers AES-256-GCM:AES-128-GCM\ncipher AES-128-CBC", []string{"AES-256-GCM", "AES-128-GCM", "AES-128-CBC"}, "AES-128-CBC", nil},
		"one in the list": {"cipher AES-128-GCM\nncp-ciphers AES-128-GCM", []string{"AES-128-GCM"}, "AES-128-GCM", nil},
		"its own fallback": {"data-ciphers-fallback AES-256-CBC\ncipher AES-128-CBC",
			[]string{"AES-256-GCM", "AES-128-GCM", "CHACHA20-POLY1305", "AES-128-CBC"}, "AES-256-CBC", nil},
		"a stream form": {"cipher AES-256-CFB", []string{"AES-256-GCM", "AES-128-GCM", "CHACHA20-POLY1305", "AES-256-CFB"}, "AES-256-CFB", nil},
		"not a cipher":  {"cipher AES-256-XTS\ndata-ciphers FOO:BAR", nil, "", []string{"cipher AES-256-XTS", "data-ciphers FOO:BAR"}},
	} {
		o := ovpnParse(t, ovpnMinimal+c.lines+"\n")
		ob := o.Node.Outbound
		if got := strList(ob, "data_ciphers"); !slices.Equal(got, c.ciphers) {
			t.Errorf("%s: data_ciphers %q, want %q", name, got, c.ciphers)
		}
		if got, _ := ob["data_ciphers_fallback"].(string); got != c.fallback {
			t.Errorf("%s: fallback %q, want %q", name, got, c.fallback)
		}
		if _, has := ob["cipher"]; has {
			t.Errorf("%s: cipher is set, which the core refuses with TLS", name)
		}
		if !slices.Equal(o.Ignored, c.ignored) {
			t.Errorf("%s: ignored %q, want %q", name, o.Ignored, c.ignored)
		}
	}
}

// One directive at a time: what it becomes at the top of the options.
func TestParseOVPNOptions(t *testing.T) {
	for lines, want := range map[string]string{
		"auth sha256":                            `{"auth": "SHA256"}`,
		"auth SHA-1":                             `{"auth": "SHA1"}`,
		"auth none":                              `{"auth": "NONE"}`,
		"comp-lzo":                               `{"compression_lzo": "adaptive"}`,
		"comp-lzo no":                            `{"compression_lzo": "no"}`,
		"compress":                               `{"compression": "stub"}`,
		"compress lz4-v2":                        `{"compression": "lz4-v2"}`,
		"compress lzo":                           `{"compression_lzo": "yes"}`,
		"compress migrate":                       `{}`,
		"compress lz4\nallow-compression asym":   `{"compression": "lz4", "allow_compression": "asym"}`,
		"compress stub-v2\nallow-compression no": `{"compression": "stub-v2", "allow_compression": "no"}`,
		"comp-lzo yes\nallow-compression no":     `{"compression_lzo": "yes"}`,
		"reneg-sec 3600":                         `{"renegotiate_interval": "3600s"}`,
		"reneg-sec 0":                            `{"renegotiate_disabled": true}`,
		"reneg-bytes 1000000\nreneg-pkts 5000":   `{"renegotiate_bytes": 1000000, "renegotiate_packets": 5000}`,
		"ping 15\nping-restart 0":                `{"ping_interval": "15s", "ping_restart_disabled": true}`,
		"keepalive 10 120":                       `{"ping_interval": "10s", "ping_restart": "120s"}`,
		"mssfix":                                 `{}`,
		"mssfix 0":                               `{"mss_fix_disabled": true}`,
		"mssfix 1300 mtu":                        `{"mss_fix": 1300, "mss_fix_mode": "mtu"}`,
		"fragment 1300":                          `{"fragment": 1300}`,
		"tun-mtu 1380":                           `{"mtu": 1380}`,
		"explicit-exit-notify":                   `{"explicit_exit_notify": 1}`,
		"explicit-exit-notify 0":                 `{}`,
		"replay-window 128 30":                   `{"replay_window": 128, "replay_window_time": "30s"}`,
		"tls-timeout 4\nhand-window 30":          `{"tls_timeout": "4s", "handshake_window": "30s"}`,
		"topology subnet":                        `{"topology": "subnet"}`,
		"route-nopull":                           `{"route_no_pull": true}`,
		"pull-filter accept route\npull-filter ignore \"redirect-gateway\"": `{"pull_filters":
			[{"action": "accept", "text": "route"}, {"action": "ignore", "text": "redirect-gateway"}]}`,
		"auth-retry nointeract": `{"auth_retry": "nointeract"}`,
		"auth-retry interact":   `{}`,
		"remote-random":         `{}`,
		// what NextBox does itself, or has no use for
		"redirect-gateway def1 ipv6\nroute 10.0.0.0 255.0.0.0\nroute-ipv6 2000::/3\nblock-ipv6":     `{}`,
		"dhcp-option DNS 10.8.0.1\ndhcp-option DOMAIN example.com\nblock-outside-dns\nregister-dns": `{}`,
		"dev tun0\ndev-type tun\npull\ntls-client\nsetenv opt foo\nsndbuf 0\nrcvbuf 0\nup /etc/up":  `{}`,
	} {
		o := ovpnParse(t, ovpnMinimal+lines+"\n")
		got := map[string]any{}
		for k, v := range o.Node.Outbound {
			switch k {
			case "type", "server", "server_port", "network", "tls":
			default:
				got[k] = v
			}
		}
		t.Run(lines, func(t *testing.T) { ovpnSame(t, got, want) })
		ignored := []string(nil)
		if lines == "comp-lzo yes\nallow-compression no" {
			ignored = []string{"allow-compression no"} // the two together stop the core
		}
		if !slices.Equal(o.Ignored, ignored) {
			t.Errorf("%q: ignored %q", lines, o.Ignored)
		}
	}
}

// What goes into "tls" next to the CA.
func TestParseOVPNTLS(t *testing.T) {
	fp := strings.Repeat("AB:", 31) + "CD"
	hex := strings.ToLower(strings.ReplaceAll(fp, ":", ""))
	key := ovpnJ(ovpnPKI.ta)
	for lines, want := range map[string]string{
		// OpenVPN does not check what the certificate is for unless told to
		"":                           `{"remote_certificate_tls": "none"}`,
		"remote-cert-tls server":     `{"remote_certificate_tls": "server"}`,
		"ns-cert-type server":        `{"remote_certificate_tls": "none", "ns_certificate_type": "server"}`,
		"remote-cert-eku serverAuth": `{"remote_certificate_eku": "TLS Web Server Authentication"}`,
		"remote-cert-eku 1.3.6.1.5.5.7.3.1\nremote-cert-ku a0 88":                   `{"remote_certificate_eku": "1.3.6.1.5.5.7.3.1", "remote_certificate_ku": ["a0", "88"]}`,
		"remote-cert-tls server\nremote-cert-eku \"TLS Web Server Authentication\"": `{"remote_certificate_tls": "server"}`,
		"verify-x509-name vpn.example.com name":                                     `{"remote_certificate_tls": "none", "server_name": "vpn.example.com", "server_name_type": "name"}`,
		"verify-x509-name vpn- name-prefix":                                         `{"remote_certificate_tls": "none", "server_name": "vpn-", "server_name_type": "name-prefix"}`,
		"verify-x509-name 'C=US, CN=vpn'":                                           `{"remote_certificate_tls": "none", "server_name": "C=US, CN=vpn", "server_name_type": "subject"}`,
		"tls-version-min 1.3\ntls-version-max 1.3":                                  `{"remote_certificate_tls": "none", "version_min": "1.3", "version_max": "1.3"}`,
		"tls-cert-profile preferred":                                                `{"remote_certificate_tls": "none", "certificate_profile": "preferred"}`,
		"tls-cipher TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256:AES256-SHA":             `{"remote_certificate_tls": "none", "cipher": "TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256:AES256-SHA"}`,
		"tls-groups secp521r1":                                                      `{"remote_certificate_tls": "none", "groups": "secp521r1"}`,
		"peer-fingerprint " + fp:                                                    `{"remote_certificate_tls": "none", "peer_fingerprint": ["` + hex + `"]}`,
		"<peer-fingerprint>\n" + fp + "\n" + fp + "\n</peer-fingerprint>":           `{"remote_certificate_tls": "none", "peer_fingerprint": ["` + hex + `"]}`,
		"<tls-auth>\n" + ovpnTestTA + "</tls-auth>\nkey-direction 1":                `{"remote_certificate_tls": "none", "control_wrap": {"type": "tls_auth", "direction": "client", "key": ` + key + `}}`,
		"key-direction 0\n<tls-auth>\n" + ovpnTestTA + "</tls-auth>":                `{"remote_certificate_tls": "none", "control_wrap": {"type": "tls_auth", "direction": "server", "key": ` + key + `}}`,
		"tls-auth [inline] 1\n<tls-auth>\n" + ovpnTestTA + "</tls-auth>":            `{"remote_certificate_tls": "none", "control_wrap": {"type": "tls_auth", "direction": "client", "key": ` + key + `}}`,
		"<tls-auth>\n" + ovpnTestTA + "</tls-auth>":                                 `{"remote_certificate_tls": "none", "control_wrap": {"type": "tls_auth", "key": ` + key + `}}`,
		// the direction is tls-auth's only
		"key-direction 1\n<tls-crypt>\n" + ovpnTestTA + "</tls-crypt>": `{"remote_certificate_tls": "none", "control_wrap": {"type": "tls_crypt", "key": ` + key + `}}`,
		ovpnBlock("tls-crypt-v2", ovpnPKI.v2): `{"remote_certificate_tls": "none",
			"control_wrap": {"type": "tls_crypt_v2", "key": ` + ovpnJ(ovpnPKI.v2) + `}}`,
		// the certificates between the client's and the CA follow the client's
		ovpnTestCert + ovpnTestKey + ovpnBlock("extra-certs", ovpnPKI.ca): `{"remote_certificate_tls": "none",
			"client_certificate": ` + ovpnJ(ovpnPKI.cert, ovpnPKI.ca) + `,
			"client_key": ` + ovpnJ(ovpnPKI.key) + `}`,
	} {
		o := ovpnParse(t, ovpnMinimal+lines+"\n")
		got := map[string]any{}
		for k, v := range obj(o.Node.Outbound, "tls") {
			if k != "certificate" {
				got[k] = v
			}
		}
		t.Run(lines, func(t *testing.T) { ovpnSame(t, got, want) })
	}

	// a server known by its fingerprint needs no CA
	o := ovpnParse(t, "client\nremote vpn.example.com\npeer-fingerprint "+fp+"\n")
	if tls := obj(o.Node.Outbound, "tls"); tls["certificate"] != nil || len(strList(tls, "peer_fingerprint")) != 1 {
		t.Errorf("fingerprint only: %v", tls)
	}
	// suites and groups the core has none of are left out, and told when none is left
	o = ovpnParse(t, ovpnMinimal+"tls-cipher TLS-DHE-RSA-WITH-AES-256-GCM-SHA384:DHE-RSA-AES256-SHA\ntls-groups ffdhe2048\ntls-version-min 1.4\n")
	if tls := obj(o.Node.Outbound, "tls"); tls["cipher"] != nil || tls["groups"] != nil || tls["version_min"] != nil {
		t.Errorf("unknown names kept: %v", tls)
	}
	if len(o.Ignored) != 3 {
		t.Errorf("ignored %q", o.Ignored)
	}
}

// The text in front of a certificate, empty lines and the comments of a key
// file are left out, and what is left is what the profile held.
func TestParseOVPNMaterialKept(t *testing.T) {
	text := "client\nremote vpn.example.com 1194\n" + ovpnTestCA +
		"<cert>\nCertificate:\n    Data:\n        Version: 3 (0x2)\n        Subject: CN=throwaway client\n" + strings.Join(ovpnPKI.cert, "\n") + "\n</cert>\n" +
		"<key>\n\n" + strings.Join(ovpnPKI.key, "\n  \n") + "\n\n</key>\n" +
		"<tls-auth>\n#\n# 2048 bit OpenVPN static key\n#\n" + ovpnTestTA + "</tls-auth>\n"
	tlsOptions := obj(ovpnParse(t, text).Node.Outbound, "tls")

	// as the core joins them
	join := func(k string) []byte { return []byte(strings.Join(strList(tlsOptions, k), "\n")) }
	if block, _ := pem.Decode(join("certificate")); block == nil || !slices.Equal(block.Bytes, ovpnPKI.caDER) {
		t.Error("the CA is not the one in the profile")
	}
	if got := strList(tlsOptions, "client_certificate"); !slices.Equal(got, ovpnPKI.cert) {
		t.Errorf("the client certificate is %q", got)
	}
	pair, err := tls.X509KeyPair(join("client_certificate"), join("client_key"))
	if err != nil {
		t.Fatalf("certificate and key do not make a pair: %v", err)
	}
	if !slices.Equal(pair.Certificate[0], ovpnPKI.certDER) {
		t.Error("the client certificate is not the one in the profile")
	}
	if got := strList(obj(tlsOptions, "control_wrap"), "key"); !slices.Equal(got, ovpnPKI.ta) {
		t.Errorf("the tls-auth key is %q", got)
	}
}

// Keys and certificates the core cannot load stop it when it starts, with
// every node: such a profile is refused.
func TestParseOVPNBadMaterial(t *testing.T) {
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	otherDER, _ := x509.MarshalPKCS8PrivateKey(other)
	otherKey := strings.Split(strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: otherDER}))), "\n")
	fake := func(kind string) []string {
		return []string{"-----BEGIN " + kind + "-----", "Q0E=", "-----END " + kind + "-----"}
	}
	short := []string{ovpnPKI.ta[0], ovpnPKI.ta[1], ovpnPKI.ta[len(ovpnPKI.ta)-1]}
	base := "client\nremote vpn.example.com 1194\n"
	for name, c := range map[string]struct{ text, want string }{
		"ca":                    {base + ovpnBlock("ca", fake("CERTIFICATE")), "ca"},
		"ca, one of two":        {base + ovpnBlock("ca", ovpnPKI.ca, fake("CERTIFICATE")), "ca"},
		"ca, no certificate":    {base + ovpnBlock("ca", ovpnPKI.key), "ca"},
		"cert":                  {ovpnMinimal + ovpnBlock("cert", fake("CERTIFICATE")) + ovpnTestKey, "cert"},
		"extra-certs":           {ovpnMinimal + ovpnTestCert + ovpnTestKey + ovpnBlock("extra-certs", fake("CERTIFICATE")), "cert"},
		"key":                   {ovpnMinimal + ovpnTestCert + ovpnBlock("key", fake("PRIVATE KEY")), "key"},
		"key of another":        {ovpnMinimal + ovpnTestCert + ovpnBlock("key", otherKey), "key"},
		"tls-auth, short":       {ovpnMinimal + ovpnBlock("tls-auth", short), "tls-auth"},
		"tls-crypt, not hex":    {ovpnMinimal + ovpnBlock("tls-crypt", fake("OpenVPN Static key V1")), "tls-crypt"},
		"tls-crypt, no end":     {ovpnMinimal + ovpnBlock("tls-crypt", ovpnPKI.ta[:len(ovpnPKI.ta)-1]), "tls-crypt"},
		"tls-crypt-v2, a v1":    {ovpnMinimal + ovpnBlock("tls-crypt-v2", ovpnPKI.ta), "tls-crypt-v2"},
		"tls-crypt-v2, short":   {ovpnMinimal + ovpnBlock("tls-crypt-v2", fake("OpenVPN tls-crypt-v2 client key")), "tls-crypt-v2"},
		"secret":                {"remote 192.0.2.1\nifconfig 10.8.0.2 10.8.0.1\n" + ovpnBlock("secret", short), "secret"},
		"cert, profile suiteb":  {ovpnMinimal + ovpnTestCert + ovpnTestKey + "tls-cert-profile suiteb\n", ""},
		"static key, no frame":  {ovpnMinimal + ovpnBlock("tls-crypt", ovpnPKI.ta[1:len(ovpnPKI.ta)-1]), ""},
		"file instead of block": {base + "ca ca.crt\ntls-crypt tc.key\n", ""},
	} {
		_, err := ParseOVPN(c.text)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || err.Error() != "OpenVPN 配置里的 "+c.want+" 无效"):
			t.Errorf("%s: %v, want %s refused", name, err, c.want)
		}
	}
}

func TestParseOVPNLogin(t *testing.T) {
	for name, c := range map[string]struct {
		lines          string
		user, password any
		needs          bool
	}{
		"no login":            {"", nil, nil, false},
		"asked":               {"auth-user-pass", nil, nil, true},
		"in a file":           {"auth-user-pass login.txt", nil, nil, true},
		"inline":              {"<auth-user-pass>\nalice\np4ss word \n</auth-user-pass>", "alice", "p4ss word ", false},
		"inline, announced":   {"auth-user-pass\n<auth-user-pass>\r\nalice\r\nsecret\r\n</auth-user-pass>", "alice", "secret", false},
		"inline, name only":   {"<auth-user-pass>\nalice\n</auth-user-pass>", "alice", nil, true},
		"inline, empty block": {"<auth-user-pass>\n</auth-user-pass>", nil, nil, true},
	} {
		o := ovpnParse(t, ovpnMinimal+c.lines+"\n")
		if ob := o.Node.Outbound; ob["username"] != c.user || ob["password"] != c.password || o.NeedsLogin != c.needs {
			t.Errorf("%s: username %v, password %v, needs login %v", name, ob["username"], ob["password"], o.NeedsLogin)
		}
		if len(o.Files) != 0 || len(o.Ignored) != 0 {
			t.Errorf("%s: files %q, ignored %q", name, o.Files, o.Ignored)
		}
	}
}

// Keys and certificates in files of their own: the node is not complete.
func TestParseOVPNFiles(t *testing.T) {
	o := ovpnParse(t, "client\nremote vpn.example.com 1194\nca ca.crt\ncert \"my client.crt\"\nkey client.key\ntls-auth ta.key 1\nauth-user-pass pass.txt\n")
	if want := []string{"ca ca.crt", "cert my client.crt", "key client.key", "tls-auth ta.key 1"}; !slices.Equal(o.Files, want) {
		t.Errorf("files %q, want %q", o.Files, want)
	}
	if tls := obj(o.Node.Outbound, "tls"); tls["certificate"] != nil || tls["control_wrap"] != nil {
		t.Errorf("tls of a profile without its files: %v", tls)
	}
	if !o.NeedsLogin || len(o.Ignored) != 0 {
		t.Errorf("needs login %v, ignored %q", o.NeedsLogin, o.Ignored)
	}

	// what is inline is not waited for, wherever the file is named
	o = ovpnParse(t, "client\nremote vpn.example.com\nca ca.crt\n"+ovpnTestCA+ovpnTestCert+"cert client.crt\nkey client.key\n")
	if want := []string{"key client.key"}; !slices.Equal(o.Files, want) {
		t.Errorf("files %q, want %q", o.Files, want)
	}
	o = ovpnParse(t, "remote 192.0.2.1\nifconfig 10.8.0.2 10.8.0.1\nsecret static.key 1\n")
	if want := []string{"secret static.key 1"}; !slices.Equal(o.Files, want) || o.Node.Outbound["mode"] != "static_key" {
		t.Errorf("files %q, options %v", o.Files, o.Node.Outbound)
	}
}

func TestParseOVPNStaticKey(t *testing.T) {
	o := ovpnParse(t, "dev tun\nproto tcp-client\nremote 192.0.2.1 1194\nifconfig 10.8.0.2 10.8.0.1\nifconfig-ipv6 fd00::2/64 fd00::1\n"+
		"cipher AES-256-CBC\nauth SHA256\nkey-direction 1\nkeepalive 10 60\nmssfix 0\n"+
		// what only a TLS session has
		"reneg-sec 0\nroute-nopull\nauth-user-pass\ntls-timeout 4\n"+
		"<secret>\n#\n# 2048 bit OpenVPN static key\n#\n"+ovpnTestTA+"</secret>\n")
	ovpnSame(t, o.Node.Outbound, `{
		"type": "openvpn-client", "mode": "static_key",
		"server": "192.0.2.1", "server_port": 1194, "network": "tcp",
		"static_key": `+ovpnJ(ovpnPKI.ta)+`,
		"key_direction": "client",
		"cipher": "AES-256-CBC", "auth": "SHA256",
		"address": ["10.8.0.2/32", "fd00::2/64"], "peer_address": "10.8.0.1", "peer_address_ipv6": "fd00::1",
		"ping_interval": "10s", "ping_restart": "60s", "mss_fix_disabled": true
	}`)
	if o.NeedsLogin || len(o.Ignored) != 0 || len(o.Files) != 0 {
		t.Errorf("needs login %v, ignored %q, files %q", o.NeedsLogin, o.Ignored, o.Files)
	}

	// no cipher named: OpenVPN's own for a static key
	o = ovpnParse(t, "remote 192.0.2.1\nifconfig 10.8.0.2 10.8.0.1\nsecret [inline]\n<secret>\n"+ovpnTestTA+"</secret>\n")
	if ob := o.Node.Outbound; ob["cipher"] != "BF-CBC" || ob["key_direction"] != nil || ob["network"] != "udp" {
		t.Errorf("defaults: %v", ob)
	}
}

func TestParseOVPNIgnored(t *testing.T) {
	// as written, each once; what the profile marks as optional is not told
	o := ovpnParse(t, ovpnMinimal+"socks-proxy 127.0.0.1 1080\nsocks-proxy 127.0.0.1 1080\nstatic-challenge \"Enter the code\" 1\n"+
		"ifconfig 10.8.0.2 10.8.0.1\nncp-disable\nremote-random-hostname\nfragment 1300\nproto tcp\n"+
		"ignore-unknown-option some-new-thing other-thing\nsome-new-thing 1\nsetenv opt later-thing\nlater-thing a b\n"+
		"<crl-verify>\n-----BEGIN X509 CRL-----\nQ1JM\n-----END X509 CRL-----\n</crl-verify>\n")
	want := []string{
		"socks-proxy 127.0.0.1 1080", "static-challenge Enter the code 1", "ncp-disable", "remote-random-hostname",
		"<crl-verify>", "fragment 1300", "ifconfig 10.8.0.2 10.8.0.1",
	}
	if !slices.Equal(o.Ignored, want) {
		t.Errorf("ignored %q, want %q", o.Ignored, want)
	}
	if _, has := o.Node.Outbound["fragment"]; has {
		t.Error("fragment is kept for a TCP server, which the core refuses")
	}
	// Ignored is shown: a token stays out of it
	o = ovpnParse(t, ovpnMinimal+"auth-token SESS_ID_abcdef\n")
	if want := []string{"auth-token"}; !slices.Equal(o.Ignored, want) {
		t.Errorf("ignored %q, want %q", o.Ignored, want)
	}
}

func TestParseOVPNErrors(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"empty":            {"", "不是 OpenVPN 客户端配置"},
		"something else":   {"hello world\n", "不是 OpenVPN 客户端配置"},
		"server":           {"port 1194\nproto udp\ndev tun\nca ca.crt\ncert server.crt\nkey server.key\ndh dh.pem\nserver 10.8.0.0 255.255.255.0\npush \"redirect-gateway def1\"\n", "这是 OpenVPN 服务端配置"},
		"server mode":      {"mode server\ntls-server\nremote 192.0.2.1\n" + ovpnTestCA, "这是 OpenVPN 服务端配置"},
		"waits for a call": {"proto tcp-server\nremote 192.0.2.1\n" + ovpnTestCA, "不是 OpenVPN 客户端配置"},
		"no server":        {"client\ndev tun\n" + ovpnTestCA, "缺少服务器地址"},
		"tap":              {"client\ndev tap0\nremote vpn.example.com\n" + ovpnTestCA, "OpenVPN 配置用了不支持的 dev tap"},
		"pkcs12":           {"client\nremote vpn.example.com\npkcs12 client.p12\n", "OpenVPN 配置用了不支持的 pkcs12"},
		"pkcs12 inline":    {"client\nremote vpn.example.com\n<pkcs12>\nTUlJ\n</pkcs12>\n", "OpenVPN 配置用了不支持的 pkcs12"},
		"key with a password": {ovpnMinimal + ovpnTestCert + "<key>\n-----BEGIN ENCRYPTED PRIVATE KEY-----\nS0VZ\n-----END ENCRYPTED PRIVATE KEY-----\n</key>\n",
			"OpenVPN 配置用了不支持的 带密码的私钥"},
		"old key with a password": {ovpnMinimal + ovpnTestCert + "<key>\n-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-256-CBC,00\n\nS0VZ\n-----END RSA PRIVATE KEY-----\n</key>\n",
			"OpenVPN 配置用了不支持的 带密码的私钥"},
		"no ca":                      {"client\nremote vpn.example.com\nauth-user-pass\n", "OpenVPN 配置缺少 ca"},
		"no key":                     {ovpnMinimal + ovpnTestCert, "OpenVPN 配置缺少 key"},
		"no cert":                    {ovpnMinimal + "key client.key\n", "OpenVPN 配置缺少 cert"},
		"cut off":                    {"client\nremote vpn.example.com\n<ca>\n-----BEGIN CERTIFICATE-----\nQ0E=\n", "OpenVPN 配置缺少 </ca>"},
		"cut off in the certificate": {ovpnMinimal + "<cert>\n-----BEGIN CERTIFICATE-----\nQ0VS", "OpenVPN 配置缺少 </cert>"},
		"static, no ifconfig":        {"remote 192.0.2.1\n<secret>\n" + ovpnTestTA + "</secret>\n", "OpenVPN 配置缺少 ifconfig"},
		"static, a netmask":          {"remote 192.0.2.1\nifconfig 10.8.0.2 255.255.255.0\n<secret>\n" + ovpnTestTA + "</secret>\n", "OpenVPN 配置缺少 ifconfig"},
		"static, an AEAD cipher": {"remote 192.0.2.1\nifconfig 10.8.0.2 10.8.0.1\ncipher AES-256-GCM\n<secret>\n" + ovpnTestTA + "</secret>\n",
			"OpenVPN 配置用了不支持的 cipher AES-256-GCM"},
	} {
		o, err := ParseOVPN(c.text)
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: %v (%v), want %q", name, err, o, c.want)
		}
	}
}
