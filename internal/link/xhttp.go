package link

import (
	"encoding/json"
	"errors"
	"fmt"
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

// xhttpDefaults are settings the core does not have, with the values that
// change nothing. A link with another value would connect and get no answer,
// so it is turned down with the name of the setting.
var xhttpDefaults = map[string][]string{
	"sessionPlacement":    {"path"},
	"seqPlacement":        {"path"},
	"uplinkDataPlacement": {"body", "auto"},
	"uplinkHTTPMethod":    {"POST"},
}

// xhttpPaddingDetails only count when xPaddingObfsMode is on.
var xhttpPaddingDetails = map[string]bool{
	"xPaddingKey": true, "xPaddingHeader": true, "xPaddingPlacement": true, "xPaddingMethod": true,
}

var xhttpRanges = map[string]string{
	"xPaddingBytes":        "x_padding_bytes",
	"scMaxEachPostBytes":   "sc_max_each_post_bytes",
	"scMinPostsIntervalMs": "sc_min_posts_interval_ms",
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

// buildXHTTP makes the core's transport from the parts of a share link.
// extra is the JSON of the link's "extra" ("" without one).
func buildXHTTP(host, path, mode, extra string) (map[string]any, error) {
	var ex map[string]any
	if extra = strings.TrimSpace(extra); extra != "" {
		if err := json.Unmarshal([]byte(extra), &ex); err != nil {
			return nil, errors.New(i18n.T("XHTTP 的 extra 参数不是有效的 JSON"))
		}
	}
	// extra may repeat what the link says and then wins, as in Xray-core
	for key, target := range map[string]*string{"host": &host, "path": &path, "mode": &mode} {
		if s, ok := ex[key].(string); ok && s != "" {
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

	unsupported := func(name string) error {
		return fmt.Errorf(i18n.T("暂不支持 XHTTP 的 %s 选项"), name)
	}
	keys := make([]string, 0, len(ex))
	for key := range ex {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	obfs, _ := ex["xPaddingObfsMode"].(bool)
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
				return nil, unsupported(key)
			}
			if r != nil {
				t[xhttpRanges[key]] = r
			}
		case key == "noGRPCHeader":
			if on, _ := value.(bool); on {
				t["no_grpc_header"] = true
			}
		case key == "xmux":
			xmux, _ := value.(map[string]any)
			out := map[string]any{}
			for name, v := range xmux {
				if name == "hKeepAlivePeriod" {
					if seconds, _ := v.(float64); seconds > 0 {
						t["idle_timeout"] = strconv.Itoa(int(seconds)) + "s"
					}
					continue
				}
				target := xhttpXmux[name]
				if target == "" {
					if emptyJSON(v) {
						continue
					}
					return nil, unsupported("xmux." + name)
				}
				r, ok := xhttpRange(v)
				if !ok {
					return nil, unsupported("xmux." + name)
				}
				if r != nil {
					out[target] = r
				}
			}
			if out["max_concurrency"] != nil && out["max_connections"] != nil {
				return nil, errors.New(i18n.T("XHTTP 的 maxConnections 与 maxConcurrency 不能同时设置"))
			}
			if len(out) > 0 {
				t["xmux"] = out
			}
		case key == "downloadSettings":
			if !emptyJSON(value) {
				return nil, errors.New(i18n.T("暂不支持 XHTTP 的上下行分离（downloadSettings）"))
			}
		case key == "xPaddingObfsMode":
			if obfs {
				return nil, unsupported(key)
			}
		case xhttpPaddingDetails[key]:
			// read by Xray-core only together with xPaddingObfsMode
		default:
			if emptyJSON(value) {
				continue
			}
			if s, isText := value.(string); isText {
				same := false
				for _, d := range xhttpDefaults[key] {
					same = same || strings.EqualFold(d, s)
				}
				if same {
					continue
				}
			}
			return nil, unsupported(key)
		}
	}
	return t, nil
}

// clashXHTTP reads mihomo's "xhttp-opts".
func clashXHTTP(o cmap) (map[string]any, error) {
	if d := o.m("download-settings"); len(d) > 0 {
		return nil, errors.New(i18n.T("暂不支持 XHTTP 的上下行分离（downloadSettings）"))
	}
	ex := map[string]any{}
	for from, to := range map[string]string{
		"x-padding-bytes": "xPaddingBytes", "sc-max-each-post-bytes": "scMaxEachPostBytes", "sc-min-posts-interval-ms": "scMinPostsIntervalMs",
	} {
		if v, has := o[from]; has {
			ex[to] = jsonNumber(v)
		}
	}
	if o.b("no-grpc-header") {
		ex["noGRPCHeader"] = true
	}
	if headers := o.m("headers"); len(headers) > 0 {
		out := map[string]any{}
		for name := range headers {
			out[name] = headers.s(name)
		}
		ex["headers"] = out
	}
	if reuse := o.m("reuse-settings"); len(reuse) > 0 {
		xmux := map[string]any{}
		for from, to := range map[string]string{
			"max-concurrency": "maxConcurrency", "max-connections": "maxConnections", "c-max-reuse-times": "cMaxReuseTimes",
			"h-max-request-times": "hMaxRequestTimes", "h-max-reusable-secs": "hMaxReusableSecs",
		} {
			if v, has := reuse[from]; has {
				xmux[to] = jsonNumber(v)
			}
		}
		ex["xmux"] = xmux
	}
	extra := ""
	if len(ex) > 0 {
		b, _ := json.Marshal(ex)
		extra = string(b)
	}
	return buildXHTTP(o.s("host"), o.s("path"), o.s("mode"), extra)
}

// jsonNumber gives a YAML number the type a JSON one has.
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
	if boolean(tr, "no_grpc_header") {
		ex["noGRPCHeader"] = true
	}
	if xmux := obj(tr, "xmux"); len(xmux) > 0 {
		out := map[string]any{}
		for from, to := range xhttpXmux {
			if v, has := xmux[to]; has {
				out[from] = v
			}
		}
		if len(out) > 0 {
			ex["xmux"] = out
		}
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
