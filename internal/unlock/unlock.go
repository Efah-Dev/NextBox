// Package unlock checks which streaming and AI services a node can use: each
// service's own address is fetched through a local proxy (the temporary test
// core of the URL test, one proxy user per node) and the answer read the way
// the common unlock scripts do. Services change their pages, so a result is
// a good guess, not a promise. Shared by NextBox for Windows and NextBox for
// Android; scripts/sync-android.ps1 copies it.
package unlock

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"nextbox/internal/store"
)

// Statuses of a result.
const (
	Yes     = "yes"     // the service works
	Partial = "partial" // only part of it (Netflix originals only, another region)
	No      = "no"      // not available from there
	Failed  = "failed"  // could not tell (timeout, unexpected answer)
)

// Result is what one service said: Service is one of Services' IDs, Region
// an ISO code when the service tells, Note e.g. "originals" for Netflix.
type Result = store.UnlockResult

// Service is one check.
type Service struct {
	ID, Name string
	check    func(ctx context.Context, c *http.Client) Result
}

// Services are the checks, in the order the apps list them.
var Services = []Service{
	{"netflix", "Netflix", netflix},
	{"disney", "Disney+", disney},
	{"youtube", "YouTube Premium", youtube},
	{"chatgpt", "ChatGPT", chatgpt},
	{"gemini", "Gemini", gemini},
	{"tiktok", "TikTok", tiktok},
}

// UA is a desktop browser: some services answer scripts differently.
const UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Check runs every check through proxy at the same time, each within timeout.
func Check(ctx context.Context, proxy *url.URL, timeout time.Duration) []Result {
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), ForceAttemptHTTP2: true, TLSHandshakeTimeout: timeout}
	defer tr.CloseIdleConnections()
	return CheckWith(ctx, &http.Client{Transport: tr, Timeout: timeout})
}

// CheckWith is Check with a client of the caller's (tests).
func CheckWith(ctx context.Context, c *http.Client) []Result {
	out := make([]Result, len(Services))
	var wg sync.WaitGroup
	for i, s := range Services {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := s.check(ctx, c)
			r.Service = s.ID
			out[i] = r
		}()
	}
	wg.Wait()
	return out
}

// get fetches u and returns the status, the final URL and up to 2 MB of the body.
func get(ctx context.Context, c *http.Client, u string, header map[string]string) (int, string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, "", "", err
	}
	req.Header.Set("User-Agent", UA)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return resp.StatusCode, resp.Request.URL.String(), string(b), nil
}

func failed(err error) Result {
	msg := err.Error()
	if strings.Contains(msg, "Timeout") || strings.Contains(msg, "deadline") {
		msg = "timeout"
	}
	return Result{Status: Failed, Note: msg}
}

var (
	ccJSON   = regexp.MustCompile(`"(?:countryCode|requestCountry|currentCountry|region|GL|INNERTUBE_CONTEXT_GL)"\s*:\s*(?:\{\s*"id"\s*:\s*)?"([A-Z]{2})"`)
	nfReq    = regexp.MustCompile(`"requestCountry":{[^}]*"id":"([A-Z]{2})"`)
	gmOn     = regexp.MustCompile(`45631641(?:,null,|\\?":)true`) // the flag Gemini is offered by
	ccPath   = regexp.MustCompile(`netflix\.com/([a-z]{2})(?:-[a-z]{2})?/title`)
	traceLoc = regexp.MustCompile(`(?m)^loc=([A-Z]{2})$`)
)

func region(body string) string {
	if m := ccJSON.FindStringSubmatch(body); m != nil {
		return m[1]
	}
	return ""
}

// netflix: a licensed title (LEGO Ninjago) plays where the full library is
// available; an original (Breaking Bad is licensed, so a Netflix original is
// asked second) means originals only.
func netflix(ctx context.Context, c *http.Client) Result {
	code, final, body, err := get(ctx, c, "https://www.netflix.com/title/81280792", nil)
	if err != nil {
		return failed(err)
	}
	r := Result{Region: region(body)}
	if m := nfReq.FindStringSubmatch(body); m != nil {
		r.Region = m[1]
	}
	if m := ccPath.FindStringSubmatch(final); m != nil && r.Region == "" {
		r.Region = strings.ToUpper(m[1])
	}
	switch code {
	case http.StatusOK:
		r.Status = Yes
		return r
	case http.StatusNotFound:
		code, _, _, err := get(ctx, c, "https://www.netflix.com/title/80018499", nil)
		if err == nil && code == http.StatusOK {
			r.Status, r.Note = Partial, "originals"
			return r
		}
	}
	r.Status = No
	return r
}

// disney: blocked regions are sent to an "unavailable" page.
func disney(ctx context.Context, c *http.Client) Result {
	code, final, body, err := get(ctx, c, "https://www.disneyplus.com/", nil)
	if err != nil {
		return failed(err)
	}
	if code == http.StatusForbidden || strings.Contains(final, "unavailable") || strings.Contains(body, "not available in your region") {
		return Result{Status: No}
	}
	if code >= 400 {
		return Result{Status: Failed, Note: fmt.Sprintf("HTTP %d", code)}
	}
	return Result{Status: Yes, Region: region(body)}
}

// youtube: the Premium page says when it is not offered.
func youtube(ctx context.Context, c *http.Client) Result {
	_, _, body, err := get(ctx, c, "https://www.youtube.com/premium", map[string]string{"Cookie": "CONSENT=YES+1"})
	if err != nil {
		return failed(err)
	}
	r := Result{Region: region(body)}
	switch {
	case strings.Contains(body, "Premium is not available in your country"):
		r.Status = No
	case strings.Contains(body, "ad-free"), strings.Contains(body, "YouTube Premium"):
		r.Status = Yes
	default:
		r.Status = Failed
	}
	return r
}

// chatgpt: the region from Cloudflare's trace, refused regions get an
// "unsupported_country" answer from the compliance address.
func chatgpt(ctx context.Context, c *http.Client) Result {
	r := Result{}
	if _, _, body, err := get(ctx, c, "https://chatgpt.com/cdn-cgi/trace", nil); err == nil {
		if m := traceLoc.FindStringSubmatch(body); m != nil {
			r.Region = m[1]
		}
	}
	code, _, body, err := get(ctx, c, "https://api.openai.com/compliance/cookie_requirements", map[string]string{"Authorization": "Bearer null"})
	if err != nil {
		return failed(err)
	}
	switch {
	case strings.Contains(body, "unsupported_country"):
		r.Status = No
	case code < 500:
		r.Status = Yes
	default:
		r.Status = Failed
	}
	return r
}

// gemini: the app page carries a flag that is true where it is offered.
func gemini(ctx context.Context, c *http.Client) Result {
	_, _, body, err := get(ctx, c, "https://gemini.google.com/", nil)
	if err != nil {
		return failed(err)
	}
	if gmOn.MatchString(body) {
		return Result{Status: Yes}
	}
	return Result{Status: No}
}

// tiktok: the page names the region; blocked regions get no app page.
func tiktok(ctx context.Context, c *http.Client) Result {
	code, _, body, err := get(ctx, c, "https://www.tiktok.com/explore", nil)
	if err != nil {
		return failed(err)
	}
	reg := region(body)
	switch {
	case code == http.StatusForbidden || strings.Contains(body, "not available in your region"):
		return Result{Status: No}
	case reg != "":
		return Result{Status: Yes, Region: reg}
	case code == http.StatusOK:
		return Result{Status: Yes}
	}
	return Result{Status: Failed, Note: fmt.Sprintf("HTTP %d", code)}
}
