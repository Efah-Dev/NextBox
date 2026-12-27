package link

import (
	"errors"
	"fmt"
	"math"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

// The way back from a node to a profile. A node keeps the endpoint options
// ParseOVPN made, not the text they were made of, so the profile is written
// anew from them: one directive for each option ParseOVPN reads one from,
// keys and certificates as inline blocks. Read again, the profile gives the
// same options.

// ovpnOwnFields are the options that say how this program runs the tunnel,
// not what the tunnel is: NextBox's own, the dialer's, the adapter's. A
// profile has no place for them and nothing is lost without them.
var ovpnOwnFields = map[string]bool{
	"tag": true, ViaKey: true, "on_demand": true,
	"detour": true, "bind_interface": true, "inet4_bind_address": true, "inet6_bind_address": true,
	"bind_address_no_port": true, "protect_path": true, "routing_mark": true, "reuse_addr": true,
	"netns": true, "connect_timeout": true, "tcp_fast_open": true, "tcp_multi_path": true,
	"disable_tcp_keep_alive": true, "tcp_keep_alive": true, "tcp_keep_alive_interval": true,
	"udp_fragment": true, "domain_resolver": true, "domain_strategy": true,
	"network_strategy": true, "network_type": true, "fallback_network_type": true, "fallback_delay": true,
	"system": true, "name": true, "udp_mapping": true, "udp_filtering": true, "udp_nat_max": true,
	"udp_timeout": true,
}

// ExportOVPN writes a node made from an OpenVPN profile back as a profile
// (.ovpn) other OpenVPN clients read. lost names what the node holds that a
// profile cannot say (empty when nothing).
func ExportOVPN(outbound map[string]any) (text string, lost []string, err error) {
	if str(outbound, "type") != "openvpn-client" {
		return "", nil, errors.New(i18n.T("不是 OpenVPN 节点"))
	}
	o := ovpnTake(outbound)
	delete(o, "type")
	for k := range ovpnOwnFields {
		delete(o, k)
	}
	f := &ovpnFile{}

	static := false
	switch o.text("mode") {
	case "", "tls":
	case "static_key":
		static = true
	default:
		f.lost = append(f.lost, "mode")
	}
	if !static {
		// "client" is pull and tls-client, and OpenVPN takes neither next to
		// a static key
		f.add("client")
	}
	f.add("dev", "tun")
	// the core dials from any port; without this OpenVPN binds 1194 here,
	// which a second tunnel finds taken
	f.add("nobind")
	if err := f.remotes(o); err != nil {
		return "", nil, err
	}
	if static {
		err = f.static(o)
	} else {
		err = f.tls(o)
	}
	if err != nil {
		return "", nil, err
	}
	f.common(o)

	lost = append(f.lost, o.rest("")...)
	slices.Sort(lost)
	lost = slices.Compact(lost)
	return strings.Join(append(f.lines, f.blocks...), "\n") + "\n", lost, nil
}

// ovpnFile is a profile being written: its directives, the inline blocks
// that go after them, and the names of what found no place in either.
type ovpnFile struct {
	lines, blocks []string
	lost          []string
}

// add writes one directive: its name, then its arguments.
func (f *ovpnFile) add(words ...string) {
	for i, w := range words {
		words[i] = ovpnWord(w)
	}
	f.lines = append(f.lines, strings.Join(words, " "))
}

func (f *ovpnFile) block(name string, lines []string) {
	f.blocks = append(f.blocks, "<"+name+">")
	f.blocks = append(f.blocks, lines...)
	f.blocks = append(f.blocks, "</"+name+">")
}

// ovpnWord is a word as ovpnFields (and OpenVPN) reads it back: in quotes
// when it would not be one word otherwise.
func ovpnWord(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"'\\#;") {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func ovpnCount(n int64) string { return strconv.FormatInt(n, 10) }

// text, number and seconds write a directive with the value of field, when
// the node holds one.
func (f *ovpnFile) text(o ovpnOptions, field, directive string) {
	if v := o.text(field); v != "" {
		f.add(directive, v)
	}
}

func (f *ovpnFile) number(o ovpnOptions, field, directive string) {
	if n := o.number(field); n > 0 {
		f.add(directive, ovpnCount(n))
	}
}

func (f *ovpnFile) seconds(o ovpnOptions, field, directive string) {
	if n := o.seconds(field); n > 0 {
		f.add(directive, ovpnCount(n))
	}
}

// proto takes the transport of o as a profile names it, fallback when o
// names none. prefix is where o is, for lost.
func (f *ovpnFile) proto(o ovpnOptions, prefix, fallback string) string {
	name := o.text("network")
	if name == "" {
		return fallback
	}
	proto, ok := ovpnProto(name)
	if !ok {
		f.lost = append(f.lost, prefix+"network")
		return fallback
	}
	if strings.HasPrefix(proto, "tcp") {
		// plain "tcp" does not say which end this is, and without "client"
		// OpenVPN refuses it
		proto += "-client"
	}
	return proto
}

// direction writes key-direction: a profile numbers the two ends, the
// server's is 0.
func (f *ovpnFile) direction(o ovpnOptions, prefix, field string) {
	switch o.text(field) {
	case "":
	case "server":
		f.add("key-direction", "0")
	case "client":
		f.add("key-direction", "1")
	default:
		f.lost = append(f.lost, prefix+field)
	}
}

// remotes writes the servers. Each has its port and transport on its own
// line, so that no line depends on another.
func (f *ovpnFile) remotes(o ovpnOptions) error {
	port := func(s ovpnOptions) string {
		if n := s.number("server_port"); n > 0 {
			return ovpnCount(n)
		}
		return "1194"
	}
	proto := f.proto(o, "", "udp")
	random := o.flag("remote_random") // of no meaning with one server
	servers := o.objects("servers")
	if len(servers) == 0 {
		host := o.text("server")
		if host == "" {
			return errors.New(i18n.T("缺少服务器地址"))
		}
		f.add("remote", host, port(o), proto)
		return nil
	}
	// ParseOVPN keeps the profile's own transport next to the servers'
	f.add("proto", proto)
	for _, server := range servers {
		s := ovpnTake(server)
		host := s.text("server")
		if host == "" {
			return errors.New(i18n.T("缺少服务器地址"))
		}
		f.add("remote", host, port(s), f.proto(s, "servers.", proto))
		f.lost = append(f.lost, s.rest("servers.")...)
	}
	if random {
		f.add("remote-random")
	}
	return nil
}

func ovpnLacks(what string) error {
	return fmt.Errorf(i18n.T("OpenVPN 配置缺少 %s"), what)
}

// tls writes what a TLS session has: the certificates, how the server's is
// checked, the data ciphers, the login.
func (f *ovpnFile) tls(o ovpnOptions) error {
	t := ovpnTake(o.object("tls"))
	ca, cert, key := t.lines("certificate"), t.lines("client_certificate"), t.lines("client_key")
	prints := t.list("peer_fingerprint")
	// a profile without these is one neither ParseOVPN nor OpenVPN takes
	switch {
	case len(ca) == 0 && len(prints) == 0:
		return ovpnLacks("ca")
	case len(cert) > 0 && len(key) == 0:
		return ovpnLacks("key")
	case len(key) > 0 && len(cert) == 0:
		return ovpnLacks("cert")
	}
	if len(ca) > 0 {
		f.block("ca", ca)
	}
	if len(cert) > 0 {
		// the client's own certificate, then those between it and the CA
		own := slices.IndexFunc(cert, func(line string) bool { return strings.HasPrefix(line, "-----END ") }) + 1
		if own == 0 || own == len(cert) {
			f.block("cert", cert)
		} else {
			f.block("cert", cert[:own])
			f.block("extra-certs", cert[own:])
		}
		f.block("key", key)
	}

	ciphers := o.list("data_ciphers")
	if len(ciphers) > 0 {
		f.add("data-ciphers", strings.Join(ciphers, ":"))
	}
	if fallback := o.text("data_ciphers_fallback"); fallback != "" {
		f.add("data-ciphers-fallback", fallback)
		// "cipher" says the same to a client that does not know the line
		// above. Left out where ParseOVPN would read more from it: a cipher
		// that is not among those offered is added to them.
		offered := ciphers
		if len(offered) == 0 {
			offered = ovpnDefaultCiphers
		}
		if slices.Contains(offered, fallback) {
			f.add("cipher", fallback)
		}
	}

	switch usage := t.text("remote_certificate_tls"); {
	case usage == "none":
		// what ParseOVPN makes of a profile that says nothing
	case usage != "":
		f.add("remote-cert-tls", usage)
	case t["remote_certificate_tls"] == nil && t["remote_certificate_eku"] == nil:
		// the core then checks that the certificate is a server's, which
		// OpenVPN does when told to only
		f.add("remote-cert-tls", "server")
	}
	if ku := t.list("remote_certificate_ku"); len(ku) > 0 {
		f.add(append([]string{"remote-cert-ku"}, ku...)...)
	}
	f.text(t, "remote_certificate_eku", "remote-cert-eku")
	f.text(t, "ns_certificate_type", "ns-cert-type")
	if name := t.text("server_name"); name != "" {
		kind := t.text("server_name_type")
		if kind == "" {
			kind = "name" // the core's own; OpenVPN's is "subject"
		}
		f.add("verify-x509-name", name, kind)
	}
	for _, fp := range prints {
		fp = strings.ToLower(strings.ReplaceAll(fp, ":", ""))
		if len(fp) != 64 || strings.Trim(fp, "0123456789abcdef") != "" {
			f.lost = append(f.lost, "tls.peer_fingerprint")
			continue
		}
		// OpenVPN reads it byte by byte, a colon between two
		bytes := make([]string, 0, 32)
		for ; fp != ""; fp = fp[2:] {
			bytes = append(bytes, fp[:2])
		}
		f.add("peer-fingerprint", strings.Join(bytes, ":"))
	}
	f.text(t, "version_min", "tls-version-min")
	f.text(t, "version_max", "tls-version-max")
	f.text(t, "cipher", "tls-cipher")
	f.text(t, "groups", "tls-groups")
	f.text(t, "certificate_profile", "tls-cert-profile")

	if wrap := ovpnTake(t.object("control_wrap")); len(wrap) > 0 {
		name := map[string]string{"tls_auth": "tls-auth", "tls_crypt": "tls-crypt", "tls_crypt_v2": "tls-crypt-v2"}[wrap.text("type")]
		if key := wrap.lines("key"); name == "" || len(key) == 0 {
			f.lost = append(f.lost, "tls.control_wrap")
		} else {
			f.block(name, key)
			if name == "tls-auth" {
				// the other two have no direction
				f.direction(wrap, "tls.control_wrap.", "direction")
			}
			f.lost = append(f.lost, wrap.rest("tls.control_wrap.")...)
		}
	}
	f.lost = append(f.lost, t.rest("tls.")...)

	f.text(o, "auth_retry", "auth-retry")
	interval := o.seconds("renegotiate_interval")
	switch {
	case o.flag("renegotiate_disabled"):
		f.add("reneg-sec", "0")
	case interval > 0:
		f.add("reneg-sec", ovpnCount(interval))
	}
	f.number(o, "renegotiate_bytes", "reneg-bytes")
	f.number(o, "renegotiate_packets", "reneg-pkts")
	f.seconds(o, "tls_timeout", "tls-timeout")
	f.seconds(o, "handshake_window", "hand-window")
	if o.flag("route_no_pull") {
		f.add("route-nopull")
	}
	for _, filter := range o.objects("pull_filters") {
		p := ovpnTake(filter)
		if action, text := p.text("action"), p.text("text"); action != "" && text != "" {
			f.add("pull-filter", action, text)
		} else {
			f.lost = append(f.lost, "pull_filters")
		}
		f.lost = append(f.lost, p.rest("pull_filters.")...)
	}

	// The login is a block of two lines, the username's and the password's.
	// What does not fit on its line stays in the node (and is lost), and the
	// profile asks for the login instead.
	fits := func(s string) bool { return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n") }
	user, _ := o["username"].(string)
	password, _ := o["password"].(string)
	if fits(user) {
		login := []string{user}
		delete(o, "username")
		if fits(password) {
			login = append(login, password)
			delete(o, "password")
		}
		f.block("auth-user-pass", login)
	} else if o["username"] != nil || o["password"] != nil {
		f.add("auth-user-pass")
	}
	return nil
}

// static writes what a tunnel with a static key has: the key, its cipher
// and the addresses of the two ends, which no server gives it.
func (f *ovpnFile) static(o ovpnOptions) error {
	key := o.lines("static_key")
	if len(key) == 0 {
		return ovpnLacks("secret")
	}
	f.block("secret", key)
	f.direction(o, "", "key_direction")

	// "ifconfig <this end> <the other end>", once for each family
	addresses := o.list("address")
	written := 0
	for _, a := range addresses {
		p, err := netip.ParsePrefix(a)
		switch {
		case err != nil:
		case p.Addr().Is4() && p.Bits() == 32:
			if peer := o.text("peer_address"); peer != "" {
				f.add("ifconfig", p.Addr().String(), peer)
				written++
			}
		case p.Addr().Is6():
			if peer := o.text("peer_address_ipv6"); peer != "" {
				f.add("ifconfig-ipv6", p.String(), peer)
				written++
			}
		}
	}
	if written == 0 {
		return ovpnLacks("ifconfig")
	}
	if written < len(addresses) {
		f.lost = append(f.lost, "address")
	}
	f.text(o, "cipher", "cipher")
	return nil
}

// common writes the options of both modes.
func (f *ovpnFile) common(o ovpnOptions) {
	f.text(o, "auth", "auth")
	// "none" and its other names are the core's for no compression at all
	switch c := o.text("compression"); c {
	case "", "none", "no", "disabled", "off":
	case "stub", "stub-v2", "lz4", "lz4-v2":
		f.add("compress", c)
	default:
		f.lost = append(f.lost, "compression")
	}
	switch c := o.text("compression_lzo"); c {
	case "", "none", "disabled", "off":
	case "adaptive":
		f.add("comp-lzo")
	case "yes", "no", "asym":
		f.add("comp-lzo", c)
	default:
		f.lost = append(f.lost, "compression_lzo")
	}
	f.text(o, "allow_compression", "allow-compression")

	f.seconds(o, "ping_interval", "ping")
	restart := o.seconds("ping_restart")
	switch {
	case o.flag("ping_restart_disabled"):
		f.add("ping-restart", "0")
	case restart > 0:
		f.add("ping-restart", ovpnCount(restart))
	}

	f.number(o, "mtu", "tun-mtu")
	size, mode := o.number("mss_fix"), ""
	if size > 0 {
		mode = o.text("mss_fix_mode")
	}
	switch {
	case o.flag("mss_fix_disabled"):
		f.add("mssfix", "0")
	case mode != "":
		f.add("mssfix", ovpnCount(size), mode)
	case size > 0:
		f.add("mssfix", ovpnCount(size))
	}
	f.number(o, "fragment", "fragment")
	f.number(o, "explicit_exit_notify", "explicit-exit-notify")
	if n := o.number("replay_window"); n > 0 {
		words := []string{"replay-window", ovpnCount(n)}
		if t := o.seconds("replay_window_time"); t > 0 {
			words = append(words, ovpnCount(t))
		}
		f.add(words...)
	}
	f.text(o, "topology", "topology")
}

// ovpnOptions are the fields of an options object not written yet. A getter
// takes a field out when it holds what was asked for; what is left at the
// end is what the profile has no word for.
type ovpnOptions map[string]any

// ovpnTake copies m without the fields that say nothing, which JSON leaves
// out.
func ovpnTake(m map[string]any) ovpnOptions {
	o := make(ovpnOptions, len(m))
	for k, v := range m {
		empty := false
		switch v := v.(type) {
		case nil:
			empty = true
		case string:
			empty = v == ""
		case bool:
			empty = !v
		case int:
			empty = v == 0
		case int64:
			empty = v == 0
		case float64:
			empty = v == 0
		case []any:
			empty = len(v) == 0
		case []string:
			empty = len(v) == 0
		case []map[string]any:
			empty = len(v) == 0
		case map[string]any:
			empty = len(v) == 0
		}
		if !empty {
			o[k] = v
		}
	}
	return o
}

// text takes a text that fits on a line.
func (o ovpnOptions) text(k string) string {
	s, ok := o[k].(string)
	if !ok || strings.ContainsAny(s, "\r\n") {
		return ""
	}
	delete(o, k)
	return s
}

// number takes a count above zero; JSON gives it as a float64.
func (o ovpnOptions) number(k string) int64 {
	var n int64
	switch v := o[k].(type) {
	case int:
		n = int64(v)
	case int64:
		n = v
	case float64:
		if v == math.Trunc(v) && v < 1<<63 {
			n = int64(v)
		}
	}
	if n <= 0 {
		return 0
	}
	delete(o, k)
	return n
}

func (o ovpnOptions) flag(k string) bool {
	b, _ := o[k].(bool)
	if b {
		delete(o, k)
	}
	return b
}

// seconds takes a time ("90s", "1m30s") as the whole seconds a profile
// counts in.
func (o ovpnOptions) seconds(k string) int64 {
	s, _ := o[k].(string)
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 || d%time.Second != 0 {
		return 0
	}
	delete(o, k)
	return int64(d / time.Second)
}

// texts reads a list of texts without taking it; one text is a list of one.
func (o ovpnOptions) texts(k string) []string {
	switch v := o[k].(type) {
	case string:
		return []string{v}
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			s, ok := x.(string)
			if !ok {
				return nil
			}
			out = append(out, s)
		}
		return out
	}
	return nil
}

// list takes a list of texts that each fit on a line.
func (o ovpnOptions) list(k string) []string {
	out := o.texts(k)
	if out == nil || slices.ContainsFunc(out, func(s string) bool { return strings.ContainsAny(s, "\r\n") }) {
		return nil
	}
	delete(o, k)
	return out
}

// lines takes a key or certificates as the lines of a file, also when the
// node holds them as one text.
func (o ovpnOptions) lines(k string) []string {
	var out []string
	for _, text := range o.texts(k) {
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
	}
	if out != nil {
		delete(o, k)
	}
	return out
}

func (o ovpnOptions) object(k string) map[string]any {
	m, ok := o[k].(map[string]any)
	if ok {
		delete(o, k)
	}
	return m
}

// objects takes a list of objects.
func (o ovpnOptions) objects(k string) []map[string]any {
	var out []map[string]any
	switch v := o[k].(type) {
	case []map[string]any:
		out = v
	case []any:
		for _, x := range v {
			m, ok := x.(map[string]any)
			if !ok {
				return nil
			}
			out = append(out, m)
		}
	}
	if out != nil {
		delete(o, k)
	}
	return out
}

// rest names the fields nothing took, prefix in front.
func (o ovpnOptions) rest(prefix string) []string {
	var names []string
	for k := range o {
		names = append(names, prefix+k)
	}
	return names
}
