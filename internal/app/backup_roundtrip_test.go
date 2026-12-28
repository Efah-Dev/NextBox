package app

import (
	"path/filepath"
	"testing"

	"nextbox/internal/store"
)

const backupClash = `
proxies:
  - {name: "HK 01", type: ss, server: 192.0.2.21, port: 8388, cipher: aes-128-gcm, password: x}
  - {name: "JP 01", type: ss, server: 192.0.2.22, port: 8388, cipher: aes-128-gcm, password: x}
proxy-groups:
  - {name: Proxy, type: select, proxies: ["HK 01", "JP 01"]}
dns:
  nameserver-policy:
    "+.example.net": "https://dns.example.org/dns-query"
rules:
  - DOMAIN-SUFFIX,google.com,Proxy
  - GEOIP,CN,DIRECT
  - MATCH,Proxy
`

// counts what in the settings carries the mark of the subscription id.
func marked(s store.Settings, id int64) (rules, overrides int) {
	for _, c := range s.SchemeList(nil) {
		s.SchemeRules(c.ID, func(list []store.Rule) []store.Rule {
			for _, r := range list {
				if r.From == id {
					rules++
				}
			}
			return list
		})
	}
	for _, o := range s.DNSOverrides {
		if o.From == id {
			overrides++
		}
	}
	return rules, overrides
}

// A backup put into another installation, where every ID is another one,
// keeps what a subscription brought tied to that subscription: its scheme,
// its rule sets, its DNS overrides, and the front proxy of its group. The
// next update of the subscription then replaces them instead of adding a
// second set.
func TestBackupRoundTrip(t *testing.T) {
	a, _ := testApp(t)
	web := newSubscription(t, "Air", backupClash)
	if _, err := a.AddSubscriptionAuto(web.server.URL+"/s", ""); err != nil {
		t.Fatal(err)
	}
	var g store.Group
	for _, x := range a.store.Groups() {
		if x.URL != "" {
			g = x
		}
	}
	if _, err := a.ApplyClash(g.ID, store.ClashImport{Groups: true, Rules: true, DNS: true}); err != nil {
		t.Fatal(err)
	}
	// a node of the user's own, the front proxy of the subscription's nodes
	own, _ := a.AddGroup("mine")
	front, _ := a.store.SaveProfile(store.Profile{GroupID: own.ID, Name: "front", Type: "socks", Outbound: map[string]any{"type": "socks", "server": "127.0.0.1", "server_port": 1080}})
	g, _ = a.store.Group(g.ID)
	g.Front = front.ID
	if err := a.EditGroup(g); err != nil {
		t.Fatal(err)
	}
	// and a scheme of the user's own beside the subscription's
	if _, err := a.AddScheme("公司", -1); err != nil {
		t.Fatal(err)
	}
	before := a.store.Settings()
	if r, o := marked(before, g.ID); r != 2 || o != 1 || len(before.SchemeList(nil)) != 3 {
		t.Fatalf("before the export: %d rule sets, %d overrides, %d schemes", r, o, len(before.SchemeList(nil)))
	}
	file := filepath.Join(t.TempDir(), "backup.json")
	if _, err := a.ExportBackupTo(file, BackupOptions{Nodes: true, Rules: true, Appearance: true, Settings: true, Password: "pw123456"}); err != nil {
		t.Fatal(err)
	}

	for _, replace := range []bool{false, true} {
		b, _ := testApp(t)
		// something is here already, so that no ID of the backup is free
		other, _ := b.AddGroup("here")
		for i := 0; i < 6; i++ {
			b.store.SaveProfile(vless("n", "h.example.com"))
		}
		_ = other
		if _, err := b.ImportBackup(file, BackupOptions{Nodes: true, Rules: true, Appearance: true, Settings: true, Password: "pw123456", Replace: replace}); err != nil {
			t.Fatal(err)
		}
		var gb store.Group
		for _, x := range b.store.Groups() {
			if x.URL != "" {
				gb = x
			}
		}
		if !replace && gb.ID == g.ID {
			t.Fatalf("the test needs the IDs to differ")
		}
		s := b.store.Settings()
		rules, overrides := marked(s, gb.ID)
		if rules != 2 || overrides != 1 || s.SubScheme(gb.ID) < 0 || len(s.SchemeList(nil)) != 3 {
			t.Errorf("replace=%v after the import: %d rule sets, %d overrides, scheme %d, %d schemes", replace, rules, overrides, s.SubScheme(gb.ID), len(s.SchemeList(nil)))
		}
		if names := s.SchemeList(map[int64]string{gb.ID: gb.Name}); names[len(names)-1].Name != gb.Name || s.SchemeName(s.SchemeID, nil) != "公司" {
			t.Errorf("replace=%v schemes %+v, in use %q", replace, names, s.SchemeName(s.SchemeID, nil))
		}
		if p, ok := b.store.Profile(gb.Front); !ok || p.Name != "front" {
			t.Errorf("replace=%v front proxy of the group: %d %+v", replace, gb.Front, p.Name)
		}
		// the next update replaces what it brought
		if _, err := b.UpdateSubscription(gb.ID); err != nil {
			t.Fatal(err)
		}
		s = b.store.Settings()
		if rules, overrides = marked(s, gb.ID); rules != 2 || overrides != 1 || len(s.SchemeList(nil)) != 3 {
			t.Errorf("replace=%v after an update: %d rule sets, %d overrides, %d schemes", replace, rules, overrides, len(s.SchemeList(nil)))
		}
		pols := 0
		for _, p := range b.store.Policies() {
			if p.From == gb.ID {
				pols++
			}
		}
		if pols != 1 {
			t.Errorf("replace=%v policy groups of the subscription: %d", replace, pols)
		}
	}
}
