package link

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
)

// OpenVPN client profiles (.ovpn files). NextBox-core has an OpenVPN client,
// the "openvpn-client" endpoint: ParseOVPN turns the text of a profile into
// that endpoint's options (option/openvpn.go of the core), kept as a node
// like any other; the config builder writes it under "endpoints", as it does
// a WireGuard node.
//
// Only what the endpoint has an option for is taken over. What it has
// nothing for is either of no use here (the adapter's name, routes, scripts:
// NextBox routes by its own rules and the tunnel is no network adapter) and
// passed over, or it changes how the tunnel works (an HTTP proxy in front, a
// revocation list) and is told in OVPN.Ignored.

// OVPN is a parsed profile.
type OVPN struct {
	// Node has no name, the caller names it after the file. Its Outbound
	// holds the endpoint options with "type": "openvpn-client".
	Node *Node
	// NeedsLogin: the profile asks for a username and password
	// (auth-user-pass) and does not hold them.
	NeedsLogin bool
	// Ignored lists the directives left out because the core has nothing
	// for them, as written.
	Ignored []string
	// Files lists the files the profile refers to instead of holding them
	// (ca ca.crt, tls-auth ta.key 1): the node cannot be used without them.
	Files []string
}

// ovpnDefaultCiphers is what the core offers when data_ciphers is not set
// (tlsAdvertisedDataCiphers of sing-openvpn).
var ovpnDefaultCiphers = []string{"AES-256-GCM", "AES-128-GCM", "CHACHA20-POLY1305"}

// ovpnBlockCiphers are the CBC ciphers of the core; each also has a CFB and
// an OFB form (validateDataCipherName of sing-openvpn). A static key takes
// the CBC ones only.
var ovpnBlockCiphers = map[string]bool{
	"BF": true, "DES": true, "DES-EDE": true, "DES-EDE3": true, "CAST5": true,
	"AES-128": true, "AES-192": true, "AES-256": true,
	"ARIA-128": true, "ARIA-192": true, "ARIA-256": true,
	"CAMELLIA-128": true, "CAMELLIA-192": true, "CAMELLIA-256": true,
	"SEED": true, "SM4": true,
}

// ovpnTLSSuites are the TLS 1.2 cipher suites the core knows: their OpenSSL
// names and their IANA names as OpenVPN writes them
// (tlsCipherTranslationTable of sing-openvpn). The core refuses a
// configuration that names another one.
var ovpnTLSSuites = map[string]string{
	"RC4-SHA":                       "TLS-RSA-WITH-RC4-128-SHA",
	"DES-CBC3-SHA":                  "TLS-RSA-WITH-3DES-EDE-CBC-SHA",
	"AES128-SHA":                    "TLS-RSA-WITH-AES-128-CBC-SHA",
	"AES256-SHA":                    "TLS-RSA-WITH-AES-256-CBC-SHA",
	"AES128-SHA256":                 "TLS-RSA-WITH-AES-128-CBC-SHA256",
	"AES128-GCM-SHA256":             "TLS-RSA-WITH-AES-128-GCM-SHA256",
	"AES256-GCM-SHA384":             "TLS-RSA-WITH-AES-256-GCM-SHA384",
	"ECDHE-ECDSA-AES128-SHA":        "TLS-ECDHE-ECDSA-WITH-AES-128-CBC-SHA",
	"ECDHE-ECDSA-AES256-SHA":        "TLS-ECDHE-ECDSA-WITH-AES-256-CBC-SHA",
	"ECDHE-ECDSA-RC4-SHA":           "TLS-ECDHE-ECDSA-WITH-RC4-128-SHA",
	"ECDHE-RSA-RC4-SHA":             "TLS-ECDHE-RSA-WITH-RC4-128-SHA",
	"ECDHE-RSA-DES-CBC3-SHA":        "TLS-ECDHE-RSA-WITH-3DES-EDE-CBC-SHA",
	"ECDHE-RSA-AES128-SHA":          "TLS-ECDHE-RSA-WITH-AES-128-CBC-SHA",
	"ECDHE-RSA-AES256-SHA":          "TLS-ECDHE-RSA-WITH-AES-256-CBC-SHA",
	"ECDHE-ECDSA-AES128-SHA256":     "TLS-ECDHE-ECDSA-WITH-AES-128-CBC-SHA256",
	"ECDHE-RSA-AES128-SHA256":       "TLS-ECDHE-RSA-WITH-AES-128-CBC-SHA256",
	"ECDHE-ECDSA-AES128-GCM-SHA256": "TLS-ECDHE-ECDSA-WITH-AES-128-GCM-SHA256",
	"ECDHE-RSA-AES128-GCM-SHA256":   "TLS-ECDHE-RSA-WITH-AES-128-GCM-SHA256",
	"ECDHE-ECDSA-AES256-GCM-SHA384": "TLS-ECDHE-ECDSA-WITH-AES-256-GCM-SHA384",
	"ECDHE-RSA-AES256-GCM-SHA384":   "TLS-ECDHE-RSA-WITH-AES-256-GCM-SHA384",
	"ECDHE-ECDSA-CHACHA20-POLY1305": "TLS-ECDHE-ECDSA-WITH-CHACHA20-POLY1305-SHA256",
	"ECDHE-RSA-CHACHA20-POLY1305":   "TLS-ECDHE-RSA-WITH-CHACHA20-POLY1305-SHA256",
}

// ovpnTLSGroups are the key exchange groups the core knows (tlsGroupAliases
// of sing-openvpn), in upper case.
var ovpnTLSGroups = map[string]bool{
	"X25519": true, "CURVE25519": true, "X25519MLKEM768": true,
	"SECP256R1": true, "PRIME256V1": true, "P-256": true, "NISTP256": true,
	"SECP384R1": true, "P-384": true, "NISTP384": true,
	"SECP521R1": true, "P-521": true, "NISTP521": true,
}

// ovpnMaterial are the keys and certificates a profile holds inline or names
// a file for.
var ovpnMaterial = map[string]bool{
	"ca": true, "cert": true, "key": true, "extra-certs": true,
	"tls-auth": true, "tls-crypt": true, "tls-crypt-v2": true, "secret": true,
}

// ovpnServerOnly are directives only a server configuration has.
var ovpnServerOnly = map[string]bool{
	"server": true, "server-bridge": true, "server-ipv6": true, "tls-server": true,
	"client-config-dir": true, "ifconfig-pool": true, "ifconfig-ipv6-pool": true,
	"client-to-client": true, "duplicate-cn": true, "push": true, "max-clients": true,
	"ifconfig-pool-persist": true, "port-share": true, "verify-client-cert": true,
}

// ovpnPassed are the directives passed over without a word: the adapter and
// its addresses, routes and DNS (NextBox routes by its own rules and asks its
// own DNS servers; the tunnel is no network adapter here), the local socket,
// retries, logging, scripts and what only the OpenVPN program itself needs.
var ovpnPassed = map[string]bool{
	"client": true, "pull": true, "tls-client": true, "float": true, "nobind": true,
	"bind": true, "local": true, "lport": true, "multihome": true,
	"dev": true, "dev-type": true, "dev-node": true, "windows-driver": true,
	"disable-dco": true, "tun-ipv6": true, "tun-mtu-extra": true, "txqueuelen": true,
	"persist-key": true, "persist-tun": true, "persist-local-ip": true, "persist-remote-ip": true,
	"resolv-retry": true, "connect-retry": true, "connect-retry-max": true,
	"connect-timeout": true, "server-poll-timeout": true,
	"auth-nocache": true, "auth-user-pass-optional": true, "push-peer-info": true,
	"verb": true, "mute": true, "mute-replay-warnings": true, "status": true, "status-version": true,
	"log": true, "log-append": true, "syslog": true, "suppress-timestamps": true,
	"machine-readable-output": true, "errors-to-stderr": true, "writepid": true,
	"daemon": true, "user": true, "group": true, "chroot": true, "cd": true, "nice": true,
	"mlock": true, "fast-io": true, "sndbuf": true, "rcvbuf": true, "tcp-nodelay": true,
	"socket-flags": true, "mark": true, "passtos": true, "mtu-disc": true, "mtu-test": true,
	"script-security": true, "up": true, "down": true, "up-delay": true, "up-restart": true,
	"down-pre": true, "route-up": true, "route-pre-down": true, "ipchange": true,
	"setenv": true, "setenv-safe": true, "ignore-unknown-option": true,
	"redirect-gateway": true, "redirect-private": true, "route": true, "route-ipv6": true,
	"route-gateway": true, "route-metric": true, "route-delay": true, "route-method": true,
	"route-noexec": true, "route-ipv6-gateway": true, "max-routes": true, "allow-pull-fqdn": true,
	"block-ipv6": true, "block-outside-dns": true, "dhcp-option": true, "dns": true,
	"register-dns": true, "dhcp-renew": true, "dhcp-release": true, "ip-win32": true,
	"tap-sleep": true, "win-sys": true, "show-net-up": true, "pause-exit": true, "service": true,
	"ifconfig-nowarn": true, "ifconfig-noexec": true, "ping-timer-rem": true, "inactive": true,
	"session-timeout": true, "management": true, "management-hold": true,
	"management-query-passwords": true, "management-query-remote": true,
	"management-query-proxy": true, "management-client": true, "management-log-cache": true,
	"auth-retry": true, "ecdh-curve": true, "dh": true, "disable-occ": true, "opt-verify": true,
	"key-method": true, "keysize": true, "prng": true, "single-session": true, "tls-exit": true,
	"compat-mode": true, "providers": true, "engine": true,
}

// LooksLikeOVPN says whether text is an OpenVPN profile, not a list of share
// links, a Clash config or sing-box JSON. A server's configuration looks
// like one too: ParseOVPN is the one to say so.
func LooksLikeOVPN(text string) bool {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\uFEFF"))
	if text == "" || strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") || looksClash(text) {
		return false
	}
	lines, _ := ovpnRead(text)
	// what a profile is made of
	typical := map[string]bool{
		"remote": true, "client": true, "secret": true,
		"dev": true, "proto": true, "ca": true, "cert": true, "key": true,
		"tls-auth": true, "tls-crypt": true, "tls-crypt-v2": true, "tls-client": true,
		"auth-user-pass": true, "nobind": true, "persist-key": true, "persist-tun": true,
		"resolv-retry": true, "remote-cert-tls": true, "cipher": true, "data-ciphers": true,
		"verb": true, "pull": true, "key-direction": true, "connection": true,
		"server": true, "tls-server": true, "ifconfig": true,
	}
	found := map[string]bool{}
	for _, l := range lines {
		// "key = value" and "key : value" are other formats
		if !typical[l.name] || l.arg(0) == "=" || l.arg(0) == ":" || (l.name == "connection" && !l.isBlock) {
			continue
		}
		if l.name == "dev" && !strings.HasPrefix(l.arg(0), "tun") && !strings.HasPrefix(l.arg(0), "tap") {
			continue
		}
		found[l.name] = true
	}
	// one of these says what the file is for
	purpose := found["remote"] || found["client"] || found["secret"] || found["connection"] ||
		found["server"] || found["tls-server"]
	return purpose && len(found) >= 2
}

// ParseOVPN reads an OpenVPN client profile. It fails only when the text is
// no client profile that can be used at all.
func ParseOVPN(text string) (*OVPN, error) {
	lines, open := ovpnRead(text)
	p := &ovpnProfile{
		common:  map[string]any{},
		tlsMode: map[string]any{},
		tls:     map[string]any{},
		inline:  map[string][]string{},
		files:   map[string]string{},
		skip:    map[string]bool{},
	}
	for _, l := range lines {
		// "ignore-unknown-option a b" and OpenVPN Connect's "setenv opt a"
		// mark directives the profile itself can do without
		switch {
		case l.name == "ignore-unknown-option":
			for _, a := range l.args {
				p.skip[strings.TrimPrefix(a, "--")] = true
			}
		case l.name == "setenv" && l.arg(0) == "opt":
			p.skip[strings.TrimPrefix(l.arg(1), "--")] = true
		}
	}
	for _, l := range lines {
		p.line(l)
	}
	if open != "" && len(p.remotes) > 0 && !p.server {
		// a profile that was cut off: say so before anything it lacks for that
		return nil, p.missing("</" + open + ">")
	}
	return p.build()
}

// ovpnLine is one directive, its name without the leading "--", or an inline
// block (<ca> … </ca>): then block holds its lines, or sub the directives of
// a <connection> block.
type ovpnLine struct {
	name    string
	args    []string
	isBlock bool
	block   []string
	sub     []ovpnLine
}

func (l ovpnLine) arg(i int) string {
	if i < len(l.args) {
		return l.args[i]
	}
	return ""
}

// String is the directive as written, for Ignored and Files.
func (l ovpnLine) String() string {
	if l.isBlock {
		return "<" + l.name + ">"
	}
	return strings.Join(append([]string{l.name}, l.args...), " ")
}

// ovpnRead splits a profile into directives and inline blocks. open is the
// name of a block that is not closed, "" when every one is: what follows its
// first line is taken as the block.
func ovpnRead(text string) (lines []ovpnLine, open string) {
	text = strings.TrimPrefix(text, "\uFEFF")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	raw := strings.Split(text, "\n")
	for i := 0; i < len(raw); i++ {
		line := strings.TrimSpace(raw[i])
		if name, ok := ovpnBlockStart(line); ok {
			end := -1
			for j := i + 1; j < len(raw); j++ {
				if strings.TrimSpace(raw[j]) == "</"+name+">" {
					end = j
					break
				}
			}
			if end < 0 {
				end = len(raw)
				if open == "" {
					open = name
				}
			}
			l := ovpnLine{name: name, isBlock: true, block: raw[i+1 : end]}
			if name == "connection" {
				l.sub, _ = ovpnRead(strings.Join(l.block, "\n"))
			}
			lines = append(lines, l)
			i = end
			continue
		}
		f := ovpnFields(line)
		if len(f) == 0 {
			continue
		}
		lines = append(lines, ovpnLine{name: strings.TrimPrefix(f[0], "--"), args: f[1:]})
	}
	return lines, open
}

// ovpnBlockStart reports whether line opens an inline block, and its name.
func ovpnBlockStart(line string) (string, bool) {
	if len(line) < 3 || line[0] != '<' || line[len(line)-1] != '>' || line[1] == '/' {
		return "", false
	}
	name := line[1 : len(line)-1]
	for _, c := range name {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return "", false
		}
	}
	return name, true
}

// ovpnFields splits a line into its words as OpenVPN does: a word may be in
// single or double quotes, a backslash takes the next character as it is
// (not inside single quotes), and "#" or ";" where a word would begin starts
// a comment.
func ovpnFields(line string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	word, escaped := false, false
	for _, c := range line {
		switch {
		case escaped:
			cur.WriteRune(c)
			escaped = false
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				cur.WriteRune(c)
			}
		case quote == '"':
			switch c {
			case '"':
				quote = 0
			case '\\':
				escaped = true
			default:
				cur.WriteRune(c)
			}
		case c == '\\':
			escaped, word = true, true
		case c == '"' || c == '\'':
			quote, word = c, true
		case c == ' ' || c == '\t':
			if word {
				out = append(out, cur.String())
				cur.Reset()
				word = false
			}
		case (c == '#' || c == ';') && !word:
			return out
		default:
			cur.WriteRune(c)
			word = true
		}
	}
	if word {
		out = append(out, cur.String())
	}
	return out
}

type ovpnRemote struct {
	host  string
	port  int    // 0: the profile's port
	proto string // "": the profile's proto
}

// ovpnProfile collects what the directives say until the options are built.
type ovpnProfile struct {
	remotes []ovpnRemote
	proto   string
	port    int
	random  bool
	// inside a <connection> block: its own proto and port
	inConn    bool
	connProto string
	connPort  int

	common  map[string]any // endpoint options of both modes
	tlsMode map[string]any // endpoint options the core refuses with a static key
	tls     map[string]any // the "tls" object

	inline    map[string][]string // keys and certificates held in the profile
	files     map[string]string   // … and those it names a file for: the directive as written
	fileOrder []string
	direction string // key-direction, or the one after tls-auth / secret

	cipher, fallback string
	dataCiphers      []string
	compress, lzo    string
	allowCompression string
	fragment         int
	ifconfig         ovpnLine
	ifconfig6        ovpnLine

	wantsLogin         bool
	username, password string

	ignored     []string
	skip        map[string]bool // directives the profile marks as optional
	server      bool
	passive     bool
	unsupported string
}

func (p *ovpnProfile) ignore(l ovpnLine) {
	if s := l.String(); !slices.Contains(p.ignored, s) {
		p.ignored = append(p.ignored, s)
	}
}

// ovpnInt reads a count or a number of seconds.
func ovpnInt(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0
}

func ovpnSeconds(n int) string { return strconv.Itoa(n) + "s" }

// ovpnProto is the core's name of a transport: udp, tcp, and both with 4 or
// 6. OpenVPN also writes tcp-client.
func ovpnProto(s string) (string, bool) {
	s = strings.TrimSuffix(strings.ToLower(s), "-client")
	switch s {
	case "udp", "udp4", "udp6", "tcp", "tcp4", "tcp6":
		return s, true
	}
	return "", false
}

// ovpnCipher is the core's name of a data cipher, "" when it has none.
// static: one a static key can be used with.
func ovpnCipher(name string, static bool) string {
	name = strings.ToUpper(name)
	if name == "NONE" {
		return name
	}
	if base, ok := strings.CutSuffix(name, "-CBC"); ok && ovpnBlockCiphers[base] {
		return name
	}
	if static {
		return ""
	}
	switch name {
	case "AES-128-GCM", "AES-192-GCM", "AES-256-GCM", "CHACHA20-POLY1305":
		return name
	}
	for _, mode := range []string{"-CFB", "-OFB"} {
		if base, ok := strings.CutSuffix(name, mode); ok && ovpnBlockCiphers[base] {
			return name
		}
	}
	return ""
}

// ovpnDigest is the core's name of an HMAC digest, "" when it has none.
func ovpnDigest(name string) string {
	name = strings.ToUpper(name)
	if rest, ok := strings.CutPrefix(name, "SHA-"); ok {
		name = "SHA" + rest
	}
	switch name {
	case "SHA1", "SHA224", "SHA256", "SHA384", "SHA512", "RIPEMD160", "MD5", "NONE":
		return name
	}
	return ""
}

// ovpnPEM keeps the PEM blocks of an inline file: certificates often come
// with their text form in front, key files with comments.
func ovpnPEM(lines []string) []string {
	var all, blocks []string
	inside := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "#") {
			all = append(all, line)
		}
		if strings.HasPrefix(line, "-----BEGIN ") {
			inside = true
		}
		if inside {
			blocks = append(blocks, line)
		}
		if strings.HasPrefix(line, "-----END ") {
			inside = false
		}
	}
	if len(blocks) > 0 {
		return blocks
	}
	return all // a key without its frame
}

func ovpnAnyList(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

// line takes one directive in.
func (p *ovpnProfile) line(l ovpnLine) {
	if l.isBlock {
		p.blockLine(l)
		return
	}
	a0 := l.arg(0)
	n0, ok0 := ovpnInt(a0)
	switch l.name {
	case "remote":
		if a0 == "" {
			return
		}
		r := ovpnRemote{host: strings.Trim(a0, "[]")}
		if n, ok := ovpnInt(l.arg(1)); ok && n > 0 && n < 65536 {
			r.port = n
		}
		if proto, ok := ovpnProto(l.arg(2)); ok {
			r.proto = proto
		}
		p.remotes = append(p.remotes, r)
	case "proto":
		proto, ok := ovpnProto(a0)
		if !ok {
			// tcp-server waits for the other side to connect
			p.passive = p.passive || strings.HasSuffix(strings.ToLower(a0), "-server")
			return
		}
		if p.inConn {
			p.connProto = proto
		} else {
			p.proto = proto
		}
	case "port", "rport":
		if !ok0 || n0 == 0 || n0 > 65535 {
			return
		}
		if p.inConn {
			p.connPort = n0
		} else {
			p.port = n0
		}
	case "remote-random":
		p.random = true
	case "mode":
		p.server = p.server || a0 == "server"
	case "dev", "dev-type":
		if strings.HasPrefix(a0, "tap") {
			p.unsupported = "dev tap"
		}
	case "pkcs12", "cryptoapicert", "pkcs11-id", "pkcs11-providers":
		p.unsupported = l.name

	case "ca", "cert", "key", "extra-certs", "tls-crypt", "tls-crypt-v2", "tls-auth", "secret":
		if (l.name == "tls-auth" || l.name == "secret") && (l.arg(1) == "0" || l.arg(1) == "1") {
			p.direction = l.arg(1)
		}
		// "[inline]" is how older profiles announce the block that follows
		if a0 != "" && a0 != "[inline]" {
			if _, had := p.files[l.name]; !had {
				p.fileOrder = append(p.fileOrder, l.name)
			}
			p.files[l.name] = l.String()
		}
	case "key-direction":
		if a0 == "0" || a0 == "1" {
			p.direction = a0
		}
	case "auth-user-pass":
		// a file with the two lines is as good as asking for them
		p.wantsLogin = true
	case "auth-retry":
		// "interact" asks again, which nothing here can do
		if a0 == "nointeract" {
			p.tlsMode["auth_retry"] = a0
		}
	case "auth-token":
		p.ignore(ovpnLine{name: l.name}) // without the token: Ignored is shown

	case "cipher":
		p.cipher = a0
		if ovpnCipher(a0, false) == "" {
			p.cipher = ""
			p.ignore(l)
		}
	case "data-ciphers", "ncp-ciphers":
		p.dataCiphers = nil
		for _, c := range strings.Split(a0, ":") {
			// "?" marks a cipher the profile itself can do without
			if c = ovpnCipher(strings.TrimPrefix(c, "?"), false); c != "" && !slices.Contains(p.dataCiphers, c) {
				p.dataCiphers = append(p.dataCiphers, c)
			}
		}
		if len(p.dataCiphers) == 0 {
			p.ignore(l)
		}
	case "data-ciphers-fallback":
		if p.fallback = ovpnCipher(a0, false); p.fallback == "" {
			p.ignore(l)
		}
	case "auth":
		if d := ovpnDigest(a0); d != "" {
			p.common["auth"] = d
		} else {
			p.ignore(l)
		}

	case "comp-lzo":
		switch a0 {
		case "":
			p.lzo = "adaptive"
		case "yes", "no", "adaptive":
			p.lzo = a0
		default:
			p.ignore(l)
		}
	case "compress":
		switch a0 {
		case "":
			p.compress = "stub"
		case "stub", "stub-v2", "lz4", "lz4-v2":
			p.compress = a0
		case "lzo":
			// the core's name for this is comp-lzo yes: the same framing
			p.compress, p.lzo = "", "yes"
		case "migrate":
		default:
			p.ignore(l)
		}
	case "allow-compression":
		switch a0 {
		case "no", "asym", "yes":
			p.allowCompression = a0
		default:
			p.ignore(l)
		}

	case "remote-cert-tls":
		if a0 == "server" || a0 == "client" {
			p.tls["remote_certificate_tls"] = a0
		} else {
			p.ignore(l)
		}
	case "remote-cert-ku":
		var ku []any
		for _, a := range l.args {
			if _, err := strconv.ParseUint(a, 16, 32); err != nil {
				p.ignore(l)
				return
			}
			ku = append(ku, a)
		}
		if len(ku) > 0 {
			p.tls["remote_certificate_ku"] = ku
		}
	case "remote-cert-eku":
		switch eku := a0; {
		case eku == "serverAuth":
			p.tls["remote_certificate_eku"] = "TLS Web Server Authentication"
		case eku == "clientAuth":
			p.tls["remote_certificate_eku"] = "TLS Web Client Authentication"
		case eku == "TLS Web Server Authentication" || eku == "TLS Web Client Authentication" || ovpnIsOID(eku):
			p.tls["remote_certificate_eku"] = eku
		default:
			p.ignore(l)
		}
	case "ns-cert-type":
		if a0 == "server" || a0 == "client" {
			p.tls["ns_certificate_type"] = a0
		} else {
			p.ignore(l)
		}
	case "verify-x509-name":
		if a0 == "" {
			return
		}
		kind := l.arg(1)
		switch kind {
		case "":
			kind = "subject" // OpenVPN's default; the core's own is "name"
		case "subject", "name", "name-prefix":
		default:
			p.ignore(l)
			return
		}
		p.tls["server_name"] = a0
		p.tls["server_name_type"] = kind
	case "peer-fingerprint":
		p.fingerprints(l, l.args)
	case "tls-version-min", "tls-version-max":
		switch a0 {
		case "1.0", "1.1", "1.2", "1.3":
			p.tls[strings.ReplaceAll(strings.TrimPrefix(l.name, "tls-"), "-", "_")] = a0
		default:
			p.ignore(l)
		}
	case "tls-cipher":
		// suites the core does not know are left out (the DHE ones, which Go
		// has none of): one of them would stop the core from starting
		var suites []string
		for _, s := range strings.Split(a0, ":") {
			if ovpnKnownSuite(s) && !slices.Contains(suites, s) {
				suites = append(suites, s)
			}
		}
		if len(suites) == 0 {
			p.ignore(l)
			return
		}
		p.tls["cipher"] = strings.Join(suites, ":")
	case "tls-groups":
		var groups []string
		for _, g := range strings.Split(a0, ":") {
			if ovpnTLSGroups[strings.ToUpper(g)] && !slices.Contains(groups, g) {
				groups = append(groups, g)
			}
		}
		if len(groups) == 0 {
			p.ignore(l)
			return
		}
		p.tls["groups"] = strings.Join(groups, ":")
	case "tls-cert-profile":
		switch a0 {
		case "legacy", "preferred", "insecure", "suiteb":
			p.tls["certificate_profile"] = a0
		default:
			p.ignore(l)
		}

	case "reneg-sec":
		switch {
		case !ok0:
			p.ignore(l)
		case n0 == 0:
			p.tlsMode["renegotiate_disabled"] = true
			delete(p.tlsMode, "renegotiate_interval")
		default:
			p.tlsMode["renegotiate_interval"] = ovpnSeconds(n0)
			delete(p.tlsMode, "renegotiate_disabled")
		}
	case "reneg-bytes", "reneg-pkts":
		key := map[string]string{"reneg-bytes": "renegotiate_bytes", "reneg-pkts": "renegotiate_packets"}[l.name]
		if !ok0 {
			p.ignore(l)
		} else if n0 > 0 {
			p.tlsMode[key] = n0
		}
	case "tls-timeout", "hand-window":
		key := map[string]string{"tls-timeout": "tls_timeout", "hand-window": "handshake_window"}[l.name]
		if !ok0 || n0 == 0 {
			p.ignore(l)
		} else {
			p.tlsMode[key] = ovpnSeconds(n0)
		}
	case "ping":
		if ok0 && n0 > 0 {
			p.common["ping_interval"] = ovpnSeconds(n0)
		}
	case "ping-restart":
		p.pingRestart(n0, ok0)
	case "keepalive":
		if n1, ok1 := ovpnInt(l.arg(1)); ok0 && ok1 {
			if n0 > 0 {
				p.common["ping_interval"] = ovpnSeconds(n0)
			}
			p.pingRestart(n1, true)
		}
	case "mssfix":
		switch {
		case a0 == "":
			// the default, which is the core's too
		case !ok0:
			p.ignore(l)
		case n0 == 0:
			p.common["mss_fix_disabled"] = true
			delete(p.common, "mss_fix")
			delete(p.common, "mss_fix_mode")
		default:
			p.common["mss_fix"] = n0
			delete(p.common, "mss_fix_disabled")
			delete(p.common, "mss_fix_mode")
			if mode := l.arg(1); mode == "mtu" || mode == "fixed" {
				p.common["mss_fix_mode"] = mode
			}
		}
	case "fragment":
		// below 68 the core refuses it
		if ok0 && n0 >= 68 {
			p.fragment = n0
		} else if !ok0 || n0 != 0 {
			p.ignore(l)
		}
	case "tun-mtu":
		if ok0 && n0 > 0 {
			p.common["mtu"] = n0
		} else {
			p.ignore(l)
		}
	case "explicit-exit-notify":
		switch {
		case a0 == "":
			p.common["explicit_exit_notify"] = 1
		case ok0 && n0 > 0:
			p.common["explicit_exit_notify"] = n0
		case ok0:
			delete(p.common, "explicit_exit_notify")
		default:
			p.ignore(l)
		}
	case "replay-window":
		if !ok0 || n0 == 0 {
			p.ignore(l)
			return
		}
		p.common["replay_window"] = n0
		if t, ok := ovpnInt(l.arg(1)); ok && t > 0 {
			p.common["replay_window_time"] = ovpnSeconds(t)
		}
	case "topology":
		switch a0 {
		case "net30", "p2p", "subnet":
			p.common["topology"] = a0
		default:
			p.ignore(l)
		}
	case "ifconfig":
		p.ifconfig = l
	case "ifconfig-ipv6":
		p.ifconfig6 = l
	case "route-nopull":
		p.tlsMode["route_no_pull"] = true
	case "pull-filter":
		switch a0 {
		case "accept", "ignore", "reject":
			if l.arg(1) == "" {
				p.ignore(l)
				return
			}
			filters, _ := p.tlsMode["pull_filters"].([]any)
			p.tlsMode["pull_filters"] = append(filters, map[string]any{"action": a0, "text": l.arg(1)})
		default:
			p.ignore(l)
		}

	default:
		switch {
		case ovpnServerOnly[l.name]:
			p.server = true
		case ovpnPassed[l.name] || p.skip[l.name]:
		default:
			p.ignore(l)
		}
	}
}

// ovpnKnownSuite reports whether the core knows TLS cipher suite s, written
// with its OpenSSL name or its IANA name (with "-" or "_").
func ovpnKnownSuite(s string) bool {
	if _, ok := ovpnTLSSuites[s]; ok {
		return true
	}
	s = strings.ReplaceAll(s, "_", "-")
	for _, iana := range ovpnTLSSuites {
		if iana == s {
			return true
		}
	}
	return false
}

func ovpnIsOID(s string) bool {
	if !strings.Contains(s, ".") {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if _, err := strconv.ParseUint(part, 10, 31); err != nil {
			return false
		}
	}
	return true
}

func (p *ovpnProfile) pingRestart(n int, ok bool) {
	switch {
	case !ok:
	case n == 0:
		p.common["ping_restart_disabled"] = true
		delete(p.common, "ping_restart")
	default:
		p.common["ping_restart"] = ovpnSeconds(n)
		delete(p.common, "ping_restart_disabled")
	}
}

// fingerprints takes SHA-256 fingerprints of the server's certificate; the
// core wants them as 64 lower case hex digits.
func (p *ovpnProfile) fingerprints(l ovpnLine, values []string) {
	list, _ := p.tls["peer_fingerprint"].([]any)
	for _, v := range values {
		v = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(v), ":", ""))
		if v == "" {
			continue
		}
		if len(v) != 64 || strings.Trim(v, "0123456789abcdef") != "" {
			p.ignore(l)
			continue
		}
		if !slices.Contains(list, any(v)) {
			list = append(list, v)
		}
	}
	if len(list) > 0 {
		p.tls["peer_fingerprint"] = list
	}
}

// blockLine takes an inline block in.
func (p *ovpnProfile) blockLine(l ovpnLine) {
	switch {
	case ovpnMaterial[l.name]:
		if lines := ovpnPEM(l.block); len(lines) > 0 {
			p.inline[l.name] = lines
		}
	case l.name == "connection":
		// a server of its own, with its own proto and port
		first := len(p.remotes)
		p.inConn, p.connProto, p.connPort = true, "", 0
		for _, sub := range l.sub {
			p.line(sub)
		}
		for i := first; i < len(p.remotes); i++ {
			if p.remotes[i].proto == "" {
				p.remotes[i].proto = p.connProto
			}
			if p.remotes[i].port == 0 {
				p.remotes[i].port = p.connPort
			}
		}
		p.inConn = false
	case l.name == "auth-user-pass":
		// two lines: the username, then the password
		p.wantsLogin = true
		var lines []string
		for _, line := range l.block {
			if strings.TrimSpace(line) != "" {
				lines = append(lines, line)
			}
		}
		if len(lines) > 0 {
			p.username = strings.TrimSpace(lines[0])
		}
		if len(lines) > 1 {
			p.password = lines[1]
		}
	case l.name == "peer-fingerprint":
		p.fingerprints(l, l.block)
	case l.name == "pkcs12":
		p.unsupported = l.name
	case l.name == "dh", l.name == "http-proxy-user-pass":
		// dh is the server's; the proxy's login goes with http-proxy, which is told
	default:
		p.ignore(l)
	}
}

func (p *ovpnProfile) missing(what string) error {
	return fmt.Errorf(i18n.T("OpenVPN 配置缺少 %s"), what)
}

// build makes the endpoint options of what was collected.
func (p *ovpnProfile) build() (*OVPN, error) {
	static := len(p.inline["secret"]) > 0 || p.files["secret"] != ""
	switch {
	case p.server:
		return nil, errors.New(i18n.T("这是 OpenVPN 服务端配置"))
	case p.passive || len(p.remotes) == 0 && len(p.common)+len(p.tls)+len(p.inline)+len(p.files) == 0:
		return nil, errors.New(i18n.T("不是 OpenVPN 客户端配置"))
	case len(p.remotes) == 0:
		return nil, errors.New(i18n.T("缺少服务器地址"))
	case p.unsupported != "":
		return nil, fmt.Errorf(i18n.T("OpenVPN 配置用了不支持的 %s"), p.unsupported)
	}
	for _, line := range p.inline["key"] {
		// the core has nowhere to take the key's password from
		if strings.Contains(line, "ENCRYPTED") {
			return nil, fmt.Errorf(i18n.T("OpenVPN 配置用了不支持的 %s"), i18n.T("带密码的私钥"))
		}
	}
	has := func(kind string) bool { return len(p.inline[kind]) > 0 || p.files[kind] != "" }
	if kind := p.badMaterial(static); kind != "" {
		return nil, fmt.Errorf(i18n.T("OpenVPN 配置里的 %s 无效"), kind)
	}
	if !static {
		if !has("ca") && p.tls["peer_fingerprint"] == nil {
			return nil, p.missing("ca")
		}
		if has("cert") != has("key") {
			if has("cert") {
				return nil, p.missing("key")
			}
			return nil, p.missing("cert")
		}
	}

	ob := map[string]any{"type": "openvpn-client"}
	proto := p.proto
	if proto == "" {
		proto = "udp"
	}
	port := p.port
	if port == 0 {
		port = 1194
	}
	tcp := false
	for i := range p.remotes {
		r := &p.remotes[i]
		if r.proto == "" {
			r.proto = proto
		}
		if r.port == 0 {
			r.port = port
		}
		tcp = tcp || strings.HasPrefix(r.proto, "tcp")
	}
	if len(p.remotes) == 1 {
		// one server is written as every other node's, so that what reads
		// "server" of a node (its DNS, its adapter) finds it
		r := p.remotes[0]
		ob["server"], ob["server_port"], ob["network"] = r.host, r.port, r.proto
	} else {
		servers := make([]any, 0, len(p.remotes))
		for _, r := range p.remotes {
			s := map[string]any{"server": r.host, "server_port": r.port}
			if r.proto != proto {
				s["network"] = r.proto
			}
			servers = append(servers, s)
		}
		ob["servers"], ob["network"] = servers, proto
		if p.random {
			ob["remote_random"] = true
		}
	}

	for k, v := range p.common {
		ob[k] = v
	}
	if p.fragment > 0 {
		// OpenVPN itself has it for UDP only, and the core refuses it with a TCP server
		if tcp {
			p.ignore(ovpnLine{name: "fragment", args: []string{strconv.Itoa(p.fragment)}})
		} else {
			ob["fragment"] = p.fragment
		}
	}
	if p.compress != "" {
		ob["compression"] = p.compress
	}
	if p.lzo != "" {
		ob["compression_lzo"] = p.lzo
	}
	if p.allowCompression != "" {
		// "no" next to a real compression stops the core from starting
		real := p.lzo == "yes" || p.lzo == "adaptive" || p.compress == "lz4" || p.compress == "lz4-v2"
		if p.allowCompression == "no" && real {
			p.ignore(ovpnLine{name: "allow-compression", args: []string{"no"}})
		} else {
			ob["allow_compression"] = p.allowCompression
		}
	}

	if static {
		if err := p.buildStatic(ob); err != nil {
			return nil, err
		}
	} else {
		p.buildTLS(ob)
	}

	out := &OVPN{Node: &Node{Outbound: ob}, Ignored: p.ignored}
	if !static {
		out.NeedsLogin = p.wantsLogin && (p.username == "" || p.password == "")
	}
	for _, kind := range p.fileOrder {
		if len(p.inline[kind]) == 0 {
			out.Files = append(out.Files, p.files[kind])
		}
	}
	return out, nil
}

// badMaterial names the first key or certificate held in the profile that
// the core cannot load, "" when it can load them all. The core reads them
// when it starts, and one it cannot read stops it: every node with it, not
// this one alone. The checks are those of sing-openvpn (loadCertPool,
// loadOptionalClientCertificate, loadStaticKeyMaterialFromSource,
// loadTLSCryptV2ClientKey).
func (p *ovpnProfile) badMaterial(static bool) string {
	join := func(lines []string) []byte { return []byte(strings.Join(lines, "\n")) }
	if static {
		if key := p.inline["secret"]; len(key) > 0 && !ovpnStaticKey(key) {
			return "secret"
		}
		return ""
	}
	if ca := p.inline["ca"]; len(ca) > 0 && ovpnCertificates(join(ca)) == nil {
		return "ca"
	}
	if cert := p.inline["cert"]; len(cert) > 0 {
		chain := join(append(slices.Clone(cert), p.inline["extra-certs"]...))
		certificates := ovpnCertificates(chain)
		if certificates == nil {
			return "cert"
		}
		profile, _ := p.tls["certificate_profile"].(string)
		for _, c := range certificates {
			if !ovpnProfileAllows(c, profile) {
				return "cert"
			}
		}
		if key := p.inline["key"]; len(key) > 0 {
			// unreadable, or not this certificate's
			if _, err := tls.X509KeyPair(chain, join(key)); err != nil {
				return "key"
			}
		}
	}
	// the one that is used, see buildTLS
	switch {
	case len(p.inline["tls-crypt-v2"]) > 0:
		block, _ := pem.Decode(join(p.inline["tls-crypt-v2"]))
		if block == nil || block.Type != "OpenVPN tls-crypt-v2 client key" || len(block.Bytes) <= 256 {
			return "tls-crypt-v2"
		}
	case len(p.inline["tls-crypt"]) > 0:
		if !ovpnStaticKey(p.inline["tls-crypt"]) {
			return "tls-crypt"
		}
	case len(p.inline["tls-auth"]) > 0:
		if !ovpnStaticKey(p.inline["tls-auth"]) {
			return "tls-auth"
		}
	}
	return ""
}

// ovpnCertificates reads the certificates of a PEM bundle; nil when there is
// none or one of them cannot be read.
func ovpnCertificates(bundle []byte) []*x509.Certificate {
	var out []*x509.Certificate
	for {
		var block *pem.Block
		block, bundle = pem.Decode(bundle)
		if block == nil {
			return out
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil
		}
		out = append(out, c)
	}
}

// ovpnProfileAllows reports whether the core takes c as (part of) the
// client's certificate under a tls-cert-profile ("" is "legacy").
func ovpnProfileAllows(c *x509.Certificate, profile string) bool {
	switch profile {
	case "insecure":
		return true
	case "suiteb":
		key, ok := c.PublicKey.(*ecdsa.PublicKey)
		if !ok || (key.Curve.Params().BitSize != 256 && key.Curve.Params().BitSize != 384) {
			return false
		}
		return c.SignatureAlgorithm == x509.ECDSAWithSHA256 || c.SignatureAlgorithm == x509.ECDSAWithSHA384
	}
	preferred := profile == "preferred"
	if key, ok := c.PublicKey.(*rsa.PublicKey); ok {
		if bits := key.N.BitLen(); bits < 1024 || (preferred && bits < 2048) {
			return false
		}
	}
	switch c.SignatureAlgorithm {
	case x509.MD2WithRSA, x509.MD5WithRSA:
		return false
	case x509.SHA1WithRSA, x509.DSAWithSHA1, x509.ECDSAWithSHA1:
		return !preferred
	}
	return true
}

// ovpnStaticKey reports whether lines are an OpenVPN static key: 256 bytes
// in hex, in their frame or without it.
func ovpnStaticKey(lines []string) bool {
	const begin, end = "-----BEGIN OpenVPN Static key V1-----", "-----END OpenVPN Static key V1-----"
	if len(lines) > 0 && lines[0] == begin {
		if len(lines) < 2 || lines[len(lines)-1] != end {
			return false
		}
		lines = lines[1 : len(lines)-1]
	}
	key, err := hex.DecodeString(strings.Join(strings.Fields(strings.Join(lines, " ")), ""))
	return err == nil && len(key) == 256
}

// ovpnDirection is the core's name of a key direction.
func ovpnDirection(d string) string {
	switch d {
	case "0":
		return "server"
	case "1":
		return "client"
	}
	return ""
}

func (p *ovpnProfile) buildTLS(ob map[string]any) {
	for k, v := range p.tlsMode {
		ob[k] = v
	}
	if p.ifconfig.name != "" {
		p.ignore(p.ifconfig) // the server gives the addresses
	}
	if p.ifconfig6.name != "" {
		p.ignore(p.ifconfig6)
	}

	// The core refuses "cipher" with TLS. As OpenVPN 2.5 does, the cipher is
	// used when the server names none (data_ciphers_fallback) and is one of
	// those offered to it: a server older than 2.4 says which cipher it uses
	// and takes no other.
	ciphers, fallback := p.dataCiphers, p.fallback
	if p.cipher != "" {
		c := ovpnCipher(p.cipher, false)
		if fallback == "" {
			fallback = c
		}
		offered := ciphers
		if len(offered) == 0 {
			offered = ovpnDefaultCiphers
		}
		if !slices.Contains(offered, c) {
			ciphers = append(slices.Clone(offered), c)
		}
	}
	if len(ciphers) > 0 {
		ob["data_ciphers"] = ovpnAnyList(ciphers)
	}
	if fallback != "" {
		ob["data_ciphers_fallback"] = fallback
	}

	if p.wantsLogin {
		if p.username != "" {
			ob["username"] = p.username
		}
		if p.password != "" {
			ob["password"] = p.password
		}
	}

	tls := p.tls
	if ca := p.inline["ca"]; len(ca) > 0 {
		tls["certificate"] = ovpnAnyList(ca)
	}
	if cert := p.inline["cert"]; len(cert) > 0 {
		// the certificates between the client's and the CA go after it
		tls["client_certificate"] = ovpnAnyList(append(slices.Clone(cert), p.inline["extra-certs"]...))
	}
	if key := p.inline["key"]; len(key) > 0 {
		tls["client_key"] = ovpnAnyList(key)
	}
	// Without remote-cert-tls OpenVPN does not look at what the server's
	// certificate is for; the core does unless told not to. A profile that
	// connects with OpenVPN has to connect here.
	if tls["remote_certificate_tls"] == nil {
		if tls["remote_certificate_eku"] == nil {
			tls["remote_certificate_tls"] = "none"
		}
	} else if eku, both := tls["remote_certificate_eku"]; both {
		// the core takes one of the two
		delete(tls, "remote_certificate_eku")
		p.ignore(ovpnLine{name: "remote-cert-eku", args: []string{fmt.Sprint(eku)}})
	}
	for _, wrap := range []struct{ kind, name string }{
		{"tls-crypt-v2", "tls_crypt_v2"}, {"tls-crypt", "tls_crypt"}, {"tls-auth", "tls_auth"},
	} {
		key := p.inline[wrap.kind]
		if len(key) == 0 {
			continue
		}
		cw := map[string]any{"type": wrap.name, "key": ovpnAnyList(key)}
		if d := ovpnDirection(p.direction); d != "" && wrap.kind == "tls-auth" {
			cw["direction"] = d
		}
		tls["control_wrap"] = cw
		break
	}
	ob["tls"] = tls
}

func (p *ovpnProfile) buildStatic(ob map[string]any) error {
	ob["mode"] = "static_key"
	if key := p.inline["secret"]; len(key) > 0 {
		ob["static_key"] = ovpnAnyList(key)
	}
	if d := ovpnDirection(p.direction); d != "" {
		ob["key_direction"] = d
	}
	// BF-CBC is what OpenVPN uses with a static key when no cipher is named
	cipher := "BF-CBC"
	if p.cipher != "" {
		if cipher = ovpnCipher(p.cipher, true); cipher == "" {
			return fmt.Errorf(i18n.T("OpenVPN 配置用了不支持的 %s"), "cipher "+p.cipher)
		}
	}
	ob["cipher"] = cipher

	// With a static key nothing is pushed: the addresses of the two ends are
	// in the profile, "ifconfig <this end> <the other end>".
	var addresses []any
	local, errLocal := netip.ParseAddr(p.ifconfig.arg(0))
	peer, errPeer := netip.ParseAddr(p.ifconfig.arg(1))
	if errLocal == nil && errPeer == nil && local.Is4() && peer.Is4() && !strings.HasPrefix(p.ifconfig.arg(1), "255.") {
		addresses = append(addresses, netip.PrefixFrom(local, 32).String())
		ob["peer_address"] = peer.String()
	}
	local6, errLocal6 := netip.ParsePrefix(p.ifconfig6.arg(0))
	peer6, errPeer6 := netip.ParseAddr(p.ifconfig6.arg(1))
	if errLocal6 == nil && errPeer6 == nil && local6.Addr().Is6() && peer6.Is6() {
		addresses = append(addresses, local6.String())
		ob["peer_address_ipv6"] = peer6.String()
	}
	if len(addresses) == 0 {
		return p.missing("ifconfig")
	}
	ob["address"] = addresses
	return nil
}
