// Package sub downloads and decodes subscriptions.
package sub

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"nextbox/internal/i18n"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nextbox/internal/clash"
	"nextbox/internal/link"
	"nextbox/internal/store"
)

type Result struct {
	Nodes   []*link.Node
	Skipped []string // why each skipped entry was rejected
	Usage   *store.SubscriptionInfo
	// Clash is what a Clash subscription has besides its proxies (proxy
	// groups, rules, DNS settings); nil for other formats.
	Clash *clash.Extras
	// Title is the name the server gives the subscription (profile-title,
	// or the file name of Content-Disposition); "" when it gives none.
	Title string
	// Links says, for a subscription of several links (FetchLinks), which
	// link each of Nodes came from; nil when there was one.
	Links []int
	// Partial is set when Nodes is not the whole subscription: some of its
	// proxy-providers could not be downloaded (store.PartialRead). Of
	// several links, the sum.
	Partial *store.PartialRead
}

// NodeHosts are the fixed addresses the subscription's hosts give the
// server names of its nodes (store.Group.NodeHosts); nil for none.
func (r *Result) NodeHosts() map[string][]string {
	servers := make([]string, 0, len(r.Nodes))
	for _, n := range r.Nodes {
		if s, _ := n.Outbound["server"].(string); s != "" {
			servers = append(servers, s)
		}
	}
	return clash.NodeHosts(r.Clash, servers)
}

// Fetch downloads a subscription. proxy is an optional "http://host:port"
// used when the subscription should be fetched through the running core.
func Fetch(ctx context.Context, rawURL, userAgent, proxy string) (*Result, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != "" {
		pu, err := url.Parse(proxy)
		if err != nil {
			return nil, err
		}
		transport.Proxy = http.ProxyURL(pu)
	}
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second}

	// a link with a date in it is today's; where today's file is not there
	// yet (404), yesterday's
	asked := ExpandDates(rawURL, now())
	body, header, err := get(ctx, client, asked, userAgent)
	var status *StatusError
	if err != nil && asked != rawURL && errors.As(err, &status) && status.Code == http.StatusNotFound {
		body, header, err = get(ctx, client, ExpandDates(rawURL, now().AddDate(0, 0, -1)), userAgent)
	}
	if err != nil {
		return nil, err
	}
	nodes, skipped, err := link.ParseContent(string(body))
	var partial *store.PartialRead
	if providers := link.ClashProviders(string(body)); len(providers) > 0 {
		pn, ps, part := fetchProviders(ctx, client, userAgent, providers, link.ClashDialer(string(body), nodes))
		nodes, skipped, partial = append(nodes, pn...), append(skipped, ps...), part
		if len(nodes) > 0 {
			err = nil
		} else if len(ps) > 0 {
			err = errors.New(i18n.T("没有找到可用的节点。") + ps[0])
		}
	}
	if err != nil {
		return nil, err
	}
	// a broken rest does not stop the nodes
	ex, _ := clash.Parse(string(body))
	if ex == nil && strings.HasPrefix(strings.TrimSpace(string(body)), "{") {
		ex = clash.ParseSingBox(string(body))
	}
	return &Result{
		Nodes:   nodes,
		Skipped: skipped,
		Usage:   parseUserInfo(header.Get("subscription-userinfo")),
		Clash:   ex,
		Title:   titleFor(header, rawURL),
		Partial: partial,
	}, nil
}

// StatusError is a download the server answered with something else than 200.
type StatusError struct{ Code int }

func (e *StatusError) Error() string {
	return fmt.Sprintf(i18n.T("下载订阅失败: HTTP %d"), e.Code)
}

// now is the clock of the dates in links (a variable for the tests).
var now = time.Now

var datePart = regexp.MustCompile(`\{(yyyy|yy|mm|m|dd|d)\}`)

// ExpandDates puts the day t into a link that asks for it: {yyyy} {yy} the
// year, {mm} {m} the month, {dd} {d} the day (the short ones without a
// leading zero), for subscriptions whose file has a new name every day.
// In braces, because a link has letters like "mm" and "dd" of its own.
func ExpandDates(rawURL string, t time.Time) string {
	return datePart.ReplaceAllStringFunc(rawURL, func(m string) string {
		switch m {
		case "{yyyy}":
			return fmt.Sprintf("%04d", t.Year())
		case "{yy}":
			return fmt.Sprintf("%02d", t.Year()%100)
		case "{mm}":
			return fmt.Sprintf("%02d", int(t.Month()))
		case "{m}":
			return strconv.Itoa(int(t.Month()))
		case "{dd}":
			return fmt.Sprintf("%02d", t.Day())
		}
		return strconv.Itoa(t.Day())
	})
}

// LinkResult is how one link of a subscription went (FetchLinks).
type LinkResult struct {
	Nodes int
	Err   error
	Usage *store.SubscriptionInfo
	// Partial: the link was read, but not all of it (Result.Partial).
	Partial *store.PartialRead
}

// FetchLinks reads every link of a subscription with fetch and puts what they
// hold into one result, whose Links say where each node came from. A link
// that cannot be read is reported and left out; only when none can be read is
// that an error (the first one). The name, the traffic and what a Clash
// configuration has besides its nodes are those of the first link that has
// them.
func FetchLinks(links []string, fetch func(rawURL string) (*Result, error)) (*Result, []LinkResult, error) {
	how := make([]LinkResult, len(links))
	var all *Result
	var first error
	for i, u := range links {
		res, err := fetch(u)
		if err != nil {
			how[i].Err = err
			if first == nil {
				first = err
			}
			continue
		}
		how[i].Nodes, how[i].Usage, how[i].Partial = len(res.Nodes), res.Usage, res.Partial
		if all == nil {
			all = &Result{}
		}
		all.Partial = all.Partial.Add(res.Partial)
		for range res.Nodes {
			all.Links = append(all.Links, i)
		}
		all.Nodes = append(all.Nodes, res.Nodes...)
		all.Skipped = append(all.Skipped, res.Skipped...)
		if all.Usage == nil {
			all.Usage = res.Usage
		}
		if all.Clash == nil {
			all.Clash = res.Clash
		}
		if all.Title == "" {
			all.Title = res.Title
		}
	}
	if all == nil {
		if first == nil {
			first = errors.New(i18n.T("这个分组不是订阅"))
		}
		return nil, how, first
	}
	if len(links) < 2 {
		all.Links = nil
	}
	return all, how, nil
}

// get downloads a subscription or proxy-provider body.
func get(ctx context.Context, client *http.Client, rawURL, userAgent string) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(rawURL), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		// the error names the address it asked, and the address of a
		// subscription is its password: the message (which goes to the log,
		// and from there into reports) keeps the site only
		var asked *url.Error
		if errors.As(err, &asked) {
			asked.URL = MaskURL(asked.URL)
		}
		return nil, nil, fmt.Errorf(i18n.T("下载订阅失败: %w"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, &StatusError{Code: resp.StatusCode}
	}
	body, err := readLimited(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	if body, err = unpack(body); err != nil {
		return nil, nil, err
	}
	return body, resp.Header, nil
}

// maxBody is the most a subscription (or a proxy-provider) may hold, also
// once unpacked.
var maxBody int64 = 32 << 20

// readLimited reads a body of at most maxBody. A longer one is an error: cut
// off at the limit it read as a shorter list, and the update removed the
// nodes past the cut as "no longer in the subscription".
func readLimited(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxBody {
		return nil, fmt.Errorf(i18n.T("订阅内容超过 %d MB，没有读取"), maxBody>>20)
	}
	return b, nil
}

// MaskURL is a subscription address as it may be written to the log: the
// scheme and the host, with "…" for the path and the query, where its token
// is ("https://sub.example.com/…").
func MaskURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return "…"
	}
	return u.Scheme + "://" + u.Host + "/…"
}

// unpack decompresses a body sent gzip or zlib compressed without saying so
// (no Content-Encoding, which the transport would have undone); others are
// returned as they are. One that unpacks to more than maxBody is an error.
func unpack(body []byte) ([]byte, error) {
	var r io.ReadCloser
	var err error
	switch {
	case len(body) > 2 && body[0] == 0x1f && body[1] == 0x8b:
		r, err = gzip.NewReader(bytes.NewReader(body))
	case len(body) > 2 && body[0] == 0x78 && (body[1] == 0x01 || body[1] == 0x5e || body[1] == 0x9c || body[1] == 0xda):
		r, err = zlib.NewReader(bytes.NewReader(body))
	default:
		return body, nil
	}
	if err != nil {
		return body, nil
	}
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if int64(len(out)) > maxBody {
		return nil, fmt.Errorf(i18n.T("订阅内容超过 %d MB，没有读取"), maxBody>>20)
	}
	if err != nil || len(out) == 0 {
		return body, nil
	}
	return out, nil
}

// maxProviders caps how many proxy-providers one subscription may pull in.
const maxProviders = 20

// fetchProviders downloads the proxy-providers of a Clash subscription, as
// Clash would, and keeps the nodes each one's filter lets through. A
// provider that fails is reported in skipped and does not stop the others;
// when one could not be downloaded, or what it sent is no list of nodes
// (isNodeList), partial says how many of how many (nil: all were read), so
// that the caller does not take the nodes for the whole list.
func fetchProviders(ctx context.Context, client *http.Client, userAgent string, providers []link.ClashProvider, dialer func(string) map[string]any) (nodes []*link.Node, skipped []string, partial *store.PartialRead) {
	failed := 0
	defer func() {
		if failed > 0 {
			partial = &store.PartialRead{Sources: min(len(providers), maxProviders), Failed: failed}
		}
	}()
	for i, p := range providers {
		if i == maxProviders {
			skipped = append(skipped, fmt.Sprintf(i18n.T("proxy-providers 超过 %d 个，其余的没有下载"), maxProviders))
			break
		}
		body, _, err := get(ctx, client, p.URL, userAgent)
		if err != nil {
			failed++
			skipped = append(skipped, p.Name+"："+err.Error())
			continue
		}
		got, sk, err := link.ParseContent(string(body))
		skipped = append(skipped, sk...)
		// An answer that is no list of nodes at all counts like no answer:
		// an error page sent with 200, an empty body, "token expired". Taken
		// for "this source has no nodes now", the update removed the nodes
		// it had. A list that is one and has nothing for NextBox (empty, or
		// only kinds it skips) was read: the provider says it has none.
		if (err != nil || len(got) == 0) && !isNodeList(string(body)) {
			failed++
		}
		if err != nil {
			if len(sk) == 0 {
				skipped = append(skipped, p.Name+"："+err.Error())
			}
			continue
		}
		keep, drop := nameFilter(p.Filter), nameFilter(p.Exclude)
		for _, n := range got {
			if (keep == nil || keep.MatchString(n.Name)) && (drop == nil || !drop.MatchString(n.Name)) && !p.Excluded(n) {
				if note := p.Apply(n, dialer); note != "" {
					skipped = append(skipped, note)
				}
				nodes = append(nodes, n)
			}
		}
	}
	return nodes, skipped, nil
}

// linkLine is a share link at the start of a line ("scheme://…").
var linkLine = regexp.MustCompile(`(?m)^[ \t]*[A-Za-z][A-Za-z0-9+.-]*://\S`)

// isNodeList reports whether text has the form of a list of nodes, whatever
// it holds: a Clash configuration with a "proxies" list (an empty one too),
// a sing-box configuration with "outbounds" or "endpoints", or share links
// one per line; each also base64 encoded. An error page, a message in plain
// words or nothing at all is none.
func isNodeList(text string) bool { return nodeList(text, true) }

func nodeList(text string, packed bool) bool {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "\uFEFF"))
	if text == "" {
		return false
	}
	isList := func(raw json.RawMessage) bool {
		var list []json.RawMessage
		return json.Unmarshal(raw, &list) == nil && list != nil
	}
	if strings.HasPrefix(text, "{") {
		var doc map[string]json.RawMessage
		if json.Unmarshal([]byte(text), &doc) == nil && (isList(doc["outbounds"]) || isList(doc["endpoints"])) {
			return true
		}
	}
	var doc map[string]any
	if link.UnmarshalYAML([]byte(text), &doc) == nil {
		for _, key := range []string{"proxies", "Proxy"} {
			if _, ok := doc[key].([]any); ok {
				return true
			}
		}
	}
	if linkLine.MatchString(text) {
		return true
	}
	if !packed {
		return false
	}
	joined := strings.NewReplacer("\r", "", "\n", "", " ", "").Replace(text)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(joined); err == nil {
			return utf8.Valid(b) && nodeList(string(b), false)
		}
	}
	return false
}

// nameFilter compiles a provider's node name filter; nil when there is none
// or Go cannot read it (Clash.Meta allows a richer regexp dialect).
func nameFilter(expr string) *regexp.Regexp {
	if expr == "" {
		return nil
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil
	}
	return re
}

// Title reads the subscription's name from the response headers:
// "profile-title" (plain, percent-encoded or "base64:…"), else the file name
// in Content-Disposition without its extension. A title that cannot be read
// (a base64 that is none, bytes that are no text) is passed over for the
// file name; a file name that only says what kind of file it is (genericFile)
// names nothing.
func Title(h http.Header) string {
	if t := strings.TrimSpace(h.Get("profile-title")); t != "" {
		if rest, ok := strings.CutPrefix(t, "base64:"); ok {
			t = ""
			for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
				if b, err := enc.DecodeString(strings.TrimSpace(rest)); err == nil && utf8.Valid(b) {
					t = strings.TrimSpace(string(b))
					break
				}
			}
		} else {
			t = unescaped(t)
		}
		if t != "" {
			return t
		}
	}
	if _, params, err := mime.ParseMediaType(h.Get("Content-Disposition")); err == nil {
		// filename*=UTF-8''… is decoded by the parser; a plain filename may
		// be percent-encoded all the same
		name := strings.TrimSpace(unescaped(strings.TrimSpace(params["filename"])))
		if dot := strings.LastIndexByte(name, '.'); dot > 0 {
			switch strings.ToLower(name[dot:]) {
			case ".yaml", ".yml", ".txt", ".json", ".conf":
				name = name[:dot]
			}
		}
		if name = strings.TrimSpace(name); !genericFile[strings.ToLower(name)] {
			return name
		}
	}
	return ""
}

// titleFor is Title without a title the server took from the link itself.
// Self-hosted converters answer with the last piece of the address as the
// title, and that piece is usually the key of the subscription: as a name it
// says nothing, and it would show the key wherever the group's name shows.
func titleFor(h http.Header, rawURL string) string {
	t := Title(h)
	if t == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return t
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg != "" && (seg == t || strings.TrimSuffix(seg, path.Ext(seg)) == t) {
			return ""
		}
	}
	for _, vals := range u.Query() {
		for _, v := range vals {
			// the name the user's own link asks for (?name=) is taken where the link is read
			if v == t {
				return ""
			}
		}
	}
	return t
}

// genericFile are file names servers send for every subscription alike:
// they say the format or "this is a download", not whose subscription it is.
var genericFile = map[string]bool{
	"config": true, "clash": true, "mihomo": true, "sing-box": true, "singbox": true, "v2ray": true,
	"sub": true, "subscribe": true, "subscription": true, "download": true, "index": true,
	"nodes": true, "proxies": true, "profile": true,
}

var percentCoded = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

// unescaped decodes a percent-encoded value ("%E6%9C%BA%E5%9C%BA"); one that
// is not encoded, or does not decode to text, is returned as it is.
func unescaped(s string) string {
	if !percentCoded.MatchString(s) {
		return s
	}
	if d, err := url.PathUnescape(s); err == nil && utf8.ValidString(d) {
		return d
	}
	return s
}

// parseUserInfo parses "upload=1; download=2; total=3; expire=4".
func parseUserInfo(h string) *store.SubscriptionInfo {
	if h == "" {
		return nil
	}
	info := &store.SubscriptionInfo{}
	for _, part := range strings.Split(h, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "upload":
			info.Upload = n
		case "download":
			info.Download = n
		case "total":
			info.Total = n
		case "expire":
			info.Expire = n
		}
	}
	return info
}
