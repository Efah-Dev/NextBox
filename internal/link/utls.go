package link

import "strings"

// utlsNames are the uTLS fingerprints sing-box knows. It takes no other name,
// and an unknown one stops the core from loading the config ("unknown uTLS
// fingerprint").
var utlsNames = map[string]bool{
	"chrome": true, "chrome_psk": true, "chrome_psk_shuffle": true, "chrome_padding_psk_shuffle": true,
	"chrome_pq": true, "chrome_pq_psk": true,
	"firefox": true, "edge": true, "safari": true, "360": true, "qq": true,
	"ios": true, "android": true, "random": true, "randomized": true,
}

// utlsFamilies are the browsers of the uTLS library's own names, which Xray
// subscriptions write ("hellochrome_120", "HelloFirefox_Auto",
// "HelloRandomizedNoALPN"), longest first.
var utlsFamilies = []string{"randomized", "random", "chrome", "firefox", "edge", "safari", "360", "qq", "ios", "android"}

// UTLSFingerprint is the sing-box name of a uTLS fingerprint: its own names
// as they are, the uTLS library's names and other spellings by their browser,
// and "chrome" for any other. "" means no uTLS ("none", Go's own TLS).
func UTLSFingerprint(fp string) string {
	n := strings.ToLower(strings.TrimSpace(fp))
	if utlsNames[n] {
		return n
	}
	n = strings.TrimPrefix(n, "hello")
	switch n {
	case "", "none", "golang", "go":
		return ""
	}
	for _, f := range utlsFamilies {
		if strings.HasPrefix(n, f) {
			return f
		}
	}
	return "chrome"
}

// utlsForCore puts a TLS block's uTLS fingerprint right; changed is false
// when it already was.
func utlsForCore(t map[string]any) (utls map[string]any, changed bool) {
	u, _ := t["utls"].(map[string]any)
	if u == nil {
		return nil, false
	}
	fp, _ := u["fingerprint"].(string)
	n := UTLSFingerprint(fp)
	if fp == "" || n == fp {
		return u, false
	}
	if n == "" {
		// REALITY needs uTLS: Chrome, as when a link names none
		if r, _ := t["reality"].(map[string]any); r == nil {
			return nil, true
		}
		n = "chrome"
	}
	c := make(map[string]any, len(u))
	for k, v := range u {
		c[k] = v
	}
	c["fingerprint"] = n
	return c, true
}
