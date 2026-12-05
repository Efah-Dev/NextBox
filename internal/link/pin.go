package link

import "strings"

// Certificate pins. Some subscriptions trust a server (usually with a
// self-signed certificate, under a borrowed name like www.bing.com) by the
// SHA-256 of its whole certificate instead of by a CA: Clash's
// "fingerprint", Hysteria2's "pinSHA256", Xray's "pcs". sing-box can only
// pin a certificate's public key (certificate_public_key_sha256), which
// cannot be worked out from the certificate's hash, and checked as usual the
// certificate fails. Such a server is reached without checking its
// certificate, as "skip-cert-verify" would: the node works, but without the
// pin's check.

// isCertHash says whether v is a SHA-256 hash in hex ("ab12…" or "AB:12:…"),
// not a browser name some subscriptions put in the same field.
func isCertHash(v string) bool {
	v = strings.ReplaceAll(strings.TrimSpace(v), ":", "")
	if len(v) != 64 {
		return false
	}
	for _, c := range v {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// pinned marks TLS options whose certificate is pinned (see above).
func pinned(t map[string]any) {
	t["insecure"] = true
}
