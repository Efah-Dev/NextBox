package link

import "strings"

// Options sing-box refuses, though subscriptions give them and other clients
// take or ignore them. Left as they are, the node fails every connection
// (uTLS on QUIC: "unsupported usage for uTLS") or the core refuses the whole
// config when it starts (NaiveProxy's TLS options, an obfs without its
// password, an unknown VLESS flow or Shadowsocks method). ForCore puts such
// an outbound right; NextBox runs every node through it when importing and
// again when making a config, so nodes saved by an older version work too.
// A uTLS fingerprint the core does not know by that name ("hellochrome_120")
// stops the config from loading too; utls.go gives it the core's name.
// So does a domain_resolver naming a DNS server of the sing-box config the
// node was taken from.

// noUTLS are the outbound types without uTLS: those running over QUIC and
// NaiveProxy (Chromium's own TLS).
var noUTLS = map[string]bool{"hysteria": true, "hysteria2": true, "tuic": true, "naive": true}

// naiveTLS are the only TLS options NaiveProxy takes.
var naiveTLS = map[string]bool{"enabled": true, "server_name": true, "certificate": true, "certificate_path": true, "ech": true}

// ssMethods maps the other names of Shadowsocks methods (Clash, go-shadowsocks2)
// to sing-box's.
var ssMethods = map[string]string{
	"chacha20-poly1305":      "chacha20-ietf-poly1305",
	"xchacha20-poly1305":     "xchacha20-ietf-poly1305",
	"aead_aes_128_gcm":       "aes-128-gcm",
	"aead_aes_192_gcm":       "aes-192-gcm",
	"aead_aes_256_gcm":       "aes-256-gcm",
	"aead_chacha20_poly1305": "chacha20-ietf-poly1305",
	"plain":                  "none",
	"dummy":                  "none",
}

// SSMethods are the Shadowsocks methods sing-box knows.
var SSMethods = map[string]bool{
	"none": true, "aes-128-gcm": true, "aes-192-gcm": true, "aes-256-gcm": true,
	"chacha20-ietf-poly1305": true, "xchacha20-ietf-poly1305": true,
	"2022-blake3-aes-128-gcm": true, "2022-blake3-aes-256-gcm": true, "2022-blake3-chacha20-poly1305": true,
	"aes-128-ctr": true, "aes-192-ctr": true, "aes-256-ctr": true,
	"aes-128-cfb": true, "aes-192-cfb": true, "aes-256-cfb": true,
	"rc4-md5": true, "chacha20-ietf": true, "xchacha20": true,
}

// SSMethod is the sing-box name of a Shadowsocks method.
func SSMethod(m string) string {
	m = strings.ToLower(strings.TrimSpace(m))
	if n, ok := ssMethods[m]; ok {
		return n
	}
	return m
}

// ForCore returns ob with the options sing-box refuses put right (see
// above): a copy when anything changes, with copies of the parts changed, so
// a saved node is not touched. Any other outbound comes back as it is.
func ForCore(ob map[string]any) map[string]any {
	typ, _ := ob["type"].(string)
	var out map[string]any
	edit := func() map[string]any {
		if out == nil {
			out = make(map[string]any, len(ob))
			for k, v := range ob {
				out[k] = v
			}
		}
		return out
	}
	// The DNS server of a sing-box config the node came from ("local"): not
	// in NextBox's config, so the core would not load it. NextBox picks the
	// resolver itself (config/nodedns.go).
	if _, ok := ob["domain_resolver"]; ok {
		delete(edit(), "domain_resolver")
	}
	// TLS: no uTLS where it does not exist; NaiveProxy keeps only its own
	if t, _ := ob["tls"].(map[string]any); t != nil {
		drop := func(k string) bool {
			return (k == "utls" && noUTLS[typ]) || (typ == "naive" && !naiveTLS[k])
		}
		changed := false
		for k := range t {
			if drop(k) {
				changed = true
				break
			}
		}
		// a fingerprint name the core does not know (utls.go)
		u, fixed := utlsForCore(t)
		if changed || fixed {
			tls := make(map[string]any, len(t))
			for k, v := range t {
				if !drop(k) {
					tls[k] = v
				}
			}
			if _, ok := tls["utls"]; ok {
				if u != nil {
					tls["utls"] = u
				} else {
					delete(tls, "utls")
				}
			}
			edit()["tls"] = tls
		}
	}
	coreLimits(typ, ob, edit) // corelimits.go
	switch typ {
	case "hysteria2":
		// an obfs needs its password
		if o, _ := ob["obfs"].(map[string]any); o != nil {
			if pw, _ := o["password"].(string); pw == "" {
				delete(edit(), "obfs")
			}
		}
	case "vless":
		// a packet encoding the core does not know (nodes saved before links
		// were read with packetEncoding: "none" and "packet" from v2rayN)
		if pe, has := ob["packet_encoding"].(string); has && pe != "xudp" && pe != "packetaddr" {
			if v, ok := packetEncoding(pe); ok {
				edit()["packet_encoding"] = v
			} else {
				delete(edit(), "packet_encoding")
			}
		}
		// Xray's flows: "-udp443" is Vision too; any other one sing-box lacks
		if f, _ := ob["flow"].(string); f != "" && f != "xtls-rprx-vision" {
			if strings.TrimSuffix(f, "-udp443") == "xtls-rprx-vision" {
				edit()["flow"] = "xtls-rprx-vision"
			} else {
				delete(edit(), "flow")
			}
		}
	case "shadowsocks":
		if m, _ := ob["method"].(string); m != "" && SSMethod(m) != m {
			edit()["method"] = SSMethod(m)
		}
	}
	if out == nil {
		return ob
	}
	return out
}
