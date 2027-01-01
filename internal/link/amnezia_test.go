package link

import (
	"strings"
	"testing"
)

func awg(pairs ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return func(k string) string { return m[k] }
}

// AmneziaWG's settings become the endpoint's `amnezia` object; what changes
// nothing is left out, and what the core would refuse is refused here.
func TestAmneziaOptions(t *testing.T) {
	got, err := amneziaOptions(awg("jc", "4", "jmin", "40", "jmax", "70", "s1", "15", "s2", "68", "s3", "0",
		"h1", "1020325451", "h2", " 300 - 400 ", "h3", "3", "h4", "0", "i1", "<b 0xc0ffee><r 16><t>", "i2", "", "j1", "x", "itime", "5"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"h1":"1020325451","h2":"300-400","i1":"\u003cb 0xc0ffee\u003e\u003cr 16\u003e\u003ct\u003e","jc":4,"jmax":70,"jmin":40,"s1":15,"s2":68}`; mustJSON(got) != want {
		t.Errorf("got  %s\nwant %s", mustJSON(got), want)
	}
	// plain WireGuard, said the long way
	for _, plain := range [][]string{nil, {"jc", "0", "h1", "1", "h2", "2", "h3", "3", "h4", "4", "s1", "0"}, {"jc", "5"}, {"jmin", "9", "jmax", "3"}} {
		if got, err := amneziaOptions(awg(plain...)); err != nil || got != nil {
			t.Errorf("%v: %v %v", plain, got, err)
		}
	}
	// the junk is cut down to what the core sends
	got, _ = amneziaOptions(awg("jc", "500", "jmin", "2000", "jmax", "9000"))
	if mustJSON(got) != `{"jc":128,"jmax":1280,"jmin":1280}` {
		t.Errorf("junk: %s", mustJSON(got))
	}
	for name, bad := range map[string][]string{
		"jmin above jmax":   {"jc", "1", "jmin", "9", "jmax", "8"},
		"negative":          {"jc", "-1"},
		"padding too long":  {"s1", "5000"},
		"not a number":      {"s4", "x"},
		"header text":       {"h1", "abc"},
		"header too large":  {"h1", "4294967296"},
		"range backwards":   {"h2", "9-5"},
		"overlap":           {"h1", "5-10", "h2", "10-20"},
		"same as another":   {"h1", "2"},
		"unknown tag":       {"i1", "<x 1>"},
		"tag not closed":    {"i3", "<b 0x00"},
		"negative length":   {"i1", "<r -1>"},
		"packet too long":   {"i5", "<r 4000>"},
		"sum too long":      {"i5", "<r 700><r 700>"},
		"sum past the end":  {"i2", "<r 1><r 9223372036854775807>"},
		"header protection": {"headerprotectionkey", "abcd"},
		"content padding":   {"contentpaddingaddition", "70000"},
	} {
		if got, err := amneziaOptions(awg(bad...)); err == nil {
			t.Errorf("%s: accepted as %v", name, got)
		}
	}
	// signature packets are read as loosely as AmneziaWG reads them, and one
	// that makes no bytes is no packet
	got, err = amneziaOptions(awg("i1", " x <b 0x01 02> y <d><dz 3><r 0>", "i2", "<r 0><ds>", "i3", "no tag"))
	if err != nil || mustJSON(got) != `{"i1":"x \u003cb 0x01 02\u003e y \u003cd\u003e\u003cdz 3\u003e\u003cr 0\u003e"}` {
		t.Errorf("loose signature packets: %s %v", mustJSON(got), err)
	}
	// (an option of AmneziaWG 3 that is switched off asks for nothing)
	if _, err := amneziaOptions(awg("randomtrailers", "false", "headerprotectionkey", "")); err != nil {
		t.Error(err)
	}
}

const awgConf = "\uFEFF# made by AmneziaVPN\n[Interface]\n" +
	"PrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=   # mine\nAddress = 10.8.1.2/32, fd00::2\nDNS = 1.1.1.1\nMTU = 1376\n" +
	"Jc = 4\nJmin = 10\nJmax = 50\nS1 = 39\nS2 = 96\nS3 = 0\nS4 = 0\nH1 = 1322135693\nH2 = 1791025011\nH3 = 373265610\nH4 = 2146943811\n" +
	"I1 = <b 0x0d0a><r 10>\n\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nPresharedKey = jNPJVoKHxNhqyc1lPDVzUvU2uMdPFd7KuSf70d8MZ20=\nAllowedIPs = 0.0.0.0/0, ::/0\n" +
	"Endpoint = awg.example.com:51820\nPersistentKeepalive = 25\n"

// A configuration file of AmneziaWG (the format of wg-quick) is one node.
func TestParseWGConf(t *testing.T) {
	if !LooksLikeWGConf(awgConf) || LooksLikeWGConf("client\nremote a 1\n") || LooksLikeWGConf(`{"type":"wireguard"}`) {
		t.Fatal("what a configuration file looks like")
	}
	// a share link pasted with a file is a list of lines: the link is not lost
	if mixed := "vless://x@h.example:443#n\n" + awgConf; LooksLikeWGConf(mixed) {
		t.Error("a link in front of a file")
	}
	// a comment after a signature packet, as after any value
	if n, err := ParseWGConf(strings.Replace(awgConf, "I1 = <b 0x0d0a><r 10>", "I1 = <b 0x0d0a><r 10> # looks like a request", 1)); err != nil || mustJSON(n.Outbound["amnezia"].(map[string]any)["i1"]) != `"\u003cb 0x0d0a\u003e\u003cr 10\u003e"` {
		t.Errorf("a comment after a signature packet: %v", err)
	}
	nodes, skipped, err := ParseContent(awgConf)
	if err != nil || len(nodes) != 1 || len(skipped) != 0 {
		t.Fatalf("%v %v %v", nodes, skipped, err)
	}
	n := nodes[0]
	want := `{"address":["10.8.1.2/32","fd00::2/128"],"amnezia":{"h1":"1322135693","h2":"1791025011","h3":"373265610","h4":"2146943811","i1":"\u003cb 0x0d0a\u003e\u003cr 10\u003e","jc":4,"jmax":50,"jmin":10,"s1":39,"s2":96},` +
		`"mtu":1376,"peers":[{"address":"awg.example.com","allowed_ips":["0.0.0.0/0","::/0"],"persistent_keepalive_interval":25,"port":51820,"pre_shared_key":"jNPJVoKHxNhqyc1lPDVzUvU2uMdPFd7KuSf70d8MZ20=","public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="}],"private_key":"eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=","type":"wireguard"}`
	if n.Name != "AmneziaWG awg.example.com" || mustJSON(n.Outbound) != want {
		t.Errorf("%q\ngot  %s\nwant %s", n.Name, mustJSON(n.Outbound), want)
	}
	if !IsAmnezia(n.Outbound) {
		t.Error("it is an AmneziaWG node")
	}
	// plain WireGuard, an IPv6 server, two peers that share the addresses out
	plain, err := ParseWGConf("[Interface] # mine\rprivatekey=eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\raddress=10.0.0.2\r[Peer]\rpublickey=bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\rendpoint=[2001:db8::1]:443\rallowedips=10.0.0.0/8\r[peer]\rPublicKey=jNPJVoKHxNhqyc1lPDVzUvU2uMdPFd7KuSf70d8MZ20=\rEndpoint=h.example:1\rAllowedIPs=0.0.0.0/0\rAllowedIPs=::/0\r[Peer]\rPublicKey=jNPJVoKHxNhqyc1lPDVzUvU2uMdPFd7KuSf70d8MZ20=\rAllowedIPs=10.9.0.0/24\r")
	if err != nil {
		t.Fatal(err)
	}
	if got := mustJSON(plain.Outbound["peers"]); plain.Name != "WireGuard 2001:db8::1" || IsAmnezia(plain.Outbound) ||
		got != `[{"address":"2001:db8::1","allowed_ips":["10.0.0.0/8"],"port":443,"public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="},{"address":"h.example","allowed_ips":["0.0.0.0/0","::/0"],"port":1,"public_key":"jNPJVoKHxNhqyc1lPDVzUvU2uMdPFd7KuSf70d8MZ20="}]` {
		t.Errorf("%q %s", plain.Name, got)
	}
	for name, text := range map[string]string{
		"no key":                     "[Interface]\nPrivateKey =\nAddress = 10.0.0.2\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\n",
		"no address":                 "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\n",
		"no peer":                    "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\n",
		"no endpoint":                "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\n",
		"no public key":              "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\n[Peer]\nEndpoint = h:1\n",
		"bad settings":               "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\nH1 = 2\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\n",
		"header key without padding": "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\nS1 = 16\nS2 = 16\nS3 = 16\nS4 = 8\nHeaderProtectionKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\n",
		"bad header key":             "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\nS1 = 16\nS2 = 16\nS3 = 16\nS4 = 16\nHeaderProtectionKey = short\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\n",
		"relay path without a key":   "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\nrelay_path = 0a0b\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\n",
		// what the core would turn the whole configuration down for
		"key not filled in":       "[Interface]\nPrivateKey = <paste your key>\nAddress = 10.0.0.2\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\n",
		"short public key":        "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\n[Peer]\nPublicKey = bm9wZQ==\nEndpoint = h:1\n",
		"bad shared key":          "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nPresharedKey = nope\nEndpoint = h:1\n",
		"bad address":             "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2/40\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\n",
		"bad allowed ips":         "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\nAllowedIPs = x\n[Peer]\nPublicKey = jNPJVoKHxNhqyc1lPDVzUvU2uMdPFd7KuSf70d8MZ20=\nEndpoint = i:1\nAllowedIPs = 10.0.0.0/8\n",
		"some share, some do not": "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.0.0.2\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = h:1\nAllowedIPs = 10.0.0.0/8\n[Peer]\nPublicKey = jNPJVoKHxNhqyc1lPDVzUvU2uMdPFd7KuSf70d8MZ20=\nEndpoint = i:1\n",
	} {
		if n, err := ParseWGConf(text); err == nil {
			t.Errorf("%s: accepted as %v", name, n.Outbound)
		}
	}
}

// What a pasted or edited sing-box endpoint says is checked the same way, and
// the config never carries settings the core would refuse.
func TestAmneziaChecked(t *testing.T) {
	endpoint := func(amnezia string) string {
		return `{"type":"wireguard","tag":"awg","address":["10.0.0.2/32"],"private_key":"eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=","listen_port":5000,` +
			`"peers":[{"address":"h.example","port":1,"public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=","reserved":[1,2,3]}],"amnezia":` + amnezia + `}`
	}
	nodes, _, err := ParseContent(endpoint(`{"Jc":3,"jmin":5,"jmax":9,"H4":77,"s2":0}`))
	if err != nil {
		t.Fatal(err)
	}
	// junk alone goes with the reserved bytes, the port to listen on never
	junk, _, err := ParseContent(endpoint(`{"jc":3,"jmin":5,"jmax":9}`))
	if err != nil || len(junk) != 1 {
		t.Fatalf("%v %v", junk, err)
	}
	if core := AmneziaForCore(junk[0].Outbound); core["listen_port"] != nil || !strings.Contains(mustJSON(core["peers"]), "reserved") {
		t.Errorf("junk alone, for the core: %s", mustJSON(core))
	}
	if err != nil || len(nodes) != 1 {
		t.Fatalf("%v %v", nodes, err)
	}
	if got := mustJSON(nodes[0].Outbound["amnezia"]); got != `{"h4":"77","jc":3,"jmax":9,"jmin":5}` {
		t.Errorf("put into the core's form: %s", got)
	}
	core := AmneziaForCore(nodes[0].Outbound)
	if _, has := core["listen_port"]; has || strings.Contains(mustJSON(core["peers"]), "reserved") {
		t.Errorf("for the core: %s", mustJSON(core))
	}
	if _, has := nodes[0].Outbound["listen_port"]; !has || !strings.Contains(mustJSON(nodes[0].Outbound["peers"]), "reserved") {
		t.Error("the node as it is kept was changed")
	}
	if _, _, err := ParseContent(endpoint(`{"h1":"5-10","h2":"7"}`)); err == nil || !strings.Contains(err.Error(), "不能重叠") {
		t.Errorf("overlapping numbers: %v", err)
	}
	// one that got into the store anyway goes out as plain WireGuard
	bad := map[string]any{"type": "wireguard", "listen_port": 5000, "amnezia": map[string]any{"h1": "x"}}
	if core := AmneziaForCore(bad); mustJSON(core) != `{"listen_port":5000,"type":"wireguard"}` {
		t.Errorf("refused settings reach the core: %s", mustJSON(core))
	}
	node := func(amnezia map[string]any) map[string]any {
		return map[string]any{"type": "wireguard", "address": []any{"10.0.0.2/32"}, "private_key": "eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=", "amnezia": amnezia,
			"peers": []any{map[string]any{"address": "h.example", "port": 1, "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", "allowed_ips": []any{}}}}
	}
	if err := CheckWireGuard(node(map[string]any{"h1": "x"})); err == nil {
		t.Error("the editor takes what the core refuses")
	}
	same := node(map[string]any{"h1": 1})
	if err := CheckWireGuard(same); err != nil || same["amnezia"] != nil || strings.Contains(mustJSON(same), "allowed_ips") {
		t.Errorf("settings that change nothing, and an empty list the core takes for a mistake, stay: %s %v", mustJSON(same), err)
	}
	if err := CheckWireGuard(map[string]any{"type": "vless", "private_key": 5}); err != nil {
		t.Errorf("a node of another kind: %v", err)
	}
}

// AmneziaWG 3: the key that encrypts the headers, random trailers and the
// padding inside the packets, written under [Device] as its own tools do.
func TestAmneziaWG3Conf(t *testing.T) {
	n, err := ParseWGConf("[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.8.1.2/32\nJc = 4\nJmin = 40\nJmax = 70\nS1 = 16\nS2 = 20\nS3 = 24\nS4 = 12\nH1 = 100-200\n" +
		"[Device]\nHeaderProtectionKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nRandomTrailers = true\nContentPaddingAddition = 0 - 64\nDisableCookies = true\nRekeyAfterTime = 90\n" +
		"[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = awg.example.com:51820\nAllowedIPs = 0.0.0.0/0\n")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := n.Outbound["amnezia"].(map[string]any)
	if a["header_protection_key"] != "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=" || a["random_trailers"] != true || a["content_padding_addition"] != "0-64" || a["s4"] != 12 || a["h1"] != "100-200" {
		t.Errorf("amnezia: %v", a)
	}
	for _, key := range []string{"disablecookies", "rekeyaftertime", "DisableCookies"} {
		if _, has := a[key]; has {
			t.Errorf("%s was kept: the core has no such setting", key)
		}
	}
	if !amneziaChangesMessages(a) {
		t.Error("settings that change every message were taken for junk alone")
	}
	// an all-zero key is no key, and asks for no padding
	plain, err := amneziaOf(map[string]any{"HeaderProtectionKey": "0000000000000000000000000000000000000000000000000000000000000000", "RandomTrailers": false, "ContentPaddingAddition": 0})
	if err != nil || plain != nil {
		t.Errorf("nothing asked for: %v, %v", plain, err)
	}
	relay, err := amneziaOf(map[string]any{"relay_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", "relay_path": "0a0b0c"})
	if err != nil || relay["relay_path"] != "0a0b0c" {
		t.Errorf("relay: %v, %v", relay, err)
	}
}
