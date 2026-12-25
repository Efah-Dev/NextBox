package update

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// GitHub's API answers a request without a login 60 times an hour for each
// address it comes from, and says 403 (or 429) after that. An address many
// people leave through, the exit of a proxy node above all, has that used up
// by others, so the update check failed for whoever was connected through it.
// The same facts are on GitHub's own pages, which are not counted that way:
// the latest release (a redirect to its tag), its files and its notes.

// Web is GitHub's website; tests point it at a local server.
var Web = "https://github.com"

// statusError is an answer of the API other than 200.
type statusError int

func (e statusError) Error() string { return fmt.Sprintf("GitHub: HTTP %d", int(e)) }

// limited reports whether err is the API turning the address down for now.
func limited(err error) bool {
	var status statusError
	return errors.As(err, &status) && (status == http.StatusForbidden || status == http.StatusTooManyRequests)
}

func get(ctx context.Context, client *http.Client, u string, limit int64) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "NextBox")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("GitHub: HTTP %d", resp.StatusCode)
	}
	return resp, body, nil
}

// latestWeb is Latest from GitHub's pages: the tag "releases/latest" leads
// to, the files its page lists, and its notes from the releases feed. Only
// the tag is needed; the files and the notes are left empty when their page
// cannot be read (the release page is linked either way).
func latestWeb(ctx context.Context, client *http.Client, repo string) (Release, error) {
	resp, _, err := get(ctx, client, Web+"/"+repo+"/releases/latest", 1<<20)
	if err != nil {
		return Release{}, err
	}
	// (the client followed the redirect: the address it ended at names the tag)
	_, tag, found := strings.Cut(resp.Request.URL.Path, "/releases/tag/")
	if !found || tag == "" || strings.Contains(tag, "/") {
		return Release{}, fmt.Errorf("GitHub: no release found for %s", repo)
	}
	rel := Release{Version: strings.TrimPrefix(tag, "v"), URL: Web + "/" + repo + "/releases/tag/" + tag}
	if _, page, err := get(ctx, client, Web+"/"+repo+"/releases/expanded_assets/"+tag, 1<<20); err == nil {
		prefix := "/" + repo + "/releases/download/" + tag + "/"
		seen := map[string]bool{}
		for _, m := range assetLink.FindAllStringSubmatch(string(page), -1) {
			href := html.UnescapeString(m[1])
			name, ok := strings.CutPrefix(href, prefix)
			if !ok || name == "" || strings.Contains(name, "/") || seen[name] {
				continue
			}
			seen[name] = true
			rel.Assets = append(rel.Assets, Asset{Name: name, URL: Web + href})
		}
	}
	if _, feed, err := get(ctx, client, Web+"/"+repo+"/releases.atom", 4<<20); err == nil {
		rel.Notes = notesFromFeed(feed, tag)
	}
	return rel, nil
}

var assetLink = regexp.MustCompile(`href="([^"]+/releases/download/[^"]+)"`)

// notesFromFeed takes the notes of the release tagged tag out of the feed of
// releases, where they are HTML, and gives them the shape they have in the
// API (Markdown), as far as release notes go: headings, paragraphs, lists,
// bold and code.
func notesFromFeed(feed []byte, tag string) string {
	var doc struct {
		Entries []struct {
			ID      string `xml:"id"`
			Content string `xml:"content"`
		} `xml:"entry"`
	}
	if xml.Unmarshal(feed, &doc) != nil {
		return ""
	}
	for _, e := range doc.Entries {
		if strings.HasSuffix(e.ID, "/"+tag) {
			return markdown(e.Content)
		}
	}
	return ""
}

var (
	tagHeading = regexp.MustCompile(`(?i)<h([1-6])[^>]*>`)
	tagBreak   = regexp.MustCompile(`(?i)<br\s*/?>\s*`)
	tagItem    = regexp.MustCompile(`(?i)<li[^>]*>\s*`)
	tagBlock   = regexp.MustCompile(`(?i)</(p|h[1-6]|ul|ol|li|pre|div)>`)
	tagBold    = regexp.MustCompile(`(?i)</?(strong|b)>`)
	tagCode    = regexp.MustCompile(`(?i)</?code[^>]*>`)
	tagLink    = regexp.MustCompile(`(?is)<a\s[^>]*href="([^"]*)"[^>]*>(.*?)</a>`)
	tagAny     = regexp.MustCompile(`<[^>]+>`)
)

func markdown(h string) string {
	h = strings.ReplaceAll(h, "\r", "")
	// the page's own line breaks mean nothing: <br> and the blocks do
	h = strings.ReplaceAll(h, "\n", "")
	h = tagHeading.ReplaceAllStringFunc(h, func(m string) string {
		return "\n\n" + strings.Repeat("#", int(tagHeading.FindStringSubmatch(m)[1][0]-'0')) + " "
	})
	h = tagBreak.ReplaceAllString(h, "  \n")
	h = tagItem.ReplaceAllString(h, "\n- ")
	h = tagBlock.ReplaceAllString(h, "\n\n")
	h = tagBold.ReplaceAllString(h, "**")
	h = tagCode.ReplaceAllString(h, "`")
	h = tagLink.ReplaceAllString(h, "[$2]($1)")
	h = tagAny.ReplaceAllString(h, "")
	h = html.UnescapeString(h)
	lines := strings.Split(h, "\n")
	for i, l := range lines {
		// (a list item's second line stays with the item)
		if t := strings.TrimSpace(l); strings.HasSuffix(l, "  ") && t != "" {
			lines[i] = strings.TrimLeft(strings.TrimRight(l, " "), " ") + "  "
		} else {
			lines[i] = t
		}
	}
	// one empty line between blocks, none between the items of one list
	var out []string
	inList, blank := false, false
	for _, l := range lines {
		if l == "" {
			blank = true
			continue
		}
		item := strings.HasPrefix(l, "- ")
		if blank && len(out) > 0 && !(item && inList) {
			out = append(out, "")
		}
		if item {
			inList = true
		} else if blank {
			inList = false
		}
		blank = false
		out = append(out, l)
	}
	h = strings.Join(out, "\n")
	return strings.TrimSpace(h)
}
