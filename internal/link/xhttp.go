package link

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
)

// XHTTP (SplitHTTP) is Xray-core's transport over ordinary HTTP requests;
// NextBox-core has its client side. A share link names the host, the path and
// the mode, and carries everything else as JSON in "extra", in Xray-core's
// names; the core takes the same in sing-box's style.

// xhttpServerOnly are the settings of "extra" that only the server reads.
var xhttpServerOnly = map[string]bool{
	"noSSEHeader": true, "scMaxBufferedPosts": true, "scStreamUpServerSecs": true, "serverMaxHeaderBytes": true,
}

// xhttpRanges are the settings that are a number or a range, with the core's
// names.
var xhttpRanges = map[string]string{
	"xPaddingBytes":        "x_padding_bytes",
	"scMaxEachPostBytes":   "sc_max_each_post_bytes",
	"scMinPostsIntervalMs": "sc_min_posts_interval_ms",
	"sessionIDLength":      "session_id_length",
	"uplinkChunkSize":      "uplink_chunk_size",
}

// xhttpTexts are the settings that are a word, with the core's names.
var xhttpTexts = map[string]string{
	"uplinkHTTPMethod":    "uplink_http_method",
	"sessionIDPlacement":  "session_placement",
	"sessionIDKey":        "session_key",
	"sessionIDTable":      "session_id_table",
	"seqPlacement":        "seq_placement",
	"seqKey":              "seq_key",
	"uplinkDataPlacement": "uplink_data_placement",
	"uplinkDataKey":       "uplink_data_key",
	"xPaddingKey":         "x_padding_key",
	"xPaddingHeader":      "x_padding_header",
	"xPaddingPlacement":   "x_padding_placement",
	"xPaddingMethod":      "x_padding_method",
}

var xhttpXmux = map[string]string{
	"maxConcurrency":   "max_concurrency",
	"maxConnections":   "max_connections",
	"cMaxReuseTimes":   "c_max_reuse_times",
	"hMaxRequestTimes": "h_max_request_times",
	"hMaxReusableSecs": "h_max_reusable_secs",
}

func xhttpMode(mode string) (string, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch mode {
	case "", "auto", "none":
		return "", nil
	case "packet-up", "stream-up", "stream-one":
		return mode, nil
	}
	return "", errors.New(i18n.T("XHTTP 模式无法识别：") + mode)
}

// xhttpRange reads a number, "from-to" or {"from": …, "to": …} and gives it
// as the core takes it: a number, or "from-to". ok is false for anything
// else; a range of nothing but zero is given as nil.
func xhttpRange(v any) (value any, ok bool) {
	var from, to int
	switch x := v.(type) {
	case nil:
		return nil, true
	case float64:
		from, to = int(x), int(x)
	case int:
		from, to = x, x
	case string:
		a, b, isRange := strings.Cut(strings.TrimSpace(x), "-")
		if !isRange {
			b = a
		}
		var errA, errB error
		from, errA = strconv.Atoi(strings.TrimSpace(a))
		to, errB = strconv.Atoi(strings.TrimSpace(b))
		if errA != nil || errB != nil {
			return nil, false
		}
	case map[string]any:
		f, okF := x["from"].(float64)
		t, okT := x["to"].(float64)
		if !okF || !okT {
			return nil, false
		}
		from, to = int(f), int(t)
	default:
		return nil, false
	}
	if from < 0 || to < from {
		return nil, false
	}
	if to == 0 {
		return nil, true
	}
	if from == to {
		return from, true
	}
	return strconv.Itoa(from) + "-" + strconv.Itoa(to), true
}

// empty says whether a JSON value is the zero of its kind.
func emptyJSON(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case float64:
		return x == 0
	case map[string]any:
		return len(x) == 0
	case []any:
		return len(x) == 0
	}
	return false
}

func xhttpUnsupported(name string) error {
	return fmt.Errorf(i18n.T("暂不支持 XHTTP 的 %s 选项"), name)
}

// xhttpXmuxOptions reads Xray-core's "xmux". idleTimeout is its keep-alive
// period, which the core has as a setting of the transport.
func xhttpXmuxOptions(value any) (out map[string]any, idleTimeout string, err error) {
	xmux, _ := value.(map[string]any)
	out = map[string]any{}
	for name, v := range xmux {
		if name == "hKeepAlivePeriod" {
			if seconds, _ := v.(float64); seconds > 0 {
				idleTimeout = strconv.Itoa(int(seconds)) + "s"
			}
			continue
		}
		target := xhttpXmux[name]
		if target == "" {
			if emptyJSON(v) {
				continue
			}
			return nil, "", xhttpUnsupported("xmux." + name)
		}
		r, ok := xhttpRange(v)
		if !ok {
			return nil, "", xhttpUnsupported("xmux." + name)
		}
		if r != nil {
			out[target] = r
		}
	}
	if out["max_concurrency"] != nil && out["max_connections"] != nil {
		return nil, "", errors.New(i18n.T("XHTTP 的 maxConnections 与 maxConcurrency 不能同时设置"))
	}
	return out, idleTimeout, nil
}

// xhttpDownload reads Xray-core's "downloadSettings": the other server that
// a connection's download comes from, with its own TLS.
func xhttpDownload(value any) (map[string]any, error) {
	settings, _ := value.(map[string]any)
	bad := func(what string) error {
		return errors.New(i18n.T("XHTTP 的 downloadSettings 无法识别：") + what)
	}
	server, _ := settings["address"].(string)
	port, _ := settings["port"].(float64)
	if server == "" || port < 1 || port > 65535 {
		return nil, bad("address / port")
	}
	if network, _ := settings["network"].(string); network != "" && network != "xhttp" && network != "splithttp" {
		return nil, bad("network " + network)
	}
	out := map[string]any{"server": server, "server_port": int(port)}
	text := func(m map[string]any, keys ...string) string {
		for _, key := range keys {
			if s, _ := m[key].(string); s != "" {
				return s
			}
		}
		return ""
	}
	security, _ := settings["security"].(string)
	switch strings.ToLower(security) {
	case "", "none":
	case "tls":
		t, _ := settings["tlsSettings"].(map[string]any)
		tls := map[string]any{"enabled": true}
		if name := text(t, "serverName"); name != "" {
			tls["server_name"] = name
		} else if net.ParseIP(server) == nil {
			tls["server_name"] = server
		}
		if insecure, _ := t["allowInsecure"].(bool); insecure {
			tls["insecure"] = true
		}
		if list, _ := t["alpn"].([]any); len(list) > 0 {
			tls["alpn"] = list
		}
		if fp := text(t, "fingerprint"); fp != "" {
			tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
		}
		out["tls"] = tls
	case "reality":
		r, _ := settings["realitySettings"].(map[string]any)
		key := text(r, "password", "publicKey")
		if key == "" {
			return nil, bad("realitySettings")
		}
		reality := map[string]any{"enabled": true, "public_key": key}
		if sid := text(r, "shortId"); sid != "" {
			reality["short_id"] = sid
		}
		tls := map[string]any{
			"enabled": true, "reality": reality,
			"utls": map[string]any{"enabled": true, "fingerprint": firstNonEmpty(text(r, "fingerprint"), "chrome")},
		}
		if name := text(r, "serverName"); name != "" {
			tls["server_name"] = name
		}
		out["tls"] = tls
	default:
		return nil, bad("security " + security)
	}
	if x, _ := settings["xhttpSettings"].(map[string]any); x != nil {
		if host := text(x, "host"); host != "" {
			out["host"] = host
		}
		if path := text(x, "path"); path != "" {
			out["path"] = path
		}
		if nested, _ := x["extra"].(map[string]any); nested != nil {
			x = nested
		}
		if !emptyJSON(x["xmux"]) {
			xmux, _, err := xhttpXmuxOptions(x["xmux"])
			if err != nil {
				return nil, err
			}
			if len(xmux) > 0 {
				out["xmux"] = xmux
			}
		}
	}
	// HTTP/3 for the download: no browser fingerprint on QUIC
	if tls, _ := out["tls"].(map[string]any); tls != nil {
		if alpn, _ := tls["alpn"].([]any); len(alpn) == 1 && alpn[0] == "h3" {
			delete(tls, "utls")
		}
	}
	return out, nil
}

// buildXHTTP makes the core's transport from the parts of a share link.
// extra is the JSON of the link's "extra" ("" without one). What the link
// itself says about host, path and mode counts before what "extra" says, as
// in Xray-core.
func buildXHTTP(host, path, mode, extra string) (map[string]any, error) {
	var ex map[string]any
	if extra = strings.TrimSpace(extra); extra != "" {
		if err := json.Unmarshal([]byte(extra), &ex); err != nil {
			return nil, errors.New(i18n.T("XHTTP 的 extra 参数不是有效的 JSON"))
		}
	}
	for key, target := range map[string]*string{"host": &host, "path": &path, "mode": &mode} {
		if s, ok := ex[key].(string); ok && s != "" && *target == "" {
			*target = s
		}
		delete(ex, key)
	}
	mode, err := xhttpMode(mode)
	if err != nil {
		return nil, err
	}
	t := map[string]any{"type": "xhttp"}
	if host = strings.TrimSpace(host); host != "" {
		t["host"] = host
	}
	if path != "" {
		t["path"] = path
	}
	if mode != "" {
		t["mode"] = mode
	}

	keys := make([]string, 0, len(ex))
	for key := range ex {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := ex[key]
		switch {
		case xhttpServerOnly[key]:
		case key == "headers":
			headers, _ := value.(map[string]any)
			out := map[string]any{}
			for name, v := range headers {
				s, isText := v.(string)
				if !isText || s == "" {
					continue
				}
				if strings.EqualFold(name, "Host") {
					if _, has := t["host"]; !has {
						t["host"] = s
					}
					continue
				}
				out[name] = s
			}
			if len(out) > 0 {
				t["headers"] = out
			}
		case xhttpRanges[key] != "":
			r, ok := xhttpRange(value)
			if !ok {
				return nil, xhttpUnsupported(key)
			}
			if r != nil {
				t[xhttpRanges[key]] = r
			}
		case xhttpTexts[key] != "":
			s, isText := value.(string)
			if !isText && value != nil {
				return nil, xhttpUnsupported(key)
			}
			if s != "" {
				t[xhttpTexts[key]] = s
			}
		case key == "noGRPCHeader":
			if on, _ := value.(bool); on {
				t["no_grpc_header"] = true
			}
		case key == "xPaddingObfsMode":
			if on, _ := value.(bool); on {
				t["x_padding_obfs_mode"] = true
			}
		case key == "xmux":
			xmux, idleTimeout, err := xhttpXmuxOptions(value)
			if err != nil {
				return nil, err
			}
			if idleTimeout != "" {
				t["idle_timeout"] = idleTimeout
			}
			if len(xmux) > 0 {
				t["xmux"] = xmux
			}
		case key == "downloadSettings":
			if emptyJSON(value) {
				continue
			}
			download, err := xhttpDownload(value)
			if err != nil {
				return nil, err
			}
			t["download"] = download
		default:
			if emptyJSON(value) {
				continue
			}
			return nil, xhttpUnsupported(key)
		}
	}
	if t["download"] != nil && t["mode"] == "stream-one" {
		return nil, errors.New(i18n.T("XHTTP 的 stream-one 模式不能与上下行分离同时使用"))
	}
	// what only counts in the padding's other mode says nothing without it
	if t["x_padding_obfs_mode"] == nil {
		for _, key := range []string{"x_padding_key", "x_padding_header", "x_padding_placement", "x_padding_method"} {
			delete(t, key)
		}
	}
	return t, nil
}

// clashXHTTP reads the XHTTP transport of a Clash (mihomo) proxy: xhttp-opts,
// with mihomo's names for Xray's settings (adapter/outbound/vless.go,
// XHTTPOptions).
func clashXHTTP(p cmap) (map[string]any, error) {
	o := p.m("xhttp-opts")
	ex := map[string]any{}
	for from, to := range map[string]string{
		"x-padding-bytes": "xPaddingBytes", "sc-max-each-post-bytes": "scMaxEachPostBytes", "sc-min-posts-interval-ms": "scMinPostsIntervalMs",
		"session-length": "sessionIDLength", "uplink-chunk-size": "uplinkChunkSize",
	} {
		if v, has := o[from]; has {
			ex[to] = jsonNumber(v)
		}
	}
	for from, to := range map[string]string{
		"x-padding-key": "xPaddingKey", "x-padding-header": "xPaddingHeader", "x-padding-placement": "xPaddingPlacement", "x-padding-method": "xPaddingMethod",
		"uplink-http-method": "uplinkHTTPMethod", "session-placement": "sessionIDPlacement", "session-key": "sessionIDKey", "session-table": "sessionIDTable",
		"seq-placement": "seqPlacement", "seq-key": "seqKey", "uplink-data-placement": "uplinkDataPlacement", "uplink-data-key": "uplinkDataKey",
	} {
		if s := o.s(from); s != "" {
			ex[to] = s
		}
	}
	if o.b("no-grpc-header") {
		ex["noGRPCHeader"] = true
	}
	if o.b("x-padding-obfs-mode") {
		ex["xPaddingObfsMode"] = true
	}
	if headers := o.m("headers"); len(headers) > 0 {
		out := map[string]any{}
		for name := range headers {
			out[name] = headers.s(name)
		}
		ex["headers"] = out
	}
	if reuse := o.m("reuse-settings"); len(reuse) > 0 {
		ex["xmux"] = clashXmux(reuse)
	}
	extra := ""
	if len(ex) > 0 {
		b, _ := json.Marshal(ex)
		extra = string(b)
	}
	t, err := buildXHTTP(o.s("host"), o.s("path"), o.s("mode"), extra)
	if err != nil {
		return nil, err
	}
	if ds := o.m("download-settings"); len(ds) > 0 {
		if t["mode"] == "stream-one" {
			return nil, errors.New(i18n.T("XHTTP 的 stream-one 模式不能与上下行分离同时使用"))
		}
		download, err := clashXHTTPDownload(p, o, ds)
		if err != nil {
			return nil, err
		}
		t["download"] = download
	}
	return t, nil
}

// clashXmux turns mihomo's reuse-settings into Xray's XMUX.
func clashXmux(reuse cmap) map[string]any {
	xmux := map[string]any{}
	for from, to := range map[string]string{
		"max-concurrency": "maxConcurrency", "max-connections": "maxConnections", "c-max-reuse-times": "cMaxReuseTimes",
		"h-max-request-times": "hMaxRequestTimes", "h-max-reusable-secs": "hMaxReusableSecs", "h-keep-alive-period": "hKeepAlivePeriod",
	} {
		if v, has := reuse[from]; has {
			xmux[to] = jsonNumber(v)
		}
	}
	return xmux
}

// clashXHTTPDownload reads download-settings: the server the answers come
// from. As in mihomo, what is left out is the proxy's own (server, port, TLS,
// server name, fingerprints, host, path), except REALITY, which counts only
// when it is written here.
func clashXHTTPDownload(p, o, ds cmap) (map[string]any, error) {
	for _, key := range []string{"ech-opts", "shadow-tls-opts", "restls-opts", "jls-opts"} {
		if len(ds.m(key)) > 0 {
			return nil, xhttpUnsupported("download-settings." + key)
		}
	}
	host, path := firstNonEmpty(ds.s("host"), o.s("host")), firstNonEmpty(ds.s("path"), o.s("path"))
	d := cmap{"network": "xhttp", "xhttp-opts": map[string]any{"host": host}}
	for _, key := range []string{"server", "port", "tls", "alpn", "skip-cert-verify", "fingerprint", "servername", "client-fingerprint"} {
		if v, has := ds[key]; has {
			d[key] = v
		} else if v, has := p[key]; has {
			d[key] = v
		}
	}
	if r := ds.m("reality-opts"); len(r) > 0 {
		d["reality-opts"] = map[string]any(r)
	}
	server, port := d.s("server"), d.i("port")
	if server == "" || port < 1 || port > 65535 {
		return nil, errors.New(i18n.T("XHTTP 的 downloadSettings 无法识别：") + "server / port")
	}
	if own := ds.m("headers"); own != nil {
		main := o.m("headers")
		same := len(own) == len(main)
		for name := range own {
			same = same && own.s(name) == main.s(name)
		}
		if !same {
			return nil, xhttpUnsupported("download-settings.headers")
		}
	}
	out := map[string]any{"server": server, "server_port": port}
	if tls := clashTLS(d, server, false); tls != nil {
		// HTTP/3 for the download: no browser fingerprint on QUIC
		if alpn, _ := tls["alpn"].([]string); len(alpn) == 1 && alpn[0] == "h3" {
			delete(tls, "utls")
		}
		out["tls"] = tls
	}
	if host != "" {
		out["host"] = host
	}
	if path != "" {
		out["path"] = path
	}
	if reuse := ds.m("reuse-settings"); len(reuse) > 0 {
		xmux, _, err := xhttpXmuxOptions(clashXmux(reuse))
		if err != nil {
			return nil, err
		}
		if len(xmux) > 0 {
			out["xmux"] = xmux
		}
	}
	return out, nil
}

func jsonNumber(v any) any {
	switch x := v.(type) {
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	}
	return v
}

// exportXHTTP writes an XHTTP transport into the query of a share link.
func exportXHTTP(tr map[string]any, q url.Values) {
	q.Set("type", "xhttp")
	if host := str(tr, "host"); host != "" {
		q.Set("host", host)
	}
	if path := str(tr, "path"); path != "" {
		q.Set("path", path)
	}
	if mode := str(tr, "mode"); mode != "" {
		q.Set("mode", mode)
	}
	if extra := xhttpExtra(tr); extra != "" {
		q.Set("extra", extra)
	}
}

func xhttpXmuxExtra(xmux map[string]any) map[string]any {
	out := map[string]any{}
	for from, to := range xhttpXmux {
		if v, has := xmux[to]; has {
			out[from] = v
		}
	}
	return out
}

// xhttpExtra is the "extra" of a share link for the settings beyond host,
// path and mode ("" when there are none).
func xhttpExtra(tr map[string]any) string {
	ex := map[string]any{}
	if headers := obj(tr, "headers"); len(headers) > 0 {
		ex["headers"] = headers
	}
	for from, to := range xhttpRanges {
		if v, has := tr[to]; has {
			ex[from] = v
		}
	}
	for from, to := range xhttpTexts {
		if v := str(tr, to); v != "" {
			ex[from] = v
		}
	}
	if boolean(tr, "no_grpc_header") {
		ex["noGRPCHeader"] = true
	}
	if boolean(tr, "x_padding_obfs_mode") {
		ex["xPaddingObfsMode"] = true
	}
	if xmux := xhttpXmuxExtra(obj(tr, "xmux")); len(xmux) > 0 {
		ex["xmux"] = xmux
	}
	if d := obj(tr, "download"); d != nil {
		settings := map[string]any{"address": str(d, "server"), "port": num(d, "server_port"), "network": "xhttp", "security": "none"}
		if tls := obj(d, "tls"); tls != nil && boolean(tls, "enabled") {
			if r := obj(tls, "reality"); r != nil && boolean(r, "enabled") {
				reality := map[string]any{"serverName": str(tls, "server_name"), "password": str(r, "public_key"), "shortId": str(r, "short_id")}
				if u := obj(tls, "utls"); u != nil {
					reality["fingerprint"] = str(u, "fingerprint")
				}
				settings["security"], settings["realitySettings"] = "reality", reality
			} else {
				t := map[string]any{"serverName": str(tls, "server_name")}
				if boolean(tls, "insecure") {
					t["allowInsecure"] = true
				}
				if alpn := strList(tls, "alpn"); len(alpn) > 0 {
					t["alpn"] = alpn
				}
				if u := obj(tls, "utls"); u != nil {
					t["fingerprint"] = str(u, "fingerprint")
				}
				settings["security"], settings["tlsSettings"] = "tls", t
			}
		}
		x := map[string]any{}
		if host := str(d, "host"); host != "" {
			x["host"] = host
		}
		if path := str(d, "path"); path != "" {
			x["path"] = path
		}
		if xmux := xhttpXmuxExtra(obj(d, "xmux")); len(xmux) > 0 {
			x["xmux"] = xmux
		}
		if len(x) > 0 {
			settings["xhttpSettings"] = x
		}
		ex["downloadSettings"] = settings
	}
	if len(ex) == 0 {
		return ""
	}
	b, _ := json.Marshal(ex)
	return string(b)
}

// xhttpOverQUIC says whether an XHTTP node goes over HTTP/3, which is when
// ALPN names h3 and nothing else. A browser's TLS fingerprint has no meaning
// there, and the core would refuse it.
func xhttpOverQUIC(ob map[string]any) bool {
	if str(obj(ob, "transport"), "type") != "xhttp" {
		return false
	}
	alpn := strList(obj(ob, "tls"), "alpn")
	return len(alpn) == 1 && alpn[0] == "h3"
}
