package link

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// ovpnFileProfiles are the profiles the parser's own tests read (they hold
// them inside the test functions), on the keys of ovpn_test.go: every
// directive ParseOVPN makes an option of, in each of its forms.
func ovpnFileProfiles() map[string]string {
	fp := strings.Repeat("AB:", 31) + "CD"
	secret := "<secret>\n" + ovpnTestTA + "</secret>\n"
	out := map[string]string{
		"minimal": ovpnMinimal,
		// as providers hand them out
		"full": "# Example VPN, see https://example.com/setup\n" +
			"client\ndev tun\nproto udp\n" +
			"remote vpn1.example.com 1194\n" +
			"remote vpn2.example.com 443 tcp-client ; the way through firewalls\n" +
			"--remote 198.51.100.7\n" +
			"remote-random\n" +
			"resolv-retry infinite\nnobind\npersist-key\npersist-tun\nauth-nocache\nverb 3\nfloat\n" +
			"auth-user-pass\ncipher aes-256-cbc\nauth SHA512\ncomp-lzo\n" +
			"remote-cert-tls server\n" +
			"verify-x509-name \"C=US, O=Example, CN=vpn server\"\n" +
			"tls-version-min 1.2 or-highest\n" +
			"tls-cipher TLS-DHE-RSA-WITH-AES-256-GCM-SHA384:TLS-ECDHE-RSA-WITH-AES-256-GCM-SHA384:ECDHE-RSA-CHACHA20-POLY1305\n" +
			"tls-groups X25519:secp384r1:brainpoolP256r1\n" +
			"reneg-sec 0\nkeepalive 10 60\nmssfix 1400\ntun-mtu 1400\nexplicit-exit-notify 2\n" +
			"route-nopull\npull-filter ignore \"dhcp-option DNS\"\n" +
			"redirect-gateway def1 bypass-dhcp\nroute 10.0.0.0 255.0.0.0\ndhcp-option DNS 10.8.0.1\n" +
			"http-proxy 10.0.0.1 3128\ncrl-verify crl.pem\n" +
			ovpnTestCA + ovpnTestCert + ovpnTestKey +
			"<tls-crypt>\n#\n# 2048 bit OpenVPN static key\n#\n" + ovpnTestTA + "</tls-crypt>\n",
		"text around the keys": "client\nremote vpn.example.com 1194\n" + ovpnTestCA +
			"<cert>\nCertificate:\n    Data:\n        Version: 3 (0x2)\n" + strings.Join(ovpnPKI.cert, "\n") + "\n</cert>\n" +
			"<key>\n\n" + strings.Join(ovpnPKI.key, "\n  \n") + "\n\n</key>\n" +
			"<tls-auth>\n#\n# 2048 bit OpenVPN static key\n#\n" + ovpnTestTA + "</tls-auth>\n",
		"left out": ovpnMinimal + "socks-proxy 127.0.0.1 1080\nstatic-challenge \"Enter the code\" 1\n" +
			"ifconfig 10.8.0.2 10.8.0.1\nncp-disable\nfragment 1300\nproto tcp\nauth-token SESS_ID_abcdef\n",
		"fingerprint, no ca": "client\nremote vpn.example.com\npeer-fingerprint " + fp + "\n",
		"quotes in a name":   ovpnMinimal + `verify-x509-name "CN=the \"vpn\" server, O=a\\b #1; 'x'" name` + "\n",

		"static key": "dev tun\nproto tcp-client\nremote 192.0.2.1 1194\nifconfig 10.8.0.2 10.8.0.1\nifconfig-ipv6 fd00::2/64 fd00::1\n" +
			"cipher AES-256-CBC\nauth SHA256\nkey-direction 1\nkeepalive 10 60\nmssfix 0\n" +
			"reneg-sec 0\nroute-nopull\nauth-user-pass\ntls-timeout 4\n" +
			"<secret>\n#\n# 2048 bit OpenVPN static key\n#\n" + ovpnTestTA + "</secret>\n",
		"static key, defaults":  "remote 192.0.2.1\nifconfig 10.8.0.2 10.8.0.1\nsecret [inline]\n" + secret,
		"static key, direction": "remote 192.0.2.1 1194 udp4\nifconfig 10.8.0.2 10.8.0.1\nsecret [inline] 0\nfragment 1300\ncompress lz4\n" + secret,
		"static key, ipv6 only": "remote 2001:db8::1\nifconfig-ipv6 fd00::2/64 fd00::1\n" + secret,
	}
	for name, lines := range map[string]string{
		// the servers
		"remote, defaults":         "remote vpn.example.com",
		"remote, proto and port":   "proto tcp-client\nport 443\nremote vpn.example.com",
		"remote, defaults after":   "remote vpn.example.com\nrport 8443\nproto tcp6",
		"remote, its own":          "proto tcp\nport 443\nremote 192.0.2.1 53 udp4",
		"remote, ipv6":             "remote [2001:db8::1] 1194 udp6",
		"remote, one and random":   "remote-random\nremote a.example 1194 tcp4-client",
		"remotes":                  "proto tcp\nremote a.example 443\nremote b.example 1194 udp\nremote c.example",
		"remotes, random":          "remote a.example\nremote b.example 443 tcp\nremote-random",
		"remotes, one connection":  "client\n<connection>\nremote a.example 443 tcp\n</connection>",
		"remotes, connections":     "port 1194\n<connection>\nremote a.example\nproto tcp\nport 443\n</connection>\n<connection>\nremote b.example 53 udp\n</connection>\n<connection>\nremote c.example\n</connection>",
		"remotes, fragment refuse": "remote a.example\nremote b.example 443 tcp\nfragment 1300",
	} {
		out[name] = lines + "\n" + ovpnTestCA
	}
	for _, lines := range []string{
		// the data ciphers
		"cipher AES-256-GCM",
		"cipher bf-cbc",
		"data-ciphers AES-256-GCM:?chacha20-poly1305:?FUTURE-1",
		"data-ciphers AES-256-GCM:AES-128-GCM\ncipher AES-128-CBC",
		"cipher AES-128-GCM\nncp-ciphers AES-128-GCM",
		"data-ciphers-fallback AES-256-CBC\ncipher AES-128-CBC",
		"data-ciphers-fallback AES-256-CBC",
		"cipher AES-256-CFB",
		"cipher AES-256-XTS\ndata-ciphers FOO:BAR",
		// one option at a time
		"auth sha256", "auth SHA-1", "auth none",
		"comp-lzo", "comp-lzo no", "comp-lzo yes",
		"compress", "compress lz4-v2", "compress lzo", "compress migrate",
		"compress lz4\nallow-compression asym",
		"compress stub-v2\nallow-compression no",
		"comp-lzo yes\nallow-compression no",
		"compress stub\ncomp-lzo no\nallow-compression yes",
		"reneg-sec 3600", "reneg-sec 0",
		"reneg-bytes 1000000\nreneg-pkts 5000",
		"ping 15\nping-restart 0",
		"keepalive 10 120",
		"mssfix", "mssfix 0", "mssfix 1300", "mssfix 1300 mtu", "mssfix 1200 fixed",
		"fragment 1300",
		"tun-mtu 1380",
		"explicit-exit-notify", "explicit-exit-notify 0", "explicit-exit-notify 3",
		"replay-window 128 30", "replay-window 64",
		"tls-timeout 4\nhand-window 30",
		"topology subnet",
		"route-nopull",
		"pull-filter accept route\npull-filter ignore \"redirect-gateway\"\npull-filter reject \"dhcp-option DNS 10.\"",
		"auth-retry nointeract", "auth-retry interact",
		"redirect-gateway def1 ipv6\nroute 10.0.0.0 255.0.0.0\nblock-ipv6\ndhcp-option DNS 10.8.0.1\nblock-outside-dns",
		"dev tun0\ndev-type tun\npull\ntls-client\nsetenv opt foo\nsndbuf 0\nup /etc/up",
		// what goes into "tls"
		"remote-cert-tls server", "remote-cert-tls client",
		"ns-cert-type server",
		"remote-cert-eku serverAuth", "remote-cert-eku clientAuth",
		"remote-cert-eku 1.3.6.1.5.5.7.3.1\nremote-cert-ku a0 88",
		"remote-cert-tls server\nremote-cert-eku \"TLS Web Server Authentication\"",
		"verify-x509-name vpn.example.com name",
		"verify-x509-name vpn- name-prefix",
		"verify-x509-name 'C=US, CN=vpn'",
		"tls-version-min 1.3\ntls-version-max 1.3",
		"tls-cert-profile preferred",
		"tls-cipher TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256:AES256-SHA",
		"tls-groups secp521r1",
		"tls-cipher TLS-DHE-RSA-WITH-AES-256-GCM-SHA384\ntls-groups ffdhe2048\ntls-version-min 1.4",
		"peer-fingerprint " + fp,
		"<peer-fingerprint>\n" + fp + "\n" + strings.Repeat("01:", 31) + "ef\n</peer-fingerprint>",
		"<tls-auth>\n" + ovpnTestTA + "</tls-auth>\nkey-direction 1",
		"key-direction 0\n<tls-auth>\n" + ovpnTestTA + "</tls-auth>",
		"tls-auth [inline] 1\n<tls-auth>\n" + ovpnTestTA + "</tls-auth>",
		"<tls-auth>\n" + ovpnTestTA + "</tls-auth>",
		"key-direction 1\n<tls-crypt>\n" + ovpnTestTA + "</tls-crypt>",
		ovpnBlock("tls-crypt", ovpnPKI.ta[1:len(ovpnPKI.ta)-1]), // a key without its frame
		ovpnBlock("tls-crypt-v2", ovpnPKI.v2),
		ovpnTestCert + ovpnTestKey,
		ovpnTestCert + ovpnTestKey + ovpnBlock("extra-certs", ovpnPKI.ca),
		ovpnTestCert + ovpnTestKey + ovpnBlock("extra-certs", ovpnPKI.ca, ovpnPKI.cert),
		ovpnTestCert + ovpnTestKey + "tls-cert-profile suiteb",
		// the login
		"auth-user-pass", "auth-user-pass login.txt",
		"<auth-user-pass>\nalice\np4ss word \n</auth-user-pass>",
		"auth-user-pass\n<auth-user-pass>\r\nalice\r\nsecret\r\n</auth-user-pass>",
		"<auth-user-pass>\nalice\n</auth-user-pass>",
		"<auth-user-pass>\n</auth-user-pass>",
		"<auth-user-pass>\nuser@example.com\n #p\"a's\\s; \n</auth-user-pass>",
	} {
		out[lines] = ovpnMinimal + lines + "\n"
	}
	// as Windows editors save them
	out["bom and crlf"] = "\uFEFF" + strings.ReplaceAll(out["full"], "\n", "\r\n")
	return out
}

// ovpnOptionsOf is an outbound as it is stored and read again, without its
// tag.
func ovpnOptionsOf(ob map[string]any) map[string]any {
	ob = cloneOutbound(ob)
	delete(ob, "tag")
	return ob
}

// A profile that was read, written by ExportOVPN and read again gives the
// same node; nothing of it is lost on the way.
func TestExportOVPNRoundTrip(t *testing.T) {
	profiles := ovpnFileProfiles()
	if len(profiles) < 100 {
		t.Fatalf("only %d profiles", len(profiles))
	}
	for name, profile := range profiles {
		t.Run(name, func(t *testing.T) {
			first := ovpnParse(t, profile)
			text, lost, err := ExportOVPN(first.Node.Outbound)
			if err != nil {
				t.Fatalf("ExportOVPN: %v", err)
			}
			if len(lost) != 0 {
				t.Errorf("lost %q", lost)
			}
			if strings.Contains(text, "\r") || !strings.HasSuffix(text, "\n") || strings.Contains(text, "\n\n") {
				t.Errorf("lines of the profile: %q", text)
			}
			second := ovpnParse(t, text)
			if want, got := ovpnOptionsOf(first.Node.Outbound), ovpnOptionsOf(second.Node.Outbound); !reflect.DeepEqual(got, want) {
				t.Errorf("read again as %v\nwant %v\nprofile:\n%s", got, want, text)
			}
			// ExportOVPN writes nothing the parser has no use for
			if len(second.Ignored) != 0 || len(second.Files) != 0 {
				t.Errorf("ignored %q, files %q in\n%s", second.Ignored, second.Files, text)
			}
			// the node as it is stored (numbers as float64) is written the same
			stored, lost, err := ExportOVPN(cloneOutbound(first.Node.Outbound))
			if err != nil || len(lost) != 0 || stored != text {
				t.Errorf("from the stored form: %v, lost %q\n%s\nwant\n%s", err, lost, stored, text)
			}
		})
	}
}

// The profile itself: what is written, and in which order.
func TestExportOVPNText(t *testing.T) {
	ta := ovpnTestTA
	for name, c := range map[string]struct{ profile, want string }{
		"minimal": {ovpnMinimal,
			"client\ndev tun\nnobind\nremote vpn.example.com 1194 udp\n" + ovpnTestCA},
		"tls": {"client\nproto tcp\nremote a.example 443\nremote b.example 1194 udp\nremote-random\n" +
			"cipher AES-256-CBC\nauth SHA512\ncomp-lzo\nremote-cert-tls server\nverify-x509-name \"C=US, CN=vpn server\"\n" +
			"key-direction 1\nkeepalive 10 60\nreneg-sec 0\nmssfix 1300 mtu\npull-filter ignore \"dhcp-option DNS\"\n" +
			ovpnTestCA + ovpnTestCert + ovpnBlock("extra-certs", ovpnPKI.ca) + ovpnTestKey +
			"<tls-auth>\n" + ta + "</tls-auth>\n<auth-user-pass>\nalice\np4ss word \n</auth-user-pass>\n",
			"client\ndev tun\nnobind\nproto tcp-client\nremote a.example 443 tcp-client\nremote b.example 1194 udp\nremote-random\n" +
				"data-ciphers AES-256-GCM:AES-128-GCM:CHACHA20-POLY1305:AES-256-CBC\ndata-ciphers-fallback AES-256-CBC\ncipher AES-256-CBC\n" +
				"remote-cert-tls server\nverify-x509-name \"C=US, CN=vpn server\" subject\nkey-direction 1\n" +
				"reneg-sec 0\npull-filter ignore \"dhcp-option DNS\"\n" +
				"auth SHA512\ncomp-lzo\nping 10\nping-restart 60\nmssfix 1300 mtu\n" +
				ovpnTestCA + ovpnTestCert + ovpnBlock("extra-certs", ovpnPKI.ca) + ovpnTestKey +
				"<tls-auth>\n" + ta + "</tls-auth>\n<auth-user-pass>\nalice\np4ss word \n</auth-user-pass>\n"},
		// no "client" next to a static key, and the transport says which end this is
		"static key": {"proto tcp\nremote 192.0.2.1 1194\nifconfig 10.8.0.2 10.8.0.1\nifconfig-ipv6 fd00::2/64 fd00::1\n" +
			"auth SHA256\nsecret [inline] 1\nping 10\n<secret>\n" + ta + "</secret>\n",
			"dev tun\nnobind\nremote 192.0.2.1 1194 tcp-client\nkey-direction 1\nifconfig 10.8.0.2 10.8.0.1\nifconfig-ipv6 fd00::2/64 fd00::1\n" +
				"cipher BF-CBC\nauth SHA256\nping 10\n<secret>\n" + ta + "</secret>\n"},
		// the fallback is not written as "cipher" where that would add it to those offered
		"fallback not offered": {ovpnMinimal + "data-ciphers AES-256-GCM\ndata-ciphers-fallback AES-256-CBC\n",
			"client\ndev tun\nnobind\nremote vpn.example.com 1194 udp\ndata-ciphers AES-256-GCM\ndata-ciphers-fallback AES-256-CBC\n" + ovpnTestCA},
	} {
		text, lost, err := ExportOVPN(ovpnParse(t, c.profile).Node.Outbound)
		if err != nil || len(lost) != 0 || text != c.want {
			t.Errorf("%s: %v, lost %q\n%s\nwant\n%s", name, err, lost, text, c.want)
		}
	}
}

func TestExportOVPNErrors(t *testing.T) {
	for name, c := range map[string]struct {
		ob   map[string]any
		want string
	}{
		"another type": {map[string]any{"type": "wireguard", "server": "a.example", "server_port": 51820}, "不是 OpenVPN 节点"},
		"no type":      {map[string]any{"server": "a.example"}, "不是 OpenVPN 节点"},
		"nothing":      {nil, "不是 OpenVPN 节点"},
		"no server":    {map[string]any{"type": "openvpn-client", "tls": map[string]any{"certificate": ovpnPKI.ca}}, "缺少服务器地址"},
		"no server in the list": {map[string]any{"type": "openvpn-client", "servers": []any{map[string]any{"server_port": 443}},
			"tls": map[string]any{"certificate": ovpnPKI.ca}}, "缺少服务器地址"},
		// keys the profile named a file for: the node never had them
		"ca in a file":     {ovpnParse(t, "client\nremote vpn.example.com 1194\nca ca.crt\ncert client.crt\nkey client.key\ntls-auth ta.key 1\n").Node.Outbound, "OpenVPN 配置缺少 ca"},
		"key in a file":    {ovpnParse(t, ovpnMinimal+ovpnTestCert+"key client.key\n").Node.Outbound, "OpenVPN 配置缺少 key"},
		"cert in a file":   {ovpnParse(t, ovpnMinimal+ovpnTestKey+"cert client.crt\n").Node.Outbound, "OpenVPN 配置缺少 cert"},
		"secret in a file": {ovpnParse(t, "remote 192.0.2.1\nifconfig 10.8.0.2 10.8.0.1\nsecret static.key 1\n").Node.Outbound, "OpenVPN 配置缺少 secret"},
		"static key, no addresses": {map[string]any{"type": "openvpn-client", "mode": "static_key", "server": "192.0.2.1",
			"static_key": ovpnPKI.ta, "address": []any{"10.8.0.2/32"}}, "OpenVPN 配置缺少 ifconfig"},
	} {
		text, lost, err := ExportOVPN(c.ob)
		if err == nil || err.Error() != c.want || text != "" || lost != nil {
			t.Errorf("%s: %v, want %q (text %q, lost %q)", name, err, c.want, text, lost)
		}
	}
}

// What NextBox adds to a node is no part of a profile and not missed; what
// the core has an option for and a profile has no word for is named.
func TestExportOVPNLost(t *testing.T) {
	node := func() map[string]any {
		return ovpnParse(t, ovpnMinimal+"<tls-crypt>\n"+ovpnTestTA+"</tls-crypt>\n<auth-user-pass>\nalice\nsecret\n</auth-user-pass>\n").Node.Outbound
	}
	plain, _, err := ExportOVPN(node())
	if err != nil {
		t.Fatal(err)
	}
	asked := strings.Replace(plain, "<auth-user-pass>\nalice\nsecret\n</auth-user-pass>\n", "", 1)
	asked = strings.Replace(asked, "<ca>", "auth-user-pass\n<ca>", 1)
	nameOnly := strings.Replace(plain, "alice\nsecret\n", "alice\n", 1)
	if asked == plain || nameOnly == plain {
		t.Fatalf("the login is not where it was expected:\n%s", plain)
	}

	for name, c := range map[string]struct {
		change func(ob, tls map[string]any)
		lost   []string
		want   string
	}{
		"nothing": {func(ob, tls map[string]any) {}, nil, plain},
		"NextBox's own": {func(ob, tls map[string]any) {
			ob["tag"], ob["on_demand"], ob["detour"] = "Office VPN", true, "proxy-1"
			ob["tcp_keep_alive"], ob["tcp_keep_alive_interval"], ob["disable_tcp_keep_alive"] = "15s", "30s", false
			ob["domain_resolver"], ob["bind_interface"], ob["udp_timeout"] = "dns-direct", "Ethernet0", "5m"
			ob[ViaKey] = map[string]any{"type": "socks", "server": "127.0.0.1", "server_port": 1080}
		}, nil, plain},
		"fields that say nothing": {func(ob, tls map[string]any) {
			ob["route_no_pull"], ob["mss_fix"], ob["auth"], ob["pull_filters"], ob["routes"] = false, 0, "", []any{}, nil
			tls["crl_path"], tls["remote_certificate_ku"] = "", []string{}
		}, nil, plain},
		"an unknown field": {func(ob, tls map[string]any) { ob["something_new"] = "x" }, []string{"something_new"}, plain},
		"no word in a profile, sorted": {func(ob, tls map[string]any) {
			ob["static_challenge"], ob["routes"], ob["redirect_gateway"] = "Enter the code", []any{"10.0.0.0/8"}, true
			tls["crl_path"] = "crl.pem"
			obj(tls, "control_wrap")["key_path"] = "tc.key"
			obj(tls, "control_wrap")["direction"] = "client" // tls-auth's only
		}, []string{"redirect_gateway", "routes", "static_challenge", "tls.control_wrap.direction", "tls.control_wrap.key_path", "tls.crl_path"}, plain},
		"what only a static key has": {func(ob, tls map[string]any) {
			ob["cipher"], ob["key_direction"], ob["address"], ob["peer_address"] = "AES-256-CBC", "client", []any{"10.8.0.2/32"}, "10.8.0.1"
		}, []string{"address", "cipher", "key_direction", "peer_address"}, plain},
		"values of another kind": {func(ob, tls map[string]any) {
			ob["ping_interval"], ob["mss_fix"], ob["compression"], ob["mss_fix_mode"] = "soon", "big", "zstd", "mtu"
			tls["version_min"], tls["server_name_type"], tls["peer_fingerprint"] = 1.2, "name", []any{"abcd"}
		}, []string{"compression", "mss_fix", "mss_fix_mode", "ping_interval", "tls.peer_fingerprint", "tls.server_name_type", "tls.version_min"}, plain},
		"a line break in a value": {func(ob, tls map[string]any) { ob["auth"] = "SHA256\nroute 10.0.0.0" }, []string{"auth"}, plain},

		// the login: two lines of a block, or asked for
		"username only":         {func(ob, tls map[string]any) { delete(ob, "password") }, nil, nameOnly},
		"password only":         {func(ob, tls map[string]any) { delete(ob, "username") }, []string{"password"}, asked},
		"password of spaces":    {func(ob, tls map[string]any) { ob["password"] = "  " }, []string{"password"}, nameOnly},
		"password of two lines": {func(ob, tls map[string]any) { ob["password"] = "a\nb" }, []string{"password"}, nameOnly},
		"username of two lines": {func(ob, tls map[string]any) { ob["username"] = "a\nb" }, []string{"password", "username"}, asked},
	} {
		ob := node()
		c.change(ob, obj(ob, "tls"))
		for _, form := range []map[string]any{ob, cloneOutbound(ob)} {
			text, lost, err := ExportOVPN(form)
			if err != nil || !slices.Equal(lost, c.lost) || text != c.want {
				t.Errorf("%s: %v, lost %q, want %q\n%s\nwant\n%s", name, err, lost, c.lost, text, c.want)
			}
		}
	}

	// with a static key the core takes no login and nothing of TLS
	ob := ovpnParse(t, "remote 192.0.2.1\nifconfig 10.8.0.2 10.8.0.1\n<secret>\n"+ovpnTestTA+"</secret>\n").Node.Outbound
	ob["username"], ob["route_no_pull"], ob["data_ciphers"] = "alice", true, []any{"AES-256-GCM"}
	ob["address"] = []any{"10.8.0.2/32", "10.9.0.2/24"}
	_, lost, err := ExportOVPN(ob)
	if want := []string{"address", "data_ciphers", "route_no_pull", "username"}; err != nil || !slices.Equal(lost, want) {
		t.Errorf("static key: %v, lost %q, want %q", err, lost, want)
	}
}

// A node whose values are Go's own (a fresh one, or one made by hand) is
// written as the stored one, and the core's defaults as a profile says them.
func TestExportOVPNForms(t *testing.T) {
	fp := strings.Repeat("ab", 32)
	ob := map[string]any{
		"type": "openvpn-client", "network": "tcp", "remote_random": true,
		"servers": []map[string]any{
			{"server": "a.example", "server_port": 443},
			{"server": "2001:db8::1", "network": "udp6"},
		},
		"data_ciphers": []string{"AES-256-GCM", "AES-128-GCM"}, "data_ciphers_fallback": "AES-128-GCM",
		"mss_fix": int64(1300), "mtu": 1400, "ping_interval": "1m30s", "renegotiate_bytes": float64(1 << 40),
		"compression_lzo": "none",
		"pull_filters":    []map[string]any{{"action": "ignore", "text": "route "}},
		"tls": map[string]any{
			// one text of several lines, as sing-box also takes them
			"certificate":      strings.Join(ovpnPKI.ca, "\r\n") + "\n",
			"peer_fingerprint": []string{fp},
			"server_name":      "vpn.example.com",
			"control_wrap":     map[string]any{"type": "tls_auth", "key": ovpnPKI.ta, "direction": "server"},
		},
	}
	want := "client\ndev tun\nnobind\nproto tcp-client\nremote a.example 443 tcp-client\nremote 2001:db8::1 1194 udp6\nremote-random\n" +
		"data-ciphers AES-256-GCM:AES-128-GCM\ndata-ciphers-fallback AES-128-GCM\ncipher AES-128-GCM\n" +
		// the core's own, which OpenVPN has to be told
		"remote-cert-tls server\nverify-x509-name vpn.example.com name\n" +
		"peer-fingerprint " + strings.TrimSuffix(strings.Repeat("ab:", 32), ":") + "\nkey-direction 0\n" +
		"reneg-bytes 1099511627776\npull-filter ignore \"route \"\nping 90\ntun-mtu 1400\nmssfix 1300\n" +
		ovpnTestCA + "<tls-auth>\n" + ovpnTestTA + "</tls-auth>\n"
	for _, form := range []map[string]any{ob, cloneOutbound(ob)} {
		text, lost, err := ExportOVPN(form)
		if err != nil || len(lost) != 0 || text != want {
			t.Fatalf("%v, lost %q\n%s\nwant\n%s", err, lost, text, want)
		}
	}
	// and it is a profile: read, it is the node, with the defaults spelled out
	o := ovpnParse(t, want)
	ovpnSame(t, o.Node.Outbound, `{
		"type": "openvpn-client", "network": "tcp", "remote_random": true,
		"servers": [{"server": "a.example", "server_port": 443}, {"server": "2001:db8::1", "server_port": 1194, "network": "udp6"}],
		"data_ciphers": ["AES-256-GCM", "AES-128-GCM"], "data_ciphers_fallback": "AES-128-GCM",
		"mss_fix": 1300, "mtu": 1400, "ping_interval": "90s", "renegotiate_bytes": 1099511627776,
		"pull_filters": [{"action": "ignore", "text": "route "}],
		"tls": {
			"certificate": `+ovpnJ(ovpnPKI.ca)+`, "peer_fingerprint": ["`+fp+`"],
			"remote_certificate_tls": "server", "server_name": "vpn.example.com", "server_name_type": "name",
			"control_wrap": {"type": "tls_auth", "key": `+ovpnJ(ovpnPKI.ta)+`, "direction": "server"}
		}
	}`)
	if len(o.Ignored) != 0 || len(o.Files) != 0 || o.NeedsLogin {
		t.Errorf("ignored %q, files %q, needs login %v", o.Ignored, o.Files, o.NeedsLogin)
	}
}

// Whether a profile asks for a login is not kept in the node: only a login
// that was filled in comes back.
func TestExportOVPNLoginAsked(t *testing.T) {
	first := ovpnParse(t, ovpnMinimal+"auth-user-pass\n")
	text, lost, err := ExportOVPN(first.Node.Outbound)
	if err != nil || len(lost) != 0 || strings.Contains(text, "auth-user-pass") {
		t.Fatalf("%v, lost %q\n%s", err, lost, text)
	}
	if !first.NeedsLogin || ovpnParse(t, text).NeedsLogin {
		t.Error("the login is asked for by a node that holds nothing about it")
	}
	first.Node.Outbound["username"], first.Node.Outbound["password"] = "alice", "secret"
	text, _, _ = ExportOVPN(first.Node.Outbound)
	if ob := ovpnParse(t, text).Node.Outbound; ob["username"] != "alice" || ob["password"] != "secret" {
		t.Errorf("login read back as %v / %v\n%s", ob["username"], ob["password"], text)
	}
}
