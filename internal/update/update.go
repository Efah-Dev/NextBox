// Package update looks up the latest release of a GitHub repository.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// API is the GitHub API root; tests point it at a local server.
var API = "https://api.github.com"

type Release struct {
	Version string  // tag without the leading "v"
	URL     string  // release page
	Notes   string  // the release notes (Markdown)
	Assets  []Asset // the files of the release
}

// Asset is a file of a release.
type Asset struct {
	Name string
	URL  string // the download address
	Size int64
}

// Asset returns the release's file called name.
func (r Release) Asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// Latest returns the newest published (non-draft, non-prerelease) release of
// repo ("owner/name"): from the API, and from GitHub's own pages when the API
// turns the address down for now (web.go).
func Latest(ctx context.Context, client *http.Client, repo string) (Release, error) {
	rel, err := latestAPI(ctx, client, repo)
	if limited(err) {
		if web, werr := latestWeb(ctx, client, repo); werr == nil {
			return web, nil
		}
	}
	return rel, err
}

func latestAPI(ctx context.Context, client *http.Client, repo string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, API+"/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "NextBox")
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Release{}, err
	}
	if resp.StatusCode != http.StatusOK {
		// e.g. 403 when the unauthenticated rate limit is used up
		return Release{}, statusError(resp.StatusCode)
	}
	var v struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return Release{}, err
	}
	if v.TagName == "" {
		return Release{}, fmt.Errorf("GitHub: no release found for %s", repo)
	}
	rel := Release{Version: strings.TrimPrefix(v.TagName, "v"), URL: v.HTMLURL, Notes: v.Body}
	for _, a := range v.Assets {
		rel.Assets = append(rel.Assets, Asset{Name: a.Name, URL: a.URL, Size: a.Size})
	}
	return rel, nil
}

// Newer reports whether version latest is newer than current. Versions look
// like "1.14.4" or "v1.15.0-beta.2"; a pre-release is older than the release
// it leads up to, and pre-releases of one version are ordered among themselves.
func Newer(latest, current string) bool {
	l, lPre := parse(latest)
	c, cPre := parse(current)
	for i := 0; i < len(l) || i < len(c); i++ {
		var a, b int
		if i < len(l) {
			a = l[i]
		}
		if i < len(c) {
			b = c[i]
		}
		if a != b {
			return a > b
		}
	}
	if lPre == "" || cPre == "" {
		return cPre != "" && lPre == ""
	}
	return preLess(cPre, lPre)
}

// preLess reports whether pre-release a comes before b ("beta.2" before
// "beta.10", "beta.3" before "rc.1"): identifiers are compared one by one,
// numbers as numbers, and the shorter of two equal starts comes first.
func preLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		switch {
		case aerr == nil && berr == nil:
			return an < bn
		case aerr == nil:
			return true // a number comes before a word
		case berr == nil:
			return false
		}
		return as[i] < bs[i]
	}
	return len(as) < len(bs)
}

func parse(v string) (nums []int, pre string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	v, pre, _ = strings.Cut(v, "-")
	for _, part := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(part)
		nums = append(nums, n)
	}
	return nums, pre
}
