package ruleset

// Rule-sets a user's rule set names by an address: what was downloaded is
// looked at before it is used. An address can answer with anything (the web
// page that shows a file instead of the file is the common case), and only
// three things are rule-sets: a binary rule-set (.srs), a source rule-set
// (.json) the core compiles, and a Clash rule provider, which is converted
// into a source rule-set first.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nextbox/internal/clash"
	"nextbox/internal/i18n"
)

// The formats of a rule-set from an address (Info.Format).
const (
	Binary = "binary" // a sing-box binary rule-set, used as it is
	Source = "source" // a sing-box source rule-set (JSON), compiled
	Clash  = "clash"  // a Clash rule provider, converted and compiled
)

// Info is what a rule-set from an address turned out to be.
type Info struct {
	URL       string `json:"url"`       // the address used (after FileURL of package store)
	Rewritten bool   `json:"rewritten"` // that is not the address as it was given
	Format    string `json:"format"`    // Binary, Source or Clash
	// How much it matches by: entries that match domains (names, suffixes,
	// keywords, expressions), IP ranges, and anything else (programs, ports
	// …). -1 each when they could not be counted (see the callers).
	Domains int `json:"domains"`
	IPs     int `json:"ips"`
	Other   int `json:"other"`
	// Skipped: lines of a Clash rule provider left out, and the rule types
	// among them that a rule-set cannot match by ("GEOIP", "IP-ASN").
	Skipped      int      `json:"skipped"`
	SkippedKinds []string `json:"skippedKinds"`
}

// maxSize is the largest rule-set taken.
const maxSize = 64 << 20

// Download fetches what is at u: the body, and what the server says it is.
func Download(ctx context.Context, client *http.Client, u string) (body []byte, contentType string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxSize))
	return body, resp.Header.Get("Content-Type"), err
}

// Read tells what a downloaded body is. For a binary rule-set source is nil
// (the body is the file); for the other two it is the source rule-set to
// compile, and the counts of info are filled in. A web page, an empty body
// and anything that is none of the three are refused, in words for the user.
func Read(body []byte, contentType string) (info Info, source []byte, err error) {
	info.SkippedKinds = []string{}
	if bytes.HasPrefix(body, []byte("SRS")) { // the magic of binary rule-sets
		info.Format, info.Domains, info.IPs, info.Other = Binary, -1, -1, -1
		return info, nil, nil
	}
	text := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if len(text) == 0 {
		return info, nil, errors.New(i18n.T("这个地址返回的内容是空的"))
	}
	if kind, _, _ := mime.ParseMediaType(contentType); text[0] == '<' || kind == "text/html" {
		return info, nil, errors.New(i18n.T("这个地址返回的是网页，不是规则文件。请找到文件的直接下载地址"))
	}
	if text[0] == '{' {
		// a source rule-set; whether its rules are right is for the core to
		// say when it compiles them
		info.Format = Source
		var doc struct {
			Rules *json.RawMessage `json:"rules"`
		}
		if json.Unmarshal(text, &doc) == nil && doc.Rules == nil {
			return info, nil, errors.New(i18n.T("这个文件不是规则集"))
		}
		info.Count(text)
		return info, text, nil
	}
	p, err := clash.ReadProvider(body)
	if err != nil {
		if strings.HasPrefix(string(body), "MRS") {
			return info, nil, err
		}
		return info, nil, errors.New(i18n.T("这个文件不是规则集"))
	}
	info.Format, info.Skipped = Clash, p.Skipped
	if p.SkippedKinds != nil {
		info.SkippedKinds = p.SkippedKinds
	}
	info.Count(p.Source)
	return info, p.Source, nil
}

// Count sets the counts of info from a source rule-set (JSON): what its
// rules match by, the rules inside logical ones included. A source the core
// reads but this does not (it allows comments) leaves them at -1.
func (info *Info) Count(source []byte) {
	var doc struct {
		Rules []map[string]json.RawMessage `json:"rules"`
	}
	if json.Unmarshal(source, &doc) != nil {
		info.Domains, info.IPs, info.Other = -1, -1, -1
		return
	}
	info.Domains, info.IPs, info.Other = 0, 0, 0
	var count func(rules []map[string]json.RawMessage)
	count = func(rules []map[string]json.RawMessage) {
		for _, r := range rules {
			for field, raw := range r {
				switch field {
				case "type", "mode", "invert":
					continue
				case "rules": // a logical rule
					var inner []map[string]json.RawMessage
					if json.Unmarshal(raw, &inner) == nil {
						count(inner)
					}
					continue
				}
				n := 1
				var list []json.RawMessage
				if json.Unmarshal(raw, &list) == nil {
					n = len(list)
				}
				switch field {
				case "domain", "domain_suffix", "domain_keyword", "domain_regex":
					info.Domains += n
				case "ip_cidr":
					info.IPs += n
				default:
					info.Other += n
				}
			}
		}
	}
	count(doc.Rules)
}

// A rule-set file from an address counts as there only when it was written
// after its content was looked at (Read): a mark is written beside it,
// "<tag>.ok". Versions before that turned any text an address answered with
// into a rule-set of "domains" (a web page, line by line); such a file is a
// valid rule-set that matches nothing, and nothing in it says so. Without
// its mark a file is downloaded again, once, and looked at this time.

type mark struct {
	Info
	At int64 `json:"at"` // when it was downloaded (unix seconds)
}

func markPath(dir, tag string) string { return filepath.Join(dir, tag+".ok") }

// MarkValid records that the file of tag in dir was written from content
// that is a rule-set.
func MarkValid(dir, tag string, info Info) error {
	b, err := json.Marshal(mark{Info: info, At: time.Now().Unix()})
	if err != nil {
		return err
	}
	return os.WriteFile(markPath(dir, tag), b, 0o644)
}

// Valid reports whether the file of a rule-set from an address is there and
// was looked at when it was downloaded.
func Valid(dir, tag string) bool {
	if st, err := os.Stat(filepath.Join(dir, tag+".srs")); err != nil || st.Size() == 0 {
		return false
	}
	_, err := os.Stat(markPath(dir, tag))
	return err == nil
}

// Marked returns what the file of tag was found to be when it was
// downloaded; ok is false when it is not there or was never looked at.
func Marked(dir, tag string) (info Info, ok bool) {
	if !Valid(dir, tag) {
		return info, false
	}
	b, err := os.ReadFile(markPath(dir, tag))
	var m mark
	if err != nil || json.Unmarshal(b, &m) != nil {
		return info, true
	}
	return m.Info, true
}

// Uncountable reports whether the core's refusal to read a binary rule-set
// back into its source says that the rule-set is good but has no source
// form: one made from an AdGuard list (many ad-blocking lists are) holds
// rules that only exist in the binary. Such a rule-set is used as it is; how
// much is in it cannot be said.
func Uncountable(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "adguard")
}
