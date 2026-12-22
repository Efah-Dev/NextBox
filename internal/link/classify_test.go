package link

import "testing"

func TestClassify(t *testing.T) {
	for _, c := range []struct {
		in    string
		kind  string
		url   string
		name  string
		named bool
		proxy bool
	}{
		{"https://sub.example.com/api/v1/client/subscribe?token=abc", "subscription", "https://sub.example.com/api/v1/client/subscribe?token=abc", "sub.example.com", false, false},
		{"https://www.example.com/s#My%20Air", "subscription", "https://www.example.com/s", "My Air", true, false},
		{"clash://install-config?url=https%3A%2F%2Fa.example%2Fs&name=Air", "subscription", "https://a.example/s", "Air", true, false},
		{"sub://aHR0cHM6Ly9hLmV4YW1wbGUvcw==#Rocket", "subscription", "https://a.example/s", "Rocket", true, false},
		{"http://user:pass@1.2.3.4:8080", "subscription", "http://user:pass@1.2.3.4:8080", "1.2.3.4", false, true},
		// a name the address carries in its query; it stays there
		{"https://sub.example.com/s?token=abc&name=My%20Air", "subscription", "https://sub.example.com/s?token=abc&name=My%20Air", "My Air", true, false},
		{"https://sub.example.com/s?remarks=%E6%9C%BA%E5%9C%BA&token=abc", "subscription", "https://sub.example.com/s?remarks=%E6%9C%BA%E5%9C%BA&token=abc", "机场", true, false},
		{"https://sub.example.com/s?name=first&remarks=second", "subscription", "https://sub.example.com/s?name=first&remarks=second", "first", true, false},
		{"https://sub.example.com/s?name=&token=abc", "subscription", "https://sub.example.com/s?name=&token=abc", "sub.example.com", false, false},
		// the fragment comes first
		{"https://sub.example.com/s?name=query#Fragment", "subscription", "https://sub.example.com/s?name=query", "Fragment", true, false},
		// a one-click link: its own name first, then the one in the address it carries
		{"clash://install-config?url=https%3A%2F%2Fa.example%2Fs%3Fname%3DInner&name=Outer", "subscription", "https://a.example/s?name=Inner", "Outer", true, false},
		{"clash://install-config?url=https%3A%2F%2Fa.example%2Fs%3Fremarks%3DInner", "subscription", "https://a.example/s?remarks=Inner", "Inner", true, false},
		{"trojan://pw@h.example:443#T", "nodes", "", "", false, false},
		{"hello", "none", "", "", false, false},
		{"", "none", "", "", false, false},
	} {
		r := Classify(c.in)
		if r.Kind != c.kind || r.URL != c.url || r.Name != c.name || r.Named != c.named || r.LikelyProxy != c.proxy {
			t.Errorf("Classify(%q) = %+v", c.in, r)
		}
	}
}
