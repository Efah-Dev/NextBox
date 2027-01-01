package link

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
)

// AmneziaWG is WireGuard with its packets disguised (3.1.1, NextBox-core's
// `amnezia` on the WireGuard endpoint): junk packets before a handshake (jc,
// jmin, jmax), random bytes in front of the four kinds of message (s1–s4),
// other numbers for their types (h1–h4), and signature packets (i1–i5).
//
// A node's settings are checked here, when it comes in, by the rules the core
// checks them by: an endpoint the core refuses would keep the whole core from
// starting, with every other node in it.

// the limits of the core (transport/amneziawg in NextBox-core)
const (
	awgMaxJunk    = 128
	awgMaxPacket  = 1280
	awgMaxPadding = 1024
)

var (
	awgCounts  = []string{"jc", "jmin", "jmax"}
	awgPadding = []string{"s1", "s2", "s3", "s4"}
	awgHeaders = []string{"h1", "h2", "h3", "h4"}
	awgPackets = []string{"i1", "i2", "i3", "i4", "i5"}
	// what AmneziaWG 3 added (NextBox-core has them after 1.0.5): the names a
	// configuration file, a sing-box endpoint and a Clash node may use
	awgProtection = []string{"headerprotectionkey", "header_protection_key", "header-protection-key"}
	awgTrailers   = []string{"randomtrailers", "random_trailers", "random-trailers"}
	awgContent    = []string{"contentpaddingaddition", "content_padding_addition", "content-padding-addition"}
	awgRelayKey   = []string{"relaykey", "relay_key", "relay-key"}
	awgRelayPath  = []string{"relaypath", "relay_path", "relay-path"}
)

// awgNonce is what every padding must hold when the headers are encrypted
// (the core reads the nonce from a packet's first bytes).
const awgNonce = 12

// awgKey reads a key of AmneziaWG 3 as the core does: 32 bytes in
// hexadecimal or in Base64. none: all zeros, which stands for no key.
func awgKey(v string) (none, ok bool) {
	var key []byte
	var err error
	if len(v) == 64 {
		key, err = hex.DecodeString(v)
	} else if key, err = base64.StdEncoding.DecodeString(v); err != nil {
		key, err = base64.RawStdEncoding.DecodeString(v)
	}
	if err != nil || len(key) != 32 {
		return false, false
	}
	return [32]byte(key) == [32]byte{}, true
}

func awgBad(key string) error {
	return fmt.Errorf(i18n.T("AmneziaWG 的 %s 不正确"), strings.ToUpper(key[:1])+key[1:])
}

// awgHeader reads one of h1–h4, a number or a range "from-to".
func awgHeader(v string) (low, high uint64, ok bool) {
	from, to, ranged := strings.Cut(v, "-")
	low, err := strconv.ParseUint(strings.TrimSpace(from), 10, 32)
	if err != nil {
		return 0, 0, false
	}
	high = low
	if ranged {
		if high, err = strconv.ParseUint(strings.TrimSpace(to), 10, 32); err != nil || high < low {
			return 0, 0, false
		}
	}
	return low, high, true
}

// awgSignature checks a signature packet (a row of tags) as the core reads
// it (transport/amneziawg ParseSignature, which follows AmneziaWG's own
// reader: what is between the tags and a tag's further values are passed
// over). It gives the packet's length: 0 is a text that makes no packet.
func awgSignature(spec string) (size int, ok bool) {
	rest := spec
	for {
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			return size, true
		}
		end := strings.IndexByte(rest[start:], '>')
		if end < 0 {
			return 0, false
		}
		f := strings.Fields(rest[start+1 : start+end])
		rest = rest[start+end+1:]
		if len(f) == 0 {
			return 0, false
		}
		arg := ""
		if len(f) > 1 {
			arg = f[1]
		}
		n := 0
		switch f[0] {
		case "b":
			b, err := hex.DecodeString(strings.TrimPrefix(strings.TrimPrefix(arg, "0x"), "0X"))
			if err != nil || len(b) == 0 {
				return 0, false
			}
			n = len(b)
		case "r", "rc", "rd", "dz":
			var err error
			if n, err = strconv.Atoi(arg); err != nil || n < 0 {
				return 0, false
			}
		case "t":
			n = 4
		case "c":
			n = 8
		case "d", "ds", "wt", "wr": // (data there is none of, and AmneziaWG 1.5's waiting: nothing is sent)
		default:
			return 0, false
		}
		if n > awgMaxPacket-size {
			return 0, false
		}
		size += n
	}
}

// amneziaOptions makes the `amnezia` object of a WireGuard endpoint from
// AmneziaWG's settings, read by name (in lower case) with get. nil when they
// change nothing: such a node is plain WireGuard.
func amneziaOptions(get func(key string) string) (map[string]any, error) {
	out := map[string]any{}
	first := func(keys []string) string {
		for _, key := range keys {
			if v := strings.TrimSpace(get(key)); v != "" {
				return v
			}
		}
		return ""
	}
	number := func(key string, most int) (int, error) {
		v := strings.TrimSpace(get(key))
		if v == "" {
			return 0, nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1<<20 {
			return 0, awgBad(key)
		}
		return min(n, most), nil
	}
	// The junk is this side's alone, the server does not look at it: more of
	// it than the core sends is cut down, not turned away.
	var junk [3]int
	for i, key := range awgCounts {
		most := awgMaxPacket
		if key == "jc" {
			most = awgMaxJunk
		}
		n, err := number(key, most)
		if err != nil {
			return nil, err
		}
		junk[i] = n
	}
	if junk[0] > 0 && junk[2] > 0 {
		if junk[1] > junk[2] {
			return nil, awgBad("jmin")
		}
		out["jc"], out["jmax"] = junk[0], junk[2]
		if junk[1] > 0 {
			out["jmin"] = junk[1]
		}
	}
	// What follows must be the server's own values: nothing is put right.
	for _, key := range awgPadding {
		v := strings.TrimSpace(get(key))
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > awgMaxPadding {
			return nil, awgBad(key)
		}
		if n > 0 {
			out[key] = n
		}
	}
	var ranges [4][2]uint64
	for i, key := range awgHeaders {
		v := strings.TrimSpace(get(key))
		ranges[i] = [2]uint64{uint64(i + 1), uint64(i + 1)}
		if v == "" || v == "0" {
			continue
		}
		low, high, ok := awgHeader(v)
		if !ok {
			return nil, awgBad(key)
		}
		ranges[i] = [2]uint64{low, high}
		if low != uint64(i+1) || high != low {
			out[key] = strings.ReplaceAll(v, " ", "")
		}
	}
	for i := range ranges {
		for j := i + 1; j < len(ranges); j++ {
			if ranges[i][0] <= ranges[j][1] && ranges[j][0] <= ranges[i][1] {
				return nil, fmt.Errorf(i18n.T("AmneziaWG 的 %s 和 %s 不能重叠"), "H"+strconv.Itoa(i+1), "H"+strconv.Itoa(j+1))
			}
		}
	}
	for _, key := range awgPackets {
		v := strings.TrimSpace(get(key))
		if v == "" {
			continue
		}
		size, ok := awgSignature(v)
		if !ok {
			return nil, awgBad(key)
		}
		if size > 0 {
			out[key] = v
		}
	}
	// ---- AmneziaWG 3. These too must be the server's own values.
	if v := first(awgProtection); v != "" {
		none, ok := awgKey(v)
		if !ok {
			return nil, awgBad("HeaderProtectionKey")
		}
		if !none {
			for _, key := range awgPadding {
				if n, _ := out[key].(int); n < awgNonce {
					return nil, fmt.Errorf(i18n.T("AmneziaWG 的 HeaderProtectionKey 需要 S1–S4 都不小于 %d"), awgNonce)
				}
			}
			out["header_protection_key"] = v
		}
	}
	switch v := strings.ToLower(first(awgTrailers)); v {
	case "", "0", "false", "off", "no":
	default:
		out["random_trailers"] = true
	}
	if v := first(awgContent); v != "" {
		_, high, ok := awgHeader(v)
		if !ok || high > 65535 {
			return nil, awgBad("ContentPaddingAddition")
		}
		if high > 0 {
			out["content_padding_addition"] = strings.ReplaceAll(v, " ", "")
		}
	}
	relayKey, relayPath := first(awgRelayKey), first(awgRelayPath)
	keyless := relayKey == ""
	if !keyless {
		none, ok := awgKey(relayKey)
		if !ok {
			return nil, awgBad("RelayKey")
		}
		keyless = none
	}
	path, err := hex.DecodeString(relayPath)
	if err != nil || len(path) > 64 || keyless != (len(path) == 0) {
		return nil, awgBad("RelayPath")
	}
	if !keyless {
		out["relay_key"], out["relay_path"] = relayKey, relayPath
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// amneziaOf reads the settings out of a map as it was parsed (JSON or YAML),
// whatever the case of its keys.
func amneziaOf(m map[string]any) (map[string]any, error) {
	lower := make(map[string]string, len(m))
	for k, v := range m {
		switch x := v.(type) {
		case nil:
		case string:
			lower[strings.ToLower(k)] = x
		case float64:
			lower[strings.ToLower(k)] = strconv.FormatFloat(x, 'f', -1, 64)
		case bool:
			lower[strings.ToLower(k)] = strconv.FormatBool(x)
		default:
			lower[strings.ToLower(k)] = fmt.Sprint(x)
		}
	}
	return amneziaOptions(func(key string) string { return lower[key] })
}

// CheckWireGuard checks a WireGuard node (a sing-box endpoint as it was
// pasted or edited) for what the core refuses, and puts its `amnezia` object
// into the form the core takes, in place. Nodes of other types pass.
func CheckWireGuard(ob map[string]any) error {
	if t, _ := ob["type"].(string); t != "wireguard" {
		return nil
	}
	if err := checkWireGuard(ob); err != nil {
		return err
	}
	return checkAmnezia(ob)
}

// wgKey reports whether v is a WireGuard key: 32 bytes in Base64.
func wgKey(v any) bool {
	s, _ := v.(string)
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	return err == nil && len(b) == 32
}

// wgNumber reports whether v, a number of a WireGuard endpoint, is one the
// core takes: not there, or a whole number from 0 to most (a pasted endpoint
// may say "51820", which the core refuses, and with it the whole config).
func wgNumber(v any, most int64) bool {
	switch n := v.(type) {
	case nil:
		return true
	case float64:
		return n >= 0 && n <= float64(most) && n == float64(int64(n))
	case int:
		return n >= 0 && int64(n) <= most
	case int64:
		return n >= 0 && n <= most
	}
	return false
}

// wgNoReserved reports whether a peer's reserved bytes are written out and
// empty ([] or ""): the core takes that for none, and so must the check (a
// subscription node of that shape was skipped at the next update).
func wgNoReserved(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// checkWireGuard checks what every WireGuard endpoint must have right for
// the core to take it: the keys, the addresses, the kind of each value (a
// number where the core wants one), and that the peers agree on whether they
// share the addresses out among them.
func checkWireGuard(ob map[string]any) error {
	if !wgKey(ob["private_key"]) {
		return errors.New(i18n.T("WireGuard 节点的私钥不正确"))
	}
	// one prefix or a list of them; anything else (a number, an object) the
	// core refuses
	prefixes := func(v any) bool {
		var list []any
		switch x := v.(type) {
		case nil:
		case string:
			list = []any{x}
		case []any:
			list = x
		case []string:
			for _, s := range x {
				list = append(list, s)
			}
		default:
			return false
		}
		for _, a := range list {
			s, _ := a.(string)
			if _, err := netip.ParsePrefix(s); err != nil {
				return false
			}
		}
		return true
	}
	if !prefixes(ob["address"]) {
		return errors.New(i18n.T("WireGuard 节点的本机地址不正确"))
	}
	// (any size the core's number holds: it does not limit the MTU, and a
	// node that says 70000 is one it takes)
	if !wgNumber(ob["mtu"], math.MaxUint32) {
		return errors.New(i18n.T("WireGuard 节点的 MTU 不正确"))
	}
	peers, _ := ob["peers"].([]any)
	if len(peers) == 0 {
		return errors.New(i18n.T("缺少服务器信息"))
	}
	named := 0
	for _, raw := range peers {
		p, _ := raw.(map[string]any)
		if p == nil || !wgKey(p["public_key"]) {
			return errors.New(i18n.T("WireGuard 节点的服务器公钥不正确"))
		}
		if psk, has := p["pre_shared_key"]; has && psk != "" && !wgKey(psk) {
			return errors.New(i18n.T("WireGuard 节点的预共享密钥不正确"))
		}
		if addr, has := p["address"]; has && addr != nil {
			if _, isText := addr.(string); !isText {
				return errors.New(i18n.T("WireGuard 节点的服务器地址不正确"))
			}
		}
		if !wgNumber(p["port"], 65535) {
			return errors.New(i18n.T("WireGuard 节点的服务器端口不正确"))
		}
		if !wgNumber(p["persistent_keepalive_interval"], 65535) {
			return errors.New(i18n.T("WireGuard 节点的保活间隔不正确"))
		}
		// three bytes, as a list of numbers or in Base64
		if r := p["reserved"]; !wgNoReserved(r) && wgReserved(r) == nil {
			return errors.New(i18n.T("WireGuard 节点的 reserved 不正确"))
		}
		ips, has := p["allowed_ips"]
		if !has {
			continue
		}
		if !prefixes(ips) {
			return errors.New(i18n.T("WireGuard 节点的 AllowedIPs 不正确"))
		}
		empty := ips == nil || ips == ""
		if list, isList := ips.([]any); isList {
			empty = len(list) == 0
		}
		if empty {
			// (the core takes a list that is written out and empty for a mistake)
			delete(p, "allowed_ips")
			continue
		}
		named++
	}
	// with several peers, one that names its addresses makes every one name them
	if named != 0 && named != len(peers) {
		return errors.New(i18n.T("WireGuard 节点的 AllowedIPs 不正确"))
	}
	return nil
}

// checkAmnezia puts the `amnezia` object of a WireGuard node into the form
// the core takes, in place. It fails for settings the core would refuse.
func checkAmnezia(ob map[string]any) error {
	raw, has := ob["amnezia"]
	if !has {
		return nil
	}
	if raw == nil {
		delete(ob, "amnezia")
		return nil
	}
	// (a text or a list was dropped without a word up to 3.1.1, and the node
	// came in as plain WireGuard, which its server does not answer)
	m, _ := raw.(map[string]any)
	if m == nil {
		return errors.New(i18n.T("AmneziaWG 的设置不正确"))
	}
	fixed, err := amneziaOf(m)
	if err != nil {
		return err
	}
	if fixed == nil {
		delete(ob, "amnezia")
		return nil
	}
	ob["amnezia"] = fixed
	return nil
}

// IsAmnezia reports whether a node is an AmneziaWG one: a WireGuard node
// with `amnezia` settings.
func IsAmnezia(ob map[string]any) bool {
	if t, _ := ob["type"].(string); t != "wireguard" {
		return false
	}
	m, _ := ob["amnezia"].(map[string]any)
	return len(m) > 0
}

// AmneziaForCore is a WireGuard endpoint as the core takes it, for the
// config: with settings the core would refuse the endpoint goes out as plain
// WireGuard (it will not connect, but the core starts and every other node
// works), and what the core does not take together with `amnezia` is left
// out: a port to listen on, and the peers' reserved bytes, which are written
// over the very field AmneziaWG replaces. The node as it is kept is not
// touched.
func AmneziaForCore(ob map[string]any) map[string]any {
	raw, has := ob["amnezia"]
	if !has {
		return ob
	}
	out := make(map[string]any, len(ob))
	for k, v := range ob {
		out[k] = v
	}
	m, _ := raw.(map[string]any)
	fixed, err := amneziaOf(m)
	if m == nil || err != nil || fixed == nil {
		delete(out, "amnezia")
		return out
	}
	out["amnezia"] = fixed
	delete(out, "listen_port")
	if peers, _ := ob["peers"].([]any); len(peers) > 0 && amneziaChangesMessages(fixed) {
		list := make([]any, len(peers))
		for i, p := range peers {
			list[i] = p
			if pm, _ := p.(map[string]any); pm != nil {
				if _, has := pm["reserved"]; has {
					c := make(map[string]any, len(pm))
					for k, v := range pm {
						if k != "reserved" {
							c[k] = v
						}
					}
					list[i] = c
				}
			}
		}
		out["peers"] = list
	}
	return out
}

// amneziaChangesMessages reports whether settings (in the core's form)
// change the messages themselves, their numbers (h1–h4) or the padding in
// front of them (s1–s4). Junk and signature packets alone do not: a peer's
// reserved bytes (a WARP node with junk) go with those, and with nothing
// else of AmneziaWG, for they are written over the field the numbers replace.
func amneziaChangesMessages(amnezia map[string]any) bool {
	for _, key := range append(append([]string{"header_protection_key", "random_trailers", "content_padding_addition", "relay_key"}, awgPadding...), awgHeaders...) {
		if _, has := amnezia[key]; has {
			return true
		}
	}
	return false
}

// wgLines are the lines of a configuration file without their comments and
// the space around them (CR, CR LF and LF all end a line).
func wgLines(text string) []string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.TrimPrefix(text, "\uFEFF"))
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			line = line[:i]
		}
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// LooksLikeWGConf says whether text is a WireGuard configuration file (the
// format of wg-quick, which AmneziaWG uses as well): it begins with a
// section and has an [Interface] with a private key. Text with anything
// before its first section (a share link pasted with a file) is not one.
func LooksLikeWGConf(text string) bool {
	lines := wgLines(strings.TrimSpace(text))
	if len(lines) == 0 || lines[0][0] != '[' {
		return false
	}
	iface, key := false, false
	for _, line := range lines {
		line = strings.ToLower(line)
		switch {
		case line == "[interface]":
			iface = true
		case iface && strings.HasPrefix(line, "privatekey") && strings.Contains(line, "="):
			key = true
		}
	}
	return iface && key
}

// ParseWGConf reads a WireGuard or AmneziaWG configuration file into a node.
func ParseWGConf(text string) (*Node, error) {
	type section map[string]string
	var iface section
	var peers []section
	var current section
	// (AmneziaWG 3 writes what it added under [Device]: read as part of [Interface])
	device := section{}
	for _, line := range wgLines(text) {
		if line[0] == '[' {
			current = section{}
			switch strings.ToLower(line) {
			case "[interface]":
				if iface != nil {
					return nil, errors.New(i18n.T("WireGuard 配置里有两个 [Interface]"))
				}
				iface = current
			case "[device]":
				current = device
			case "[peer]":
				peers = append(peers, current)
			default:
				current = nil // a section of another program
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || current == nil {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		// Address and AllowedIPs may come on several lines
		if old := current[key]; old != "" && (key == "address" || key == "allowedips") {
			value = old + "," + value
		}
		current[key] = value
	}
	if iface == nil || iface["privatekey"] == "" {
		return nil, errors.New(i18n.T("WireGuard 节点缺少私钥"))
	}
	list := func(v string) []any {
		var out []any
		for _, one := range strings.Split(v, ",") {
			if one = strings.TrimSpace(one); one != "" {
				out = append(out, one)
			}
		}
		return out
	}
	var addrs []any
	for _, a := range list(iface["address"]) {
		prefix := "/32"
		if strings.Contains(a.(string), ":") {
			prefix = "/128"
		}
		addrs = append(addrs, withPrefix(a.(string), prefix))
	}
	if len(addrs) == 0 {
		return nil, errors.New(i18n.T("WireGuard 节点缺少本机地址"))
	}
	if len(peers) == 0 {
		return nil, errors.New(i18n.T("缺少服务器信息"))
	}
	ob := map[string]any{"type": "wireguard", "address": addrs, "private_key": iface["privatekey"]}
	if mtu, err := strconv.Atoi(iface["mtu"]); err == nil && mtu > 0 {
		ob["mtu"] = mtu
	}
	var out []any
	host := ""
	// a peer without an address to reach it at is one that calls in (a
	// file of the other side's kind): this side has nothing to send it
	reachable := peers[:0]
	for _, p := range peers {
		if strings.TrimSpace(p["endpoint"]) != "" {
			reachable = append(reachable, p)
		}
	}
	if peers = reachable; len(peers) == 0 {
		return nil, errors.New(i18n.T("缺少服务器信息"))
	}
	for _, p := range peers {
		if p["publickey"] == "" {
			return nil, errors.New(i18n.T("WireGuard 节点缺少服务器公钥"))
		}
		server, port, err := splitHostPort(p["endpoint"])
		if err != nil {
			return nil, errors.New(i18n.T("缺少服务器信息"))
		}
		if host == "" {
			host = server
		}
		one := map[string]any{"address": server, "port": port, "public_key": p["publickey"]}
		if v := p["presharedkey"]; v != "" {
			one["pre_shared_key"] = v
		}
		// Kept as the file says, also for one peer (as the Clash importer
		// keeps allowed-ips), and checked below: a line that is no address
		// range is a mistake in the file, not something to pass over. (The
		// config leaves one peer's out again, see config.withoutAllowedIPs:
		// everything sent to the node goes to its only peer.) An address
		// without a length is that one address, as wg reads it.
		if ips := list(p["allowedips"]); len(ips) > 0 {
			for i, ip := range ips {
				prefix := "/32"
				if strings.Contains(ip.(string), ":") {
					prefix = "/128"
				}
				ips[i] = withPrefix(ip.(string), prefix)
			}
			one["allowed_ips"] = ips
		}
		if n, err := strconv.Atoi(p["persistentkeepalive"]); err == nil && n > 0 && n <= 65535 {
			one["persistent_keepalive_interval"] = n
		}
		out = append(out, one)
	}
	ob["peers"] = out
	amnezia, err := amneziaOptions(func(key string) string {
		if v, ok := iface[key]; ok {
			return v
		}
		return device[key]
	})
	if err != nil {
		return nil, err
	}
	name := "WireGuard"
	if amnezia != nil {
		ob["amnezia"] = amnezia
		name = "AmneziaWG"
	}
	if err := checkWireGuard(ob); err != nil {
		return nil, err
	}
	return &Node{Name: name + " " + host, Outbound: ob}, nil
}

// splitHostPort reads "host:port" of a peer's Endpoint ("[::1]:51820" too).
func splitHostPort(v string) (string, int, error) {
	v = strings.TrimSpace(v)
	i := strings.LastIndexByte(v, ':')
	if i <= 0 {
		return "", 0, errors.New("no port")
	}
	host := strings.Trim(v[:i], "[]")
	port, err := strconv.Atoi(v[i+1:])
	if err != nil || port <= 0 || port > 65535 || host == "" {
		return "", 0, errors.New("no port")
	}
	return host, port, nil
}
