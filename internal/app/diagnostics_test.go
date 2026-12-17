package app

import (
	"archive/zip"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"nextbox/internal/store"
)

// A report built from data full of made-up secrets holds none of them, in
// any of its files.
func TestDiagnosticsHoldNothingPrivate(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config"))
	if err != nil {
		t.Fatal(err)
	}
	secrets := []string{
		"SUBTOKEN-7f3a91", "provider-zeta.example", "edge9.hidden-node.example", "PASSWORD-hunter2-long", "0a1b2c3d-1111-2222-3333-444455556666",
		"sni.front-site.example", "PBK-ZZZZZZZZZZZZZZZZZZZZ", "/secret-ws-path", "机场Zeta 东京专线 07", "Zeta订阅", "198.51.100.23", "corp.private-intranet.example",
		"dns-account-9988", "关键词Zeta",
	}
	g, err := st.AddGroup(store.Group{Name: "Zeta订阅", URL: "https://provider-zeta.example/sub?token=SUBTOKEN-7f3a91"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.AddProfiles(g.ID, []store.Profile{{Name: "机场Zeta 东京专线 07", Type: "vless", CountryIP: "198.51.100.23", Outbound: map[string]any{
		"type": "vless", "server": "edge9.hidden-node.example", "server_port": float64(443), "uuid": "0a1b2c3d-1111-2222-3333-444455556666",
		"password": "PASSWORD-hunter2-long", "flow": "xtls-rprx-vision",
		"tls":       map[string]any{"enabled": true, "server_name": "sni.front-site.example", "reality": map[string]any{"public_key": "PBK-ZZZZZZZZZZZZZZZZZZZZ"}},
		"transport": map[string]any{"type": "ws", "path": "/secret-ws-path"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SavePolicy(store.Policy{Name: "Zeta订阅", Match: store.PolicyKeyword, Keyword: "关键词Zeta", Mode: store.PolicySelect}); err != nil {
		t.Fatal(err)
	}
	s := st.Settings()
	s.Rules = append(s.Rules, store.Rule{Kind: "suffix", Values: []string{"corp.private-intranet.example"}, Target: store.TargetDirect})
	s.DNSOverrides = []store.DNSOverride{{Domains: []string{"corp.private-intranet.example"}, IPs: []string{"198.51.100.23"}}}
	s.RemoteDNS = "https://dns-account-9988.resolver.example/dns-query"
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}

	a := &App{ctx: context.Background(), baseDir: dir, store: st, logs: newLogBuffer(100)}
	for _, line := range []string{
		"12:00:01 [GUI] 正在连接: 机场Zeta 东京专线 07",
		"ERROR outbound/vless: dial edge9.hidden-node.example:443 (198.51.100.23): connection refused",
		"tls handshake sni.front-site.example key PBK-ZZZZZZZZZZZZZZZZZZZZ path /secret-ws-path",
		"下载订阅失败: Get \"https://provider-zeta.example/sub?token=SUBTOKEN-7f3a91\": timeout",
		"auth 0a1b2c3d-1111-2222-3333-444455556666 PASSWORD-hunter2-long",
		"dns: exchange corp.private-intranet.example via https://dns-account-9988.resolver.example/dns-query",
	} {
		a.logs.Append(line)
	}

	path, err := a.ExportDiagnostics("连不上 机场Zeta 东京专线 07，服务器是 edge9.hidden-node.example")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	seen := map[string]bool{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		seen[f.Name] = true
		for _, secret := range secrets {
			if strings.Contains(string(b), secret) {
				t.Errorf("%s holds %q", f.Name, secret)
			}
		}
	}
	for _, name := range []string{"info.txt", "settings.json", "nodes.json", "log.txt"} {
		if !seen[name] {
			t.Errorf("%s is missing from the report", name)
		}
	}
	// what helps is still there
	log := readZip(t, path, "log.txt")
	for _, kept := range []string{"connection refused", "outbound/vless", "timeout", ":443"} {
		if !strings.Contains(log, kept) {
			t.Errorf("log.txt lost %q:\n%s", kept, log)
		}
	}
	if nodes := readZip(t, path, "nodes.json"); !strings.Contains(nodes, `"type": "vless"`) || !strings.Contains(nodes, `"transport": "ws"`) {
		t.Errorf("nodes.json: %s", nodes)
	}
}

func readZip(t *testing.T, path, name string) string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == name {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			return string(b)
		}
	}
	return ""
}
