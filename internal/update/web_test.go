package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The API turns the address down (403, as when its hourly allowance is used
// up): the latest release, its files and its notes come from GitHub's pages.
func TestLatestFromPagesWhenTheAPIRefuses(t *testing.T) {
	asked := 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.WriteHeader(http.StatusForbidden)
	}))
	defer api.Close()
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/o/r/releases/latest":
			http.Redirect(w, r, "/o/r/releases/tag/v3.0.5", http.StatusFound)
		case "/o/r/releases/tag/v3.0.5":
			w.Write([]byte("<html>the release</html>"))
		case "/o/r/releases/expanded_assets/v3.0.5":
			w.Write([]byte(`<ul><li><a href="/o/r/releases/download/v3.0.5/NextBox-v3.0.5-windows-x64.zip" rel="nofollow">zip</a></li>
<li><a href="/o/r/releases/download/v3.0.5/NextBox-v3.0.5-windows-x64.zip.sha256">sum</a></li>
<li><a href="/o/r/archive/refs/tags/v3.0.5.zip">Source code</a></li></ul>`))
		case "/o/r/releases.atom":
			w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><feed xmlns="http://www.w3.org/2005/Atom">
<entry><id>tag:github.com,2008:Repository/1/v3.0.5</id><title>NextBox v3.0.5</title>
<content type="html">&lt;h2&gt;NextBox v3.0.5&lt;/h2&gt;
&lt;p&gt;First line.&lt;br&gt;
第二行。&lt;/p&gt;
&lt;h3&gt;Fixed / 修复&lt;/h3&gt;
&lt;ul&gt;
&lt;li&gt;One thing.&lt;br&gt;
一件事。&lt;/li&gt;
&lt;li&gt;Run &lt;code&gt;NextBox.exe&lt;/code&gt;, &lt;strong&gt;never&lt;/strong&gt; the old one.&lt;/li&gt;
&lt;/ul&gt;</content></entry>
<entry><id>tag:github.com,2008:Repository/1/v3.0.4</id><content type="html">&lt;p&gt;older&lt;/p&gt;</content></entry></feed>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer web.Close()
	oldAPI, oldWeb := API, Web
	API, Web = api.URL, web.URL
	defer func() { API, Web = oldAPI, oldWeb }()

	rel, err := Latest(context.Background(), http.DefaultClient, "o/r")
	if err != nil {
		t.Fatal(err)
	}
	if asked != 1 || rel.Version != "3.0.5" || rel.URL != web.URL+"/o/r/releases/tag/v3.0.5" {
		t.Errorf("asked the API %d times; release %q at %s", asked, rel.Version, rel.URL)
	}
	if len(rel.Assets) != 2 {
		t.Fatalf("files: %+v", rel.Assets)
	}
	if a, ok := rel.Asset("NextBox-v3.0.5-windows-x64.zip.sha256"); !ok || a.URL != web.URL+"/o/r/releases/download/v3.0.5/NextBox-v3.0.5-windows-x64.zip.sha256" {
		t.Errorf("checksum file: %+v", a)
	}
	want := "## NextBox v3.0.5\n\nFirst line.  \n第二行。\n\n### Fixed / 修复\n\n- One thing.  \n一件事。\n- Run `NextBox.exe`, **never** the old one."
	if rel.Notes != want {
		t.Errorf("notes:\n%q\nwant:\n%q", rel.Notes, want)
	}
}

// Another failure of the API is not papered over, and when the pages cannot
// be read either, the API's own error is what the user is told.
func TestLatestKeepsOtherErrors(t *testing.T) {
	code := http.StatusInternalServerError
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
	defer api.Close()
	pages := 0
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { pages++; http.NotFound(w, r) }))
	defer web.Close()
	oldAPI, oldWeb := API, Web
	API, Web = api.URL, web.URL
	defer func() { API, Web = oldAPI, oldWeb }()

	if _, err := Latest(context.Background(), http.DefaultClient, "o/r"); err == nil || !strings.Contains(err.Error(), "500") || pages != 0 {
		t.Errorf("a 500: %v, pages asked %d times", err, pages)
	}
	code = http.StatusTooManyRequests
	if _, err := Latest(context.Background(), http.DefaultClient, "o/r"); err == nil || !strings.Contains(err.Error(), "429") || pages == 0 {
		t.Errorf("a 429 with no pages: %v, pages asked %d times", err, pages)
	}
}
