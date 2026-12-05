package store

import "testing"

// The subscription's remote DNS taken by an import before SubRemote existed
// stays in use; one set up by hand is left alone.
func TestSubRemoteMigration(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	old, err := s.AddGroup(Group{Name: "old", URL: "https://example.com/a", Clash: &ClashImport{SubDNS: true}, DNS: &GroupDNS{Remote: "https://dns.example/dns-query"}})
	if err != nil {
		t.Fatal(err)
	}
	hand, err := s.AddGroup(Group{Name: "hand", URL: "https://example.com/b", DNS: &GroupDNS{Remote: "10.0.0.53"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	s = open(t, dir)
	if g, _ := s.Group(old.ID); g.Clash == nil || !g.Clash.SubRemote || g.DNS == nil || g.DNS.Remote == "" {
		t.Errorf("imported remote DNS dropped: %+v %+v", g.Clash, g.DNS)
	}
	if g, _ := s.Group(hand.ID); g.Clash != nil || g.DNS == nil || g.DNS.Remote != "10.0.0.53" {
		t.Errorf("hand-made DNS changed: %+v %+v", g.Clash, g.DNS)
	}
}
