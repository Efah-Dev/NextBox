package link

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const xhttpID = "11111111-2222-3333-4444-555555555555"

func xhttpTransport(t *testing.T, raw string) (map[string]any, map[string]any) {
	t.Helper()
	n, err := Parse(raw)
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return obj(n.Outbound, "transport"), n.Outbound
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestXHTTPLink(t *testing.T) {
	extra := `{"xPaddingBytes":"100-500","noGRPCHeader":true,"scMaxEachPostBytes":500000,"scMinPostsIntervalMs":{"from":10,"to":20},` +
		`"headers":{"X-A":"1","Host":"other.example.com"},"xmux":{"maxConcurrency":"16-32","hMaxRequestTimes":"600-900","hMaxReusableSecs":0,"hKeepAlivePeriod":30},` +
		`"noSSEHeader":true,"scMaxBufferedPosts":30,"scStreamUpServerSecs":"20-80","sessionIDPlacement":"query","seqPlacement":"","uplinkHTTPMethod":"PUT","xPaddingObfsMode":false,"xPaddingKey":"x_padding","downloadSettings":null}`
	raw := "vless://" + xhttpID + "@203.0.113.1:443?security=reality&sni=www.example.com&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=01&fp=chrome" +
		"&type=xhttp&host=cdn.example.com&path=%2Fxh%3Fed%3D2560&mode=stream-one&extra=" + url.QueryEscape(extra) + "#a"
	tr, ob := xhttpTransport(t, raw)
	want := map[string]any{
		"type": "xhttp", "host": "cdn.example.com", "path": "/xh?ed=2560", "mode": "stream-one",
		"x_padding_bytes": "100-500", "no_grpc_header": true, "sc_max_each_post_bytes": 500000, "sc_min_posts_interval_ms": "10-20",
		"headers": map[string]any{"X-A": "1"}, "idle_timeout": "30s",
		"xmux": map[string]any{"max_concurrency": "16-32", "h_max_request_times": "600-900"},
		// (the padding's key says nothing without the padding's other mode, and is left out)
		"session_placement": "query", "uplink_http_method": "PUT",
	}
	if !sameJSON(tr, want) {
		got, _ := json.Marshal(tr)
		t.Fatalf("transport = %s", got)
	}
	if str(obj(obj(ob, "tls"), "utls"), "fingerprint") != "chrome" || obj(obj(ob, "tls"), "reality") == nil {
		t.Errorf("tls = %v", ob["tls"])
	}

	// the link written back gives the same node, but for what a link cannot say (the keep-alive period)
	out, err := Export("a", ob)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := xhttpTransport(t, out)
	delete(want, "idle_timeout")
	if !sameJSON(again, want) {
		got, _ := json.Marshal(again)
		t.Errorf("after export and import: %s\nlink: %s", got, out)
	}
}

func TestXHTTPLinkPlain(t *testing.T) {
	// nothing but the type: the core's defaults
	tr, ob := xhttpTransport(t, "vless://"+xhttpID+"@example.com:443?security=tls&type=xhttp#a")
	if !reflect.DeepEqual(tr, map[string]any{"type": "xhttp"}) {
		t.Errorf("transport = %v", tr)
	}
	out, err := Export("a", ob)
	if err != nil || !strings.Contains(out, "type=xhttp") || strings.Contains(out, "extra=") || strings.Contains(out, "mode=") {
		t.Errorf("export = %s, %v", out, err)
	}
	// the old name, a mode of "auto", and extra saying what the link says too: the link counts, as in Xray-core
	tr, _ = xhttpTransport(t, "vless://"+xhttpID+"@example.com:443?security=tls&type=splithttp&path=%2Fa&mode=auto&extra="+url.QueryEscape(`{"path":"/b","mode":"packet-up","host":"h.example.com"}`)+"#a")
	if !reflect.DeepEqual(tr, map[string]any{"type": "xhttp", "path": "/a", "host": "h.example.com"}) {
		t.Errorf("transport = %v", tr)
	}
	// no SNI: the host is the site's name
	_, ob = xhttpTransport(t, "vless://"+xhttpID+"@203.0.113.1:443?security=tls&type=xhttp&host=cdn.example.com&path=%2Fx#a")
	if str(obj(ob, "tls"), "server_name") != "cdn.example.com" {
		t.Errorf("tls = %v", ob["tls"])
	}
	// trojan takes the same
	tr, _ = xhttpTransport(t, "trojan://pass@example.com:443?type=xhttp&path=%2Fx&mode=stream-up#a")
	if !reflect.DeepEqual(tr, map[string]any{"type": "xhttp", "path": "/x", "mode": "stream-up"}) {
		t.Errorf("trojan transport = %v", tr)
	}
}

func TestXHTTPOverQUIC(t *testing.T) {
	// HTTP/3: a browser's TLS fingerprint has no meaning on QUIC
	_, ob := xhttpTransport(t, "vless://"+xhttpID+"@example.com:443?security=tls&alpn=h3&fp=chrome&type=xhttp&path=%2Fx#a")
	tls := obj(ob, "tls")
	if tls["utls"] != nil || !reflect.DeepEqual(strList(tls, "alpn"), []string{"h3"}) {
		t.Errorf("tls = %v", tls)
	}
	// with HTTP/2 also offered it is HTTP/2, and the fingerprint stays
	_, ob = xhttpTransport(t, "vless://"+xhttpID+"@example.com:443?security=tls&alpn=h3%2Ch2&fp=chrome&type=xhttp&path=%2Fx#a")
	if obj(ob, "tls")["utls"] == nil {
		t.Errorf("tls = %v", ob["tls"])
	}
	// another transport keeps it too
	_, ob = xhttpTransport(t, "vless://"+xhttpID+"@example.com:443?security=tls&alpn=h3&fp=chrome&type=ws&path=%2Fx#a")
	if obj(ob, "tls")["utls"] == nil {
		t.Errorf("ws tls = %v", ob["tls"])
	}
}

func TestXHTTPVMess(t *testing.T) {
	vmess := func(more string) string {
		return "vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"a","add":"example.com","port":"443","id":"`+xhttpID+`","aid":"0","net":"xhttp","host":"cdn.example.com","path":"/x","tls":"tls"`+more+`}`))
	}
	tr, ob := xhttpTransport(t, vmess(`,"type":"stream-up"`))
	if !reflect.DeepEqual(tr, map[string]any{"type": "xhttp", "host": "cdn.example.com", "path": "/x", "mode": "stream-up"}) {
		t.Errorf("transport = %v", tr)
	}
	out, err := Export("a", ob)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := xhttpTransport(t, out)
	if !reflect.DeepEqual(again, tr) {
		t.Errorf("after export and import: %v", again)
	}
	for _, more := range []string{``, `,"type":"none"`, `,"type":"auto"`, `,"type":"http"`} {
		tr, _ = xhttpTransport(t, vmess(more))
		if !reflect.DeepEqual(tr, map[string]any{"type": "xhttp", "host": "cdn.example.com", "path": "/x"}) {
			t.Errorf("%s: transport = %v", more, tr)
		}
	}
}

func TestXHTTPRefused(t *testing.T) {
	link := func(query string) string {
		return "vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&path=%2Fx" + query + "#a"
	}
	extra := func(json string) string { return link("&extra=" + url.QueryEscape(json)) }
	download := `{"downloadSettings":{"address":"b.example.com","port":443}}`
	for raw, want := range map[string]string{
		link("&mode=stream-down"):                  "模式",
		extra(`{"mode":"sideways"}`):               "模式",
		extra(`{"downloadSettings":{"port":443}}`): "downloadSettings",
		extra(`{"downloadSettings":{"address":"b.example.com","port":443,"network":"ws"}}`):       "downloadSettings",
		extra(`{"downloadSettings":{"address":"b.example.com","port":443,"security":"reality"}}`): "downloadSettings",
		link("&mode=stream-one&extra=" + url.QueryEscape(download)):                               "stream-one",
		extra(`{"sessionIDPlacement":7}`):                                                         "sessionIDPlacement",
		extra(`{"somethingNew":5}`):                                                               "somethingNew",
		extra(`{"xPaddingBytes":"many"}`):                                                         "xPaddingBytes",
		extra(`{"xmux":{"maxConcurrency":1,"maxConnections":2}}`):                                 "maxConnections",
		extra(`{"xmux":{"maxStreams":4}}`):                                                        "xmux.maxStreams",
		extra(`{"xPaddingBytes":`):                                                                "JSON",
	} {
		_, err := Parse(raw)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "XHTTP") {
			t.Errorf("%s: err = %v, want it to mention XHTTP and %s", raw, err, want)
		}
	}
}

func TestXHTTPClash(t *testing.T) {
	text := clashHead + `proxies:
  - name: x1
    type: vless
    server: 203.0.113.1
    port: 443
    uuid: ` + xhttpID + `
    tls: true
    servername: www.example.com
    client-fingerprint: chrome
    reality-opts: {public-key: jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0, short-id: "01"}
    network: xhttp
    xhttp-opts:
      path: /xh
      host: cdn.example.com
      mode: stream-up
      no-grpc-header: true
      x-padding-bytes: "100-500"
      sc-max-each-post-bytes: 500000
      headers: {X-A: "1"}
      reuse-settings: {max-concurrency: "16-32", h-max-request-times: "600-900", h-max-reusable-secs: 0}
  - name: x2
    type: vless
    server: b.example.com
    port: 443
    uuid: ` + xhttpID + `
    tls: true
    network: xhttp
    xhttp-opts:
      path: /xh
      host: up.example.com
      download-settings: {server: c.example.com, port: 8443, path: /down, reuse-settings: {max-connections: 2}}
  - name: x3
    type: vless
    server: b.example.com
    port: 443
    uuid: ` + xhttpID + `
    tls: true
    alpn: [h2]
    network: xhttp
    xhttp-opts:
      path: /xh
      mode: packet-up
      x-padding-obfs-mode: true
      x-padding-key: pad
      x-padding-header: Referer
      x-padding-placement: cookie
      x-padding-method: tokenish
      uplink-http-method: PUT
      session-placement: query
      session-key: sid
      session-table: hex
      session-length: "20-30"
      seq-placement: header
      seq-key: X-Seq
      uplink-data-placement: header
      uplink-data-key: X-Data
      uplink-chunk-size: 4096
      reuse-settings: {max-connections: "2", h-keep-alive-period: 30}
      download-settings:
        server: 203.0.113.9
        port: 443
        servername: www.example.org
        client-fingerprint: firefox
        reality-opts: {public-key: jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0, short-id: "02"}
        host: d.example.com
  - name: x4
    type: vless
    server: b.example.com
    port: 443
    uuid: ` + xhttpID + `
    tls: true
    network: xhttp
    xhttp-opts:
      path: /xh
      download-settings: {server: c.example.com, port: 443, ech-opts: {enable: true}}
  - name: x5
    type: vless
    server: b.example.com
    port: 443
    uuid: ` + xhttpID + `
    tls: true
    network: xhttp
    xhttp-opts:
      path: /xh
      mode: stream-one
      download-settings: {server: c.example.com, port: 443}
`
	nodes, skipped, err := ParseContent(text)
	if err != nil || len(nodes) != 3 {
		t.Fatalf("nodes = %d, skipped = %v, err = %v", len(nodes), skipped, err)
	}
	want := map[string]any{
		"type": "xhttp", "host": "cdn.example.com", "path": "/xh", "mode": "stream-up", "no_grpc_header": true,
		"x_padding_bytes": "100-500", "sc_max_each_post_bytes": 500000, "headers": map[string]any{"X-A": "1"},
		"xmux": map[string]any{"max_concurrency": "16-32", "h_max_request_times": "600-900"},
	}
	if tr := obj(nodes[0].Outbound, "transport"); !sameJSON(tr, want) {
		got, _ := json.Marshal(tr)
		t.Errorf("transport = %s", got)
	}
	// what the download leaves out is the proxy's own
	want = map[string]any{
		"type": "xhttp", "host": "up.example.com", "path": "/xh",
		"download": map[string]any{
			"server": "c.example.com", "server_port": 8443, "host": "up.example.com", "path": "/down",
			"tls":  map[string]any{"enabled": true, "server_name": "up.example.com"},
			"xmux": map[string]any{"max_connections": 2},
		},
	}
	if tr := obj(nodes[1].Outbound, "transport"); !sameJSON(tr, want) {
		got, _ := json.Marshal(tr)
		t.Errorf("x2: transport = %s", got)
	}
	// mihomo's names for how the requests are made up; REALITY on the download only
	want = map[string]any{
		"type": "xhttp", "path": "/xh", "mode": "packet-up", "idle_timeout": "30s",
		"x_padding_obfs_mode": true, "x_padding_key": "pad", "x_padding_header": "Referer", "x_padding_placement": "cookie", "x_padding_method": "tokenish",
		"uplink_http_method": "PUT", "session_placement": "query", "session_key": "sid", "session_id_table": "hex", "session_id_length": "20-30",
		"seq_placement": "header", "seq_key": "X-Seq", "uplink_data_placement": "header", "uplink_data_key": "X-Data", "uplink_chunk_size": 4096,
		"xmux": map[string]any{"max_connections": 2},
		"download": map[string]any{
			"server": "203.0.113.9", "server_port": 443, "host": "d.example.com", "path": "/xh",
			"tls": map[string]any{
				"enabled": true, "server_name": "www.example.org", "alpn": []any{"h2"},
				"reality": map[string]any{"enabled": true, "public_key": "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0", "short_id": "02"},
				"utls":    map[string]any{"enabled": true, "fingerprint": "firefox"},
			},
		},
	}
	if tr := obj(nodes[2].Outbound, "transport"); !sameJSON(tr, want) {
		got, _ := json.Marshal(tr)
		t.Errorf("x3: transport = %s", got)
	}
	if len(skipped) != 2 || !strings.Contains(skipped[0], "x4") || !strings.Contains(skipped[0], "ech-opts") || !strings.Contains(skipped[1], "x5") {
		t.Errorf("skipped = %v", skipped)
	}
	// what was read is what the core takes
	core, _ := filepath.Abs("../../build/bin/core/NextBoxCore.exe")
	if _, err := os.Stat(core); err != nil {
		t.Skip("no core at ", core)
	}
	for _, n := range nodes {
		ob := ForCore(n.Outbound)
		ob["tag"] = "t"
		content, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "outbounds": []any{ob}})
		file := filepath.Join(t.TempDir(), "c.json")
		os.WriteFile(file, content, 0o600)
		if out, err := exec.Command(core, "check", "-c", file).CombinedOutput(); err != nil || strings.Contains(string(out), "deprecated") {
			t.Errorf("%s: the core says: %s\n%s", n.Name, strings.TrimSpace(string(out)), content)
		}
	}
}

// Every form the importer writes must be one the core accepts.
func TestXHTTPCoreAccepts(t *testing.T) {
	core, _ := filepath.Abs("../../build/bin/core/NextBoxCore.exe")
	if _, err := os.Stat(core); err != nil {
		t.Skip("no core at ", core)
	}
	reality := "security=reality&sni=www.example.com&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=01&fp=chrome"
	extra := url.QueryEscape(`{"xPaddingBytes":"100-500","noGRPCHeader":true,"scMaxEachPostBytes":500000,"scMinPostsIntervalMs":"10-20","headers":{"X-A":"1"},"xmux":{"maxConcurrency":"16-32","cMaxReuseTimes":64,"hMaxRequestTimes":"600-900","hMaxReusableSecs":"1800-3000","hKeepAlivePeriod":30}}`)
	links := map[string]string{
		"plain":            "vless://" + xhttpID + "@example.com:80?security=none&type=xhttp&path=%2Fx#a",
		"tls":              "vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&host=cdn.example.com&path=%2Fx&mode=packet-up#a",
		"tls fp":           "vless://" + xhttpID + "@example.com:443?security=tls&fp=chrome&alpn=h2%2Chttp%2F1.1&type=xhttp&path=%2Fx&mode=stream-up#a",
		"http1":            "vless://" + xhttpID + "@example.com:443?security=tls&alpn=http%2F1.1&type=xhttp&path=%2Fx#a",
		"http3":            "vless://" + xhttpID + "@example.com:443?security=tls&alpn=h3&fp=chrome&type=xhttp&path=%2Fx#a",
		"reality":          "vless://" + xhttpID + "@203.0.113.1:443?" + reality + "&type=xhttp&path=%2Fx#a",
		"all options":      "vless://" + xhttpID + "@203.0.113.1:443?" + reality + "&type=xhttp&path=%2Fx&mode=stream-one&extra=" + extra + "#a",
		"connections":      "vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&path=%2Fx&extra=" + url.QueryEscape(`{"xmux":{"maxConnections":4}}`) + "#a",
		"encryption":       "vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&path=%2Fx&encryption=mlkem768x25519plus.native.0rtt.f6Un7ZMI5AubhgzlXUFCBr22qRLjMgWyEafCuBicdm8#a",
		"trojan":           "trojan://pass@example.com:443?type=xhttp&path=%2Fx&mode=stream-one#a",
		"shape":            "vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&path=%2Fx&mode=packet-up&extra=" + url.QueryEscape(`{"uplinkHTTPMethod":"GET","sessionIDPlacement":"cookie","sessionIDKey":"sid","sessionIDTable":"hex","sessionIDLength":"20-30","seqPlacement":"header","uplinkDataPlacement":"header","uplinkChunkSize":"1000-2000","xPaddingObfsMode":true,"xPaddingPlacement":"cookie","xPaddingMethod":"tokenish"}`) + "#a",
		"download reality": "vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&path=%2Fx&extra=" + url.QueryEscape(`{"downloadSettings":{"address":"203.0.113.9","port":8443,"security":"reality","realitySettings":{"serverName":"www.example.org","password":"jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0","shortId":"02"},"xhttpSettings":{"host":"d.example.com","path":"/d","extra":{"xmux":{"maxConnections":2}}}}}`) + "#a",
		"download tls":     "vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&path=%2Fx&mode=stream-up&extra=" + url.QueryEscape(`{"downloadSettings":{"address":"down.example.com","port":443,"security":"tls","tlsSettings":{"alpn":["h3"],"fingerprint":"chrome"}}}`) + "#a",
		"download plain":   "vless://" + xhttpID + "@example.com:80?security=none&type=xhttp&path=%2Fx&extra=" + url.QueryEscape(`{"downloadSettings":{"address":"203.0.113.9","port":8080}}`) + "#a",
		"vmess":            "vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"a","add":"example.com","port":"443","id":"`+xhttpID+`","aid":"0","net":"xhttp","path":"/x","type":"packet-up","tls":"tls"}`)),
	}
	dir := t.TempDir()
	for name, raw := range links {
		n, err := Parse(raw)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		ob := ForCore(n.Outbound)
		ob["tag"] = "t"
		content, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "outbounds": []any{ob}})
		file := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".json")
		os.WriteFile(file, content, 0o600)
		out, err := exec.Command(core, "check", "-c", file).CombinedOutput()
		if err != nil || strings.Contains(string(out), "deprecated") {
			t.Errorf("%s: the core says: %s\n%s", name, strings.TrimSpace(string(out)), content)
		}
	}
}

// How the requests are made up, and the download from another server.
func TestXHTTPShapeAndDownload(t *testing.T) {
	extra := `{"uplinkHTTPMethod":"GET","sessionIDPlacement":"cookie","sessionIDKey":"sid","sessionIDTable":"hex","sessionIDLength":"20-30",` +
		`"seqPlacement":"header","seqKey":"X-N","uplinkDataPlacement":"header","uplinkDataKey":"X-D","uplinkChunkSize":{"from":1000,"to":2000},` +
		`"xPaddingObfsMode":true,"xPaddingKey":"p","xPaddingHeader":"X-Pad","xPaddingPlacement":"header","xPaddingMethod":"tokenish",` +
		`"downloadSettings":{"address":"203.0.113.9","port":8443,"network":"xhttp","security":"reality",` +
		`"realitySettings":{"serverName":"www.example.org","fingerprint":"firefox","password":"jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0","shortId":"02"},` +
		`"xhttpSettings":{"host":"down.example.com","path":"/down","extra":{"xmux":{"maxConnections":2}}}}}`
	raw := "vless://" + xhttpID + "@example.com:443?security=tls&type=xhttp&path=%2Fx&mode=packet-up&extra=" + url.QueryEscape(extra) + "#a"
	tr, ob := xhttpTransport(t, raw)
	want := map[string]any{
		"type": "xhttp", "path": "/x", "mode": "packet-up",
		"uplink_http_method": "GET", "session_placement": "cookie", "session_key": "sid", "session_id_table": "hex", "session_id_length": "20-30",
		"seq_placement": "header", "seq_key": "X-N", "uplink_data_placement": "header", "uplink_data_key": "X-D", "uplink_chunk_size": "1000-2000",
		"x_padding_obfs_mode": true, "x_padding_key": "p", "x_padding_header": "X-Pad", "x_padding_placement": "header", "x_padding_method": "tokenish",
		"download": map[string]any{
			"server": "203.0.113.9", "server_port": 8443, "host": "down.example.com", "path": "/down",
			"xmux": map[string]any{"max_connections": 2},
			"tls": map[string]any{
				"enabled": true, "server_name": "www.example.org",
				"reality": map[string]any{"enabled": true, "public_key": "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0", "short_id": "02"},
				"utls":    map[string]any{"enabled": true, "fingerprint": "firefox"},
			},
		},
	}
	if !sameJSON(tr, want) {
		got, _ := json.Marshal(tr)
		t.Fatalf("transport = %s", got)
	}
	out, err := Export("a", ob)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := xhttpTransport(t, out)
	if !sameJSON(again, want) {
		got, _ := json.Marshal(again)
		t.Errorf("after export and import: %s\nlink: %s", got, out)
	}

	// a download over TLS, with a name for a server; and one without TLS
	extra = `{"downloadSettings":{"address":"down.example.com","port":443,"security":"tls","tlsSettings":{"allowInsecure":true,"alpn":["h3"],"fingerprint":"chrome"}}}`
	tr, ob = xhttpTransport(t, "vless://"+xhttpID+"@example.com:443?security=tls&type=xhttp&path=%2Fx&extra="+url.QueryEscape(extra)+"#a")
	download := obj(tr, "download")
	tls := obj(download, "tls")
	// HTTP/3 for the download: no browser fingerprint on QUIC
	if str(tls, "server_name") != "down.example.com" || !boolean(tls, "insecure") || tls["utls"] != nil || !reflect.DeepEqual(strList(tls, "alpn"), []string{"h3"}) {
		t.Errorf("download tls = %v", tls)
	}
	out, err = Export("a", ob)
	if err != nil {
		t.Fatal(err)
	}
	again, _ = xhttpTransport(t, out)
	if !sameJSON(again, tr) {
		t.Errorf("after export and import: %v", again)
	}
	tr, _ = xhttpTransport(t, "vless://"+xhttpID+"@example.com:80?security=none&type=xhttp&path=%2Fx&extra="+url.QueryEscape(`{"downloadSettings":{"address":"203.0.113.9","port":8080}}`)+"#a")
	if !sameJSON(obj(tr, "download"), map[string]any{"server": "203.0.113.9", "server_port": 8080}) {
		t.Errorf("plain download = %v", tr["download"])
	}
}
