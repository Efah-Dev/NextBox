package clash

import "testing"

// A binary Clash.Meta rule-set of MetaCubeX's rule database becomes the
// sing-box one beside it, from GitHub or a CDN; any other stays unusable.
func TestMrsToSrs(t *testing.T) {
	cases := map[string]string{
		"https://github.com/MetaCubeX/meta-rules-dat/raw/meta/geo/geosite/google.mrs":                        "https://github.com/MetaCubeX/meta-rules-dat/raw/sing/geo/geosite/google.srs",
		"https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geoip/cn.mrs":                   "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/sing/geo/geoip/cn.srs",
		"https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@meta/geo/geosite/openai.mrs":                   "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@sing/geo/geosite/openai.srs",
		"https://ghfast.top/https://github.com/MetaCubeX/meta-rules-dat/raw/meta/geo-lite/geosite/x.mrs?v=1": "https://ghfast.top/https://github.com/MetaCubeX/meta-rules-dat/raw/sing/geo-lite/geosite/x.srs?v=1",
		"https://example.com/rules/google.mrs":                                                               "",
		"https://github.com/MetaCubeX/meta-rules-dat/raw/meta/geo/geosite/google.yaml":                       "",
	}
	for in, want := range cases {
		if got := MrsToSrs(in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
	ex, _ := Parse(`rule-providers:
  g: {type: http, behavior: domain, format: mrs, url: "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@meta/geo/geosite/google.mrs"}
  o: {type: http, behavior: domain, format: mrs, url: "https://example.com/x.mrs"}
rules:
  - RULE-SET,g,PROXY
  - RULE-SET,o,PROXY
`)
	if ex == nil || len(ex.Rules) != 1 || ex.Rules[0].Value != "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@sing/geo/geosite/google.srs" || len(ex.Skipped) != 1 {
		t.Fatalf("rules %+v skipped %v", ex, ex.Skipped)
	}
}
