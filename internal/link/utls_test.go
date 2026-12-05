package link

import "testing"

func TestUTLSFingerprint(t *testing.T) {
	for in, want := range map[string]string{
		"chrome": "chrome", "Chrome": "chrome", "chrome_pq": "chrome_pq", "360": "360",
		"hellochrome_120": "chrome", "HelloChrome_Auto": "chrome", "HelloFirefox_105": "firefox",
		"HelloSafari_16_0": "safari", "HelloIOS_Auto": "ios", "HelloAndroid_11_OkHttp": "android",
		"HelloEdge_Auto": "edge", "Hello360_Auto": "360", "HelloQQ_Auto": "qq",
		"HelloRandomized": "randomized", "HelloRandomizedNoALPN": "randomized", "random": "random",
		"none": "", "HelloGolang": "", "unsafe": "chrome",
	} {
		if got := UTLSFingerprint(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// The fingerprints of links and of saved nodes are put right; REALITY keeps uTLS.
func TestUTLSForCore(t *testing.T) {
	n, err := Parse("trojan://p@1.2.3.4:443?security=tls&sni=a.example&fp=hellochrome_120&allowInsecure=1#t")
	if err != nil {
		t.Fatal(err)
	}
	if fp := n.Outbound["tls"].(map[string]any)["utls"].(map[string]any)["fingerprint"]; fp != "chrome" {
		t.Errorf("link: %v", fp)
	}
	saved := map[string]any{"type": "vless", "tls": map[string]any{"enabled": true,
		"utls": map[string]any{"enabled": true, "fingerprint": "HelloGolang"}, "reality": map[string]any{"enabled": true}}}
	got := ForCore(saved)
	if fp := got["tls"].(map[string]any)["utls"].(map[string]any)["fingerprint"]; fp != "chrome" {
		t.Errorf("reality: %v", fp)
	}
	if saved["tls"].(map[string]any)["utls"].(map[string]any)["fingerprint"] != "HelloGolang" {
		t.Error("the saved node was changed")
	}
	plain := ForCore(map[string]any{"type": "trojan", "tls": map[string]any{"enabled": true,
		"utls": map[string]any{"enabled": true, "fingerprint": "none"}}})
	if _, ok := plain["tls"].(map[string]any)["utls"]; ok {
		t.Error("none keeps uTLS")
	}
	same := map[string]any{"type": "trojan", "tls": map[string]any{"utls": map[string]any{"fingerprint": "chrome"}}}
	if got := ForCore(same); got["tls"].(map[string]any)["utls"].(map[string]any)["fingerprint"] != "chrome" {
		t.Error("chrome changed")
	}
}
