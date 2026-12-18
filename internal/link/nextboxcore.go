package link

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
)

// The protocols that NextBox-core has and sing-box does not: mieru, Juicity
// and TrustTunnel. Each has a share link of its own.

// ---- mieru ----

// mieruLevel turns mieru's names ("MULTIPLEXING_HIGH", "HANDSHAKE_NO_WAIT")
// into the core's ("high", "no_wait"); "" for a name that says nothing.
func mieruLevel(prefix, value string) string {
	v := strings.ToLower(strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(value)), prefix))
	if v == "default" {
		return ""
	}
	return v
}

type mieruBinding struct {
	port      string // a port, or "from-to"
	transport string // "tcp" or "udp"
}

// mieruOutbound makes the outbound from what both kinds of link carry.
func mieruOutbound(server, username, password string, bindings []mieruBinding, mtu int, multiplexing, handshake, pattern string) (map[string]any, error) {
	if server == "" {
		return nil, errors.New(i18n.T("缺少服务器地址"))
	}
	if username == "" || password == "" {
		return nil, errors.New(i18n.T("mieru 链接缺少用户名或密码"))
	}
	if len(bindings) == 0 {
		return nil, errors.New(i18n.T("mieru 链接缺少端口"))
	}
	ob := map[string]any{"type": "mieru", "server": server, "username": username, "password": password}
	var list []any
	for index, b := range bindings {
		transport := strings.ToLower(b.transport)
		if transport != "tcp" && transport != "udp" {
			return nil, fmt.Errorf(i18n.T("mieru 的传输协议无法识别：%s"), b.transport)
		}
		entry := map[string]any{"transport": transport}
		first := b.port
		if from, to, isRange := strings.Cut(b.port, "-"); isRange {
			a, errA := parsePort(from)
			z, errZ := parsePort(to)
			if errA != nil || errZ != nil || a > z {
				return nil, fmt.Errorf(i18n.T("无效端口: %s"), b.port)
			}
			entry["port_range"] = strconv.Itoa(a) + "-" + strconv.Itoa(z)
			first = from
		} else {
			port, err := parsePort(b.port)
			if err != nil {
				return nil, err
			}
			entry["port"] = port
		}
		if index == 0 {
			// what the list of nodes shows, and all there is to say for a
			// node with one port
			port, _ := parsePort(first)
			ob["server_port"] = port
			if transport != "tcp" {
				ob["transport"] = transport
			}
		}
		list = append(list, entry)
	}
	if len(list) > 1 || list[0].(map[string]any)["port_range"] != nil {
		ob["port_bindings"] = list
	}
	if mtu != 0 {
		ob["mtu"] = mtu
	}
	if v := mieruLevel("MULTIPLEXING_", multiplexing); v != "" {
		ob["multiplexing"] = v
	}
	if v := mieruLevel("HANDSHAKE_", handshake); v != "" {
		ob["handshake_mode"] = v
	}
	if pattern != "" {
		ob["traffic_pattern"] = pattern
	}
	return ob, nil
}

// parseMieruSimple reads mieru's simple link:
// mierus://user:password@server?profile=…&port=…&protocol=…&port=…&protocol=…
// with the optional mtu, multiplexing, handshake-mode and traffic-pattern.
func parseMieruSimple(raw string) (*Node, error) {
	u, name, err := parseURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	ports, protocols := q["port"], q["protocol"]
	if len(ports) != len(protocols) {
		return nil, errors.New(i18n.T("mieru 链接里端口与协议的个数不一致"))
	}
	var bindings []mieruBinding
	for index := range ports {
		bindings = append(bindings, mieruBinding{ports[index], protocols[index]})
	}
	mtu, _ := strconv.Atoi(q.Get("mtu"))
	password, _ := u.User.Password()
	ob, err := mieruOutbound(u.Hostname(), u.User.Username(), password, bindings, mtu, q.Get("multiplexing"), q.Get("handshake-mode"), q.Get("traffic-pattern"))
	if err != nil {
		return nil, err
	}
	return &Node{Name: firstNonEmpty(name, q.Get("profile")), Outbound: ob}, nil
}

// protoFields reads the fields of a protocol buffers message: the number of
// each and its value, a number (varint) or bytes (a string or a message).
// Other kinds of field do not occur in what is read here.
func protoFields(b []byte, each func(number int, value uint64, bytes []byte) error) error {
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 {
			return errors.New("bad tag")
		}
		b = b[n:]
		switch tag & 7 {
		case 0:
			value, n := binary.Uvarint(b)
			if n <= 0 {
				return errors.New("bad number")
			}
			b = b[n:]
			if err := each(int(tag>>3), value, nil); err != nil {
				return err
			}
		case 2:
			size, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < size {
				return errors.New("bad length")
			}
			if err := each(int(tag>>3), 0, b[n:n+int(size)]); err != nil {
				return err
			}
			b = b[n+int(size):]
		case 1:
			if len(b) < 8 {
				return errors.New("bad field")
			}
			b = b[8:]
		case 5:
			if len(b) < 4 {
				return errors.New("bad field")
			}
			b = b[4:]
		default:
			return errors.New("bad field")
		}
	}
	return nil
}

// parseMieruStandard reads mieru's standard link: mieru:// and the base64 of
// its client configuration (a protocol buffers message). The profile that the
// configuration names as the active one is taken, or the first; of a profile
// with several servers, the first.
func parseMieruStandard(raw string) (*Node, error) {
	body, frag, _ := strings.Cut(strings.TrimSpace(raw)[len("mieru://"):], "#")
	name, _ := url.PathUnescape(frag)
	decoded, err := decodeBase64(body)
	if err != nil {
		return nil, errors.New(i18n.T("mieru 链接无法解码"))
	}
	bad := errors.New(i18n.T("mieru 链接的内容无法识别"))
	type profile struct {
		name, user, password, server, multiplexing, handshake, pattern string
		bindings                                                       []mieruBinding
		mtu                                                            int
		servers                                                        int
	}
	var (
		profiles []profile
		active   string
	)
	levels := map[uint64]string{1: "off", 2: "low", 3: "middle", 4: "high"}
	err = protoFields([]byte(decoded), func(number int, _ uint64, b []byte) error {
		switch number {
		case 2:
			active = string(b)
		case 1:
			var p profile
			err := protoFields(b, func(number int, value uint64, b []byte) error {
				switch number {
				case 1:
					p.name = string(b)
				case 2:
					return protoFields(b, func(number int, _ uint64, b []byte) error {
						switch number {
						case 1:
							p.user = string(b)
						case 2:
							p.password = string(b)
						}
						return nil
					})
				case 3:
					p.servers++
					if p.servers > 1 {
						return nil
					}
					var ip, domain string
					err := protoFields(b, func(number int, _ uint64, b []byte) error {
						switch number {
						case 1:
							ip = string(b)
						case 2:
							domain = string(b)
						case 3:
							var binding mieruBinding
							err := protoFields(b, func(number int, value uint64, b []byte) error {
								switch number {
								case 1:
									binding.port = strconv.FormatUint(value, 10)
								case 2:
									binding.transport = map[uint64]string{1: "udp", 2: "tcp"}[value]
								case 3:
									binding.port = string(b)
								}
								return nil
							})
							p.bindings = append(p.bindings, binding)
							return err
						}
						return nil
					})
					p.server = firstNonEmpty(domain, ip)
					return err
				case 4:
					p.mtu = int(value)
				case 5:
					return protoFields(b, func(number int, value uint64, _ []byte) error {
						if number == 1 {
							p.multiplexing = levels[value]
						}
						return nil
					})
				case 6:
					p.handshake = map[uint64]string{1: "standard", 2: "no_wait"}[value]
				case 7:
					p.pattern = base64.StdEncoding.EncodeToString(b)
				}
				return nil
			})
			profiles = append(profiles, p)
			return err
		}
		return nil
	})
	if err != nil || len(profiles) == 0 {
		return nil, bad
	}
	chosen := profiles[0]
	for _, p := range profiles {
		if p.name == active && active != "" {
			chosen = p
		}
	}
	ob, err := mieruOutbound(chosen.server, chosen.user, chosen.password, chosen.bindings, chosen.mtu, chosen.multiplexing, chosen.handshake, chosen.pattern)
	if err != nil {
		return nil, err
	}
	return &Node{Name: firstNonEmpty(name, chosen.name), Outbound: ob}, nil
}

// clashMieru reads mihomo's mieru proxy: port and port-range with one
// transport, multiplexing, handshake-mode, traffic-pattern.
func clashMieru(p cmap, ob map[string]any) error {
	transport := firstNonEmpty(p.s("transport"), "TCP")
	var bindings []mieruBinding
	if port := p.s("port"); port != "" && port != "0" {
		bindings = append(bindings, mieruBinding{port, transport})
	}
	if ports := p.s("port-range"); ports != "" {
		bindings = append(bindings, mieruBinding{ports, transport})
	}
	made, err := mieruOutbound(str(ob, "server"), p.s("username"), p.s("password"), bindings, p.i("mtu"), p.s("multiplexing"), p.s("handshake-mode"), p.s("traffic-pattern"))
	if err != nil {
		return err
	}
	for key, value := range made {
		ob[key] = value
	}
	return nil
}

func exportMieru(name string, ob map[string]any) (string, error) {
	q := url.Values{}
	q.Set("profile", firstNonEmpty(name, "default"))
	if mtu := num(ob, "mtu"); mtu != 0 {
		q.Set("mtu", strconv.Itoa(mtu))
	}
	if v := str(ob, "multiplexing"); v != "" {
		q.Set("multiplexing", "MULTIPLEXING_"+strings.ToUpper(mieruLevel("MULTIPLEXING_", v)))
	}
	if v := str(ob, "handshake_mode"); v != "" {
		q.Set("handshake-mode", "HANDSHAKE_"+strings.ToUpper(strings.ReplaceAll(mieruLevel("HANDSHAKE_", v), "-", "_")))
	}
	if v := str(ob, "traffic_pattern"); v != "" {
		q.Set("traffic-pattern", v)
	}
	bindings, _ := ob["port_bindings"].([]any)
	if len(bindings) == 0 {
		q.Add("port", strconv.Itoa(num(ob, "server_port")))
		q.Add("protocol", strings.ToUpper(firstNonEmpty(str(ob, "transport"), "tcp")))
	}
	for _, b := range bindings {
		binding, _ := b.(map[string]any)
		if ports := str(binding, "port_range"); ports != "" {
			q.Add("port", strings.Replace(ports, ":", "-", 1))
		} else {
			q.Add("port", strconv.Itoa(num(binding, "port")))
		}
		q.Add("protocol", strings.ToUpper(firstNonEmpty(str(binding, "transport"), "tcp")))
	}
	host := str(ob, "server")
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		host = "[" + host + "]"
	}
	u := url.URL{Scheme: "mierus", User: url.UserPassword(str(ob, "username"), str(ob, "password")), Host: host, RawQuery: q.Encode()}
	return u.String() + "#" + url.PathEscape(name), nil
}

// ---- Juicity ----

// parseJuicity reads juicity://uuid:password@host:port?congestion_control=…
// &sni=…&allow_insecure=…&pinned_certchain_sha256=…
func parseJuicity(raw string) (*Node, error) {
	u, name, err := parseURL(raw)
	if err != nil {
		return nil, err
	}
	host, port, err := hostPort(u)
	if err != nil {
		return nil, err
	}
	password, _ := u.User.Password()
	if u.User.Username() == "" || password == "" {
		return nil, errors.New(i18n.T("Juicity 链接缺少 UUID 或密码"))
	}
	q := u.Query()
	tls := map[string]any{"enabled": true}
	if sni := query(q, "sni", "peer"); sni != "" {
		tls["server_name"] = sni
	} else if net.ParseIP(host) == nil {
		tls["server_name"] = host
	}
	if truthy(query(q, "allow_insecure", "allowInsecure", "insecure")) {
		tls["insecure"] = true
	}
	ob := map[string]any{
		"type": "juicity", "server": host, "server_port": port,
		"uuid": u.User.Username(), "password": password, "tls": tls,
	}
	if cc := query(q, "congestion_control", "congestion-control"); cc != "" {
		ob["congestion_control"] = strings.ToLower(cc)
	}
	if pin := q.Get("pinned_certchain_sha256"); pin != "" {
		ob["pinned_certchain_sha256"] = pin
	}
	return &Node{Name: name, Outbound: ob}, nil
}

func exportJuicity(ob map[string]any, hostport, frag string) string {
	q := url.Values{}
	q.Set("congestion_control", firstNonEmpty(str(ob, "congestion_control"), "bbr"))
	tls := obj(ob, "tls")
	if sni := str(tls, "server_name"); sni != "" {
		q.Set("sni", sni)
	}
	if boolean(tls, "insecure") {
		q.Set("allow_insecure", "1")
	}
	if pin := str(ob, "pinned_certchain_sha256"); pin != "" {
		q.Set("pinned_certchain_sha256", pin)
	}
	return "juicity://" + url.UserPassword(str(ob, "uuid"), str(ob, "password")).String() + "@" + hostport + "?" + q.Encode() + frag
}

// ---- TrustTunnel ----

// TrustTunnel's deep link is tt://? and the base64 (URL alphabet, no
// padding) of a list of fields, each a number, a length and a value; the
// numbers and lengths are written as QUIC writes its integers.
const (
	ttHostname   = 0x01
	ttAddress    = 0x02
	ttCustomSNI  = 0x03
	ttUsername   = 0x05
	ttPassword   = 0x06
	ttSkipVerify = 0x07
	ttCertChain  = 0x08
	ttProtocol   = 0x09
	ttName       = 0x0C
	ttSubscribe  = 0x0E
)

func ttReadInt(b []byte) (value uint64, rest []byte, ok bool) {
	if len(b) == 0 {
		return 0, nil, false
	}
	size := 1 << (b[0] >> 6)
	if len(b) < size {
		return 0, nil, false
	}
	value = uint64(b[0] & 0x3f)
	for _, next := range b[1:size] {
		value = value<<8 | uint64(next)
	}
	return value, b[size:], true
}

func ttWriteInt(b []byte, value uint64) []byte {
	switch {
	case value < 1<<6:
		return append(b, byte(value))
	case value < 1<<14:
		return append(b, byte(value>>8)|0x40, byte(value))
	case value < 1<<30:
		return append(b, byte(value>>24)|0x80, byte(value>>16), byte(value>>8), byte(value))
	}
	return append(b, 0xc0|byte(value>>56), byte(value>>48), byte(value>>40), byte(value>>32), byte(value>>24), byte(value>>16), byte(value>>8), byte(value))
}

func parseTrustTunnel(raw string) (*Node, error) {
	bad := errors.New(i18n.T("TrustTunnel 链接的内容无法识别"))
	_, payload, found := strings.Cut(strings.TrimSpace(raw), "?")
	if !found {
		return nil, bad
	}
	payload, _, _ = strings.Cut(payload, "#")
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(payload, "="))
	if err != nil {
		return nil, bad
	}
	var (
		hostname, sni, username, password, name, subscription string
		addresses                                             []string
		insecure, http3                                       bool
		chain                                                 []byte
	)
	for len(b) > 0 {
		tag, rest, ok := ttReadInt(b)
		if !ok {
			return nil, bad
		}
		size, rest, ok := ttReadInt(rest)
		if !ok || uint64(len(rest)) < size {
			return nil, bad
		}
		value := rest[:size]
		b = rest[size:]
		switch tag {
		case ttHostname:
			hostname = string(value)
		case ttAddress:
			addresses = append(addresses, string(value))
		case ttCustomSNI:
			sni = string(value)
		case ttUsername:
			username = string(value)
		case ttPassword:
			password = string(value)
		case ttSkipVerify:
			insecure = len(value) == 1 && value[0] == 1
		case ttCertChain:
			chain = value
		case ttProtocol:
			http3 = len(value) == 1 && value[0] == 2
		case ttName:
			name = string(value)
		case ttSubscribe:
			subscription = string(value)
		}
	}
	if len(addresses) == 0 || username == "" || password == "" {
		if subscription != "" {
			return nil, errors.New(i18n.T("这个 TrustTunnel 链接只有订阅地址，没有节点信息"))
		}
		return nil, bad
	}
	host, portText, err := net.SplitHostPort(addresses[0])
	if err != nil {
		return nil, bad
	}
	port, err := parsePort(portText)
	if err != nil {
		return nil, err
	}
	tls := map[string]any{"enabled": true}
	if name := firstNonEmpty(sni, hostname); name != "" {
		tls["server_name"] = name
	}
	if insecure {
		tls["insecure"] = true
	}
	if len(chain) > 0 {
		// the endpoint's own certificates, for one that no authority signed
		certificates, err := x509.ParseCertificates(chain)
		if err != nil {
			return nil, bad
		}
		var lines []any
		for _, certificate := range certificates {
			block := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw})
			for _, line := range strings.Split(strings.TrimSpace(string(block)), "\n") {
				lines = append(lines, line)
			}
		}
		tls["certificate"] = lines
	}
	ob := map[string]any{
		"type": "trusttunnel", "server": host, "server_port": port,
		"username": username, "password": password, "tls": tls,
	}
	if http3 {
		ob["upstream_protocol"] = "http3"
	}
	return &Node{Name: firstNonEmpty(name, hostname), Outbound: ob}, nil
}

func exportTrustTunnel(name string, ob map[string]any, hostport string) (string, error) {
	var b []byte
	field := func(tag uint64, value []byte) {
		b = ttWriteInt(b, tag)
		b = ttWriteInt(b, uint64(len(value)))
		b = append(b, value...)
	}
	tls := obj(ob, "tls")
	field(0x00, ttWriteInt(nil, 2)) // the version of the format
	field(ttHostname, []byte(firstNonEmpty(str(tls, "server_name"), str(ob, "server"))))
	field(ttAddress, []byte(hostport))
	field(ttUsername, []byte(str(ob, "username")))
	field(ttPassword, []byte(str(ob, "password")))
	if boolean(tls, "insecure") {
		field(ttSkipVerify, []byte{1})
	}
	if lines := strList(tls, "certificate"); len(lines) > 0 {
		var chain []byte
		rest := []byte(strings.Join(lines, "\n"))
		for {
			var block *pem.Block
			block, rest = pem.Decode(rest)
			if block == nil {
				break
			}
			chain = append(chain, block.Bytes...)
		}
		if len(chain) > 0 {
			field(ttCertChain, chain)
		}
	}
	switch strings.ToLower(str(ob, "upstream_protocol")) {
	case "http3", "h3":
		field(ttProtocol, []byte{2})
	case "auto":
		return "", errors.New(i18n.T("TrustTunnel 的链接只能写 HTTP/2 或 HTTP/3，不能写自动选择"))
	}
	if name != "" {
		field(ttName, []byte(name))
	}
	return "tt://?" + base64.RawURLEncoding.EncodeToString(b), nil
}

// clashTrustTunnel reads mihomo's trusttunnel proxy.
func clashTrustTunnel(p cmap, ob map[string]any) {
	ob["type"] = "trusttunnel"
	ob["username"], ob["password"] = p.s("username"), p.s("password")
	if p.b("quic") {
		ob["upstream_protocol"] = "http3"
	}
}

// overUDP says whether a node of these protocols reaches its server over UDP
// only, so that a TCP handshake says nothing about it.
func overUDP(ob map[string]any) bool {
	switch str(ob, "type") {
	case "juicity":
		return true
	case "trusttunnel":
		p := strings.ToLower(str(ob, "upstream_protocol"))
		return p == "http3" || p == "h3"
	case "mieru":
		bindings, _ := ob["port_bindings"].([]any)
		if len(bindings) == 0 {
			return strings.EqualFold(str(ob, "transport"), "udp")
		}
		for _, b := range bindings {
			binding, _ := b.(map[string]any)
			if !strings.EqualFold(str(binding, "transport"), "udp") {
				return false
			}
		}
		return true
	}
	return xhttpOverQUIC(ob)
}

// OverUDP is overUDP for other packages (the latency test).
func OverUDP(ob map[string]any) bool { return overUDP(ob) }

// clashMasque reads mihomo's "masque" proxy (adapter/outbound/masque.go):
// Cloudflare WARP over MASQUE, a "masque-client" endpoint with NextBox-core's
// "cloudflare" option. The keys are written the same way in both.
func clashMasque(p cmap, ob map[string]any) error {
	private, public := p.s("private-key"), p.s("public-key")
	if private == "" || public == "" {
		return errors.New(i18n.T("缺少 WARP 的设备私钥或端点公钥"))
	}
	ob["type"] = "masque-client"
	ob["cloudflare"] = map[string]any{"private_key": private, "public_key": public}
	switch network := p.s("network"); network {
	case "", "h3":
	case "h2":
		ob["version"] = 2
	default:
		// "h3-l4proxy": single connections through Cloudflare's proxy, not a tunnel
		return fmt.Errorf(i18n.T("暂不支持 WARP 的 %s 方式"), network)
	}
	var addrs []any
	for _, item := range []struct {
		value string
		bits  string
	}{{p.s("ip"), "/32"}, {p.s("ipv6"), "/128"}} {
		if item.value == "" {
			continue
		}
		if !strings.Contains(item.value, "/") {
			item.value += item.bits
		}
		if _, err := netip.ParsePrefix(item.value); err != nil {
			return errors.New(i18n.T("WARP 的本机地址无法识别：") + item.value)
		}
		addrs = append(addrs, item.value)
	}
	if len(addrs) == 0 {
		return errors.New(i18n.T("缺少 WARP 的本机地址"))
	}
	ob["address"] = addrs
	if mtu := p.i("mtu"); mtu > 0 {
		ob["mtu"] = mtu
	}
	// the core fills in Cloudflare's own values where nothing is said
	tls := map[string]any{"enabled": true}
	if sni := p.s("sni"); sni != "" {
		tls["server_name"] = sni
	}
	if p.b("skip-cert-verify") {
		tls["insecure"] = true
	}
	if len(tls) > 1 {
		ob["tls"] = tls
	}
	if uri := p.s("uri"); uri != "" {
		u, err := url.Parse(uri)
		if err != nil || u.Host == "" {
			return errors.New(i18n.T("WARP 的 uri 无法识别：") + uri)
		}
		ob["headers"] = map[string]any{"Host": u.Host}
		if u.Path != "" && u.Path != "/" {
			ob["path"] = u.Path
		}
	}
	return nil
}
