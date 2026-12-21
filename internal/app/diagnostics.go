package app

// 诊断包: a zip the user can look through and then send with a bug report.
// It says what NextBox was doing and how it is set up, without what
// identifies the user or their servers (internal/diag): no subscription
// links, no server addresses, passwords or keys, no node or group names.
// Nothing is ever sent by NextBox itself.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"nextbox/internal/config"
	"nextbox/internal/diag"
	"nextbox/internal/i18n"
	"nextbox/internal/sys"
)

func (a *App) diagnosticsDir() string { return filepath.Join(a.dataDir(), "diagnostics") }

// redactor knows everything private in the user's data.
func (a *App) redactor() *diag.Redactor {
	r := diag.New()
	for _, g := range a.store.Groups() {
		r.Add("subscription", g.URL)
		if !g.Default {
			r.Add("group", g.Name)
		}
		for host, addrs := range g.NodeHosts {
			r.Add("node", host)
			for _, addr := range addrs {
				r.Add("node", addr)
			}
		}
		for _, p := range a.store.Profiles(g.ID) {
			r.Add("name", p.Name)
			r.AddValues("node", p.Outbound)
			r.Add("node", p.CountryIP)
		}
	}
	for _, p := range a.store.Policies() {
		r.Add("group", p.Name)
		r.Add("name", p.Keyword)
	}
	// what the user wrote into the rules and the DNS settings names the
	// sites they care about and the servers they run: it shows in the log
	// whenever a rule matches or a lookup fails
	s := a.store.Settings()
	for _, rule := range s.Rules {
		if rule.Kind == "scene" || rule.Kind == "ads" || rule.Kind == "geosite" || rule.Kind == "geoip" || rule.Kind == "network" || rule.Kind == "port" {
			continue // names of NextBox's own, countries, protocols, ports
		}
		r.Add("rule", rule.Name)
		for _, v := range rule.Values {
			r.Add("rule", v)
		}
		for _, it := range rule.Items {
			if it.Kind == "geosite" || it.Kind == "geoip" || it.Kind == "network" || it.Kind == "port" {
				continue
			}
			for _, v := range it.Values {
				r.Add("rule", v)
			}
		}
	}
	for _, o := range s.DNSOverrides {
		for _, d := range o.Domains {
			r.Add("rule", d)
		}
		for _, ip := range o.IPs {
			r.Add("rule", ip)
		}
		addDNS(r, o.Server)
	}
	addDNS(r, s.RemoteDNS)
	addDNS(r, config.BackupRemoteDNS(s))
	addDNS(r, s.DirectDNS)
	return r
}

// DiagnosticsSummary is a few lines for pasting into a chat or an issue:
// versions, the system and how NextBox is set up. Nothing private.
func (a *App) DiagnosticsSummary() string {
	s := a.store.Settings()
	st := a.GetState()
	v := windows.RtlGetVersion()
	core := a.GetCoreInfo()
	svc := a.GetServiceInfo()
	mode := map[string]string{"system": "system proxy", "tun": "TUN", "": "port only"}[st.ProxyMode]
	if !st.Running {
		mode = "not connected"
	}
	service := "not installed"
	switch {
	case svc.Installed && svc.Problem != "":
		service = "installed, " + svc.Problem
	case svc.Installed:
		service = "installed " + svc.Version
	}
	lines := []string{
		"NextBox " + Version + " (" + goruntime.GOARCH + ")",
		fmt.Sprintf("Windows %d.%d build %d", v.MajorVersion, v.MinorVersion, v.BuildNumber),
		"sing-box " + orDash(core.Version) + " · " + orDash(core.Tags),
		"state: " + mode + " · route " + s.RouteMode + fmt.Sprintf(" · TUN setting %v (%s) · system proxy setting %v", s.TunEnabled, s.TunStack, s.SystemProxy),
		fmt.Sprintf("administrator: %v · service: %s", sys.IsElevated(), service),
		fmt.Sprintf("groups %d · rules %d · DNS overrides %d · encryption %q", len(st.Groups), len(s.Rules), len(s.DNSOverrides), st.Encryption),
	}
	return strings.Join(lines, "\n")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// ExportDiagnostics writes the report and returns its path. note is what
// the user says happened; it is redacted like everything else.
func (a *App) ExportDiagnostics(note string) (string, error) {
	return a.exportDiagnostics(note, nil)
}

// exportDiagnostics is ExportDiagnostics with more files to put in (already
// free of what is private).
func (a *App) exportDiagnostics(note string, extra map[string][]byte) (string, error) {
	r := a.redactor()
	files := map[string][]byte{}
	for name, b := range extra {
		files[name] = b
	}

	info := a.DiagnosticsSummary() + "\n\ncreated " + time.Now().Format(time.RFC3339) + "\n"
	if strings.TrimSpace(note) != "" {
		info += "\nwhat happened (as the user wrote it):\n" + r.Text(strings.TrimSpace(note)) + "\n"
	}
	files["info.txt"] = []byte(info)

	// the settings, without the parts that name places: rules and DNS
	// overrides are counted and described, not listed
	if b, err := json.Marshal(a.store.Settings()); err == nil {
		var m map[string]any
		json.Unmarshal(b, &m)
		files["settings.json"] = []byte(r.Text(string(mustIndent(describeSettings(m)))))
	}

	// the nodes: how each one is made, never where it is
	var nodes []map[string]any
	for _, g := range a.store.Groups() {
		for _, p := range a.store.Profiles(g.ID) {
			n := map[string]any{"type": p.Type, "latency": p.Latency, "country": p.Country, "chain": len(p.Chain)}
			if p.LatencyError != "" {
				n["latencyError"] = r.Text(p.LatencyError)
			}
			if tr, ok := p.Outbound["transport"].(map[string]any); ok {
				n["transport"] = tr["type"]
			}
			if tls, ok := p.Outbound["tls"].(map[string]any); ok {
				n["tls"] = tls["enabled"]
				_, n["reality"] = tls["reality"]
			}
			n["selected"] = p.ID == a.store.SelectedID()
			nodes = append(nodes, n)
		}
	}
	files["nodes.json"] = mustIndent(nodes)

	lines := a.logs.Snapshot().Lines
	if len(lines) > 2000 {
		lines = lines[len(lines)-2000:]
	}
	files["log.txt"] = []byte(r.Text(strings.Join(lines, "\n")) + "\n")

	if b, err := os.ReadFile(a.autoStartLogPath()); err == nil {
		files["autostart.json"] = []byte(r.Text(string(b)))
	}

	if err := os.MkdirAll(a.diagnosticsDir(), 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(a.diagnosticsDir(), "NextBox-diagnostics-"+time.Now().Format("20060102-150405")+".zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			return "", err
		}
		w.Write(files[name])
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		return "", err
	}
	a.log(i18n.T("已生成诊断包: ") + path)
	return path, nil
}

func mustIndent(v any) []byte {
	b, _ := json.MarshalIndent(v, "", "  ")
	return b
}

// describeSettings keeps the switches and choices of the settings and turns
// the lists that name places into counts.
func describeSettings(m map[string]any) map[string]any {
	if rules, ok := m["rules"].([]any); ok {
		out := make([]any, 0, len(rules))
		for _, x := range rules {
			r, _ := x.(map[string]any)
			values, _ := r["values"].([]any)
			items, _ := r["items"].([]any)
			d := map[string]any{"kind": r["kind"], "target": r["target"], "values": len(values), "items": len(items), "disabled": r["disabled"] == true}
			if r["kind"] == "scene" && len(values) == 1 {
				d["scene"] = values[0] // cn, ai, media, games: names of NextBox's own
			}
			out = append(out, d)
		}
		m["rules"] = out
	}
	if ov, ok := m["dnsOverrides"].([]any); ok {
		out := make([]any, 0, len(ov))
		for _, x := range ov {
			o, _ := x.(map[string]any)
			domains, _ := o["domains"].([]any)
			ips, _ := o["ips"].([]any)
			out = append(out, map[string]any{"domains": len(domains), "fixedAddresses": len(ips), "ownServer": o["server"] != nil && o["server"] != "", "viaProxy": o["viaProxy"] == true, "disabled": o["disabled"] == true})
		}
		m["dnsOverrides"] = out
	}
	for _, k := range []string{"directRules", "proxyRules", "blockRules", "fakeIpExclude", "tunExclude"} {
		if s, ok := m[k].(string); ok && s != "" {
			m[k] = fmt.Sprintf("(%d characters)", len(s))
		}
	}
	// a DNS server of the user's own may carry an account in its address
	for _, k := range []string{"remoteDns", "directDns"} {
		if s, ok := m[k].(string); ok {
			m[k] = dnsKind(s)
		}
	}
	delete(m, "recentColors")
	return m
}

// dnsKind says how a DNS server is reached, and which one when it is a
// well-known public address.
func dnsKind(s string) string {
	s = strings.TrimSpace(s)
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok {
		scheme, rest = "udp", s
	}
	host := rest
	if i := strings.IndexAny(host, "/?"); i >= 0 {
		host = host[:i]
	}
	switch host {
	case "1.1.1.1", "1.0.0.1", "8.8.8.8", "8.8.4.4", "223.5.5.5", "223.6.6.6", "119.29.29.29", "9.9.9.9",
		"cloudflare-dns.com", "dns.google", "dns.alidns.com", "doh.pub", "dns.quad9.net":
		return scheme + "://" + host
	}
	return scheme + "://(another server)"
}

// addDNS marks a DNS server of the user's own as private (its host, and
// its whole address: a path can carry an account). Public resolvers stay.
func addDNS(r *diag.Redactor, server string) {
	server = strings.TrimSpace(server)
	if server == "" || !strings.HasSuffix(dnsKind(server), "(another server)") {
		return
	}
	r.Add("dns", server)
	_, rest, ok := strings.Cut(server, "://")
	if !ok {
		rest = server
	}
	if i := strings.IndexAny(rest, "/?"); i >= 0 {
		rest = rest[:i]
	}
	r.Add("dns", rest)
}

// OpenDiagnosticsDir shows the folder of the reports.
func (a *App) OpenDiagnosticsDir() error {
	os.MkdirAll(a.diagnosticsDir(), 0o755)
	return exec.Command("explorer", a.diagnosticsDir()).Start()
}
