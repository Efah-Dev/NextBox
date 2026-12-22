package sub

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const links = "ss://YWVzLTI1Ni1nY206cGFzcw@1.2.3.4:8388#first\n" +
	"trojan://pass@example.com:443#second\n"

// A Clash subscription whose nodes are in proxy-providers gets them
// downloaded, filtered as the provider says; a failing provider is skipped.
func TestFetchProviders(t *testing.T) {
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/clash":
			w.Write([]byte("mixed-port: 7890\nproxy-providers:\n" +
				"  hk: {type: http, url: '" + srvURL + "/p1', filter: 'HK'}\n" +
				"  all: {type: http, url: '" + srvURL + "/p2'}\n" +
				"  bad: {type: http, url: '" + srvURL + "/gone'}\n" +
				"proxy-groups:\n  - {name: Proxy, type: select, use: [hk, all]}\n"))
		case "/p1":
			w.Write([]byte("proxies:\n  - {name: HK 1, type: trojan, server: h.example, port: 443, password: p}\n" +
				"  - {name: US 1, type: trojan, server: u.example, port: 443, password: p}\n"))
		case "/p2":
			w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(links))))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL
	res, err := Fetch(context.Background(), srv.URL+"/clash", "clash.meta", "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range res.Nodes {
		names = append(names, n.Name)
	}
	if strings.Join(names, ",") != "first,second,HK 1" {
		t.Errorf("nodes: %v", names)
	}
	if len(res.Skipped) != 1 || !strings.HasPrefix(res.Skipped[0], "bad：") {
		t.Errorf("skipped: %v", res.Skipped)
	}
}

func TestFetch(t *testing.T) {
	var gotUA atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA.Store(r.UserAgent())
		switch r.URL.Path {
		case "/base64":
			w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=1000; expire=1767225600")
			w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(links))))
		case "/plain":
			w.Write([]byte(links))
		case "/gone":
			http.NotFound(w, r)
		default:
			w.Write([]byte("<html>not a subscription</html>"))
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	res, err := Fetch(ctx, "  "+srv.URL+"/base64\n", "TestAgent/1.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Nodes) != 2 || res.Nodes[0].Name != "first" || res.Nodes[1].Type() != "trojan" {
		t.Fatalf("nodes: %+v", res.Nodes)
	}
	if u := res.Usage; u == nil || u.Upload != 1 || u.Download != 2 || u.Total != 1000 || u.Expire != 1767225600 {
		t.Errorf("usage: %+v", res.Usage)
	}
	if gotUA.Load() != "TestAgent/1.0" {
		t.Errorf("User-Agent sent: %v", gotUA.Load())
	}

	res, err = Fetch(ctx, srv.URL+"/plain", "x", "")
	if err != nil || len(res.Nodes) != 2 || res.Usage != nil {
		t.Errorf("plain list: %+v, %v", res, err)
	}

	if _, err := Fetch(ctx, srv.URL+"/gone", "x", ""); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("HTTP 404 was not reported: %v", err)
	}
	if _, err := Fetch(ctx, srv.URL+"/html", "x", ""); err == nil {
		t.Error("content without nodes did not fail")
	}
}

// With a proxy given, the request has to go through it.
func TestFetchThroughProxy(t *testing.T) {
	var viaProxy atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// a plain-HTTP proxy receives the absolute URL of the target
		viaProxy.Store(r.URL.Host == "subscription.invalid")
		w.Write([]byte(links))
	}))
	defer proxy.Close()
	res, err := Fetch(context.Background(), "http://subscription.invalid/sub", "x", proxy.URL)
	if err != nil || len(res.Nodes) != 2 {
		t.Fatalf("fetch through proxy: %+v, %v", res, err)
	}
	if !viaProxy.Load() {
		t.Error("the request did not go through the proxy")
	}
}

func TestParseUserInfo(t *testing.T) {
	if parseUserInfo("") != nil {
		t.Error("an absent header must give nil")
	}
	// spacing, case and unknown or malformed fields are tolerated
	u := parseUserInfo("Upload=10;download = 20 ; total=30;junk; expire=;other=1")
	if u == nil || u.Upload != 10 || u.Download != 20 || u.Total != 30 || u.Expire != 0 {
		t.Errorf("parsed: %+v", u)
	}
}

func TestTitle(t *testing.T) {
	for _, c := range []struct{ k, v, want string }{
		{"profile-title", "My Air", "My Air"},
		{"profile-title", "base64:5py65Zy6", "机场"},
		{"Content-Disposition", `attachment; filename*=UTF-8''%E6%9C%BA%E5%9C%BA.yaml`, "机场"},
		{"Content-Disposition", `attachment; filename="air.txt"`, "air"},
		{"X-Other", "x", ""},
		// percent-encoded where it should not be: decoded all the same
		{"profile-title", "%E6%9C%BA%E5%9C%BA%20Pro", "机场 Pro"},
		{"Content-Disposition", `attachment; filename="%E6%9C%BA%E5%9C%BA.yaml"`, "机场"},
		{"Content-Disposition", `attachment; filename=%E6%9C%BA%E5%9C%BA.txt`, "机场"},
		// a percent sign that is no encoding, and bytes that are no text, stay as written
		{"profile-title", "100% Fast", "100% Fast"},
		{"profile-title", "50%OFF now", "50%OFF now"},
		{"profile-title", "%FF%FE", "%FF%FE"},
		// a file name that says what kind of file it is names nothing
		{"Content-Disposition", `attachment; filename="config.yaml"`, ""},
		{"Content-Disposition", `attachment; filename=Clash.yml`, ""},
		{"Content-Disposition", `attachment; filename="sub.txt"`, ""},
		{"Content-Disposition", `attachment; filename="subscription"`, ""},
		{"Content-Disposition", `attachment; filename="download.json"`, ""},
		{"Content-Disposition", `attachment; filename="proxies.yaml"`, ""},
		{"Content-Disposition", `attachment; filename="config-air.yaml"`, "config-air"},
		// a title of that kind is the server's own word and is taken
		{"profile-title", "Clash", "Clash"},
	} {
		h := http.Header{}
		h.Set(c.k, c.v)
		if got := Title(h); got != c.want {
			t.Errorf("Title(%s: %s) = %q, want %q", c.k, c.v, got, c.want)
		}
	}
	// a title that cannot be read is passed over for the file name
	for _, c := range []struct{ title, want string }{
		{"base64:!!!not base64!!!", "air"},
		{"base64:/v8=", "air"}, // decodes, but to bytes that are no text
		{"base64:", "air"},
		{"base64:5py65Zy6", "机场"},
	} {
		h := http.Header{}
		h.Set("profile-title", c.title)
		h.Set("Content-Disposition", `attachment; filename="air.yaml"`)
		if got := Title(h); got != c.want {
			t.Errorf("Title(profile-title: %s, with a file name) = %q, want %q", c.title, got, c.want)
		}
	}
	h := http.Header{}
	h.Set("profile-title", "base64:!!!")
	if got := Title(h); got != "" {
		t.Errorf("an unreadable title and nothing else: %q", got)
	}
}

// The address of a subscription is its password: what is written to the log
// about it, the errors of a download among it, names the site only.
func TestMaskURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://sub.example.com/api/v1/client/subscribe?token=SECRET": "https://sub.example.com/…",
		"http://user:pass@1.2.3.4:8080/path/SECRET":                    "http://1.2.3.4:8080/…",
		" https://sub.example.com ":                                    "https://sub.example.com/…",
		"not an address":                                               "…",
	} {
		if got := MaskURL(in); got != want {
			t.Errorf("MaskURL(%q) = %q, want %q", in, got, want)
		}
	}
	// nothing listens there: the error of the download names the address
	_, err := Fetch(context.Background(), "http://127.0.0.1:1/sub/SECRET-PATH?token=SECRET-TOKEN", "x", "")
	if err == nil {
		t.Fatal("expected the download to fail")
	}
	if msg := err.Error(); strings.Contains(msg, "SECRET") || !strings.Contains(msg, "http://127.0.0.1:1/…") {
		t.Errorf("the error shows the address: %s", msg)
	}
}

// A title the server took from the address (the key of the subscription) is
// no name; one of its own is.
func TestTitleFromLink(t *testing.T) {
	h := func(title string) http.Header { return http.Header{"Profile-Title": {title}} }
	for _, c := range []struct{ title, url, want string }{
		{"k3yOfTheSub", "https://sub.example.com/k3yOfTheSub", ""},
		{"k3yOfTheSub", "https://sub.example.com/api/k3yOfTheSub.yaml?flag=clash", ""},
		{"k3yOfTheSub", "https://sub.example.com/link?token=k3yOfTheSub", ""},
		{"My Air", "https://sub.example.com/k3yOfTheSub", "My Air"},
		{"air", "https://air.example.com/sub?token=abc", "air"},
	} {
		if got := titleFor(h(c.title), c.url); got != c.want {
			t.Errorf("%q from %s: %q, want %q", c.title, c.url, got, c.want)
		}
	}
}
