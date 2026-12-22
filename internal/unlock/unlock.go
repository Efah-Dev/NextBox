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

// Statuses of a result. A check says No only when the service itself says
// so; when the page came but what the check looks for is not on it (the
// service changed its page), the answer is Unknown, never No.
const (
	Yes     = "yes"     // the service works
	Partial = "partial" // only part of it (Netflix originals only, another region)
	No      = "no"      // not available from there
	Unknown = "unknown" // the service answered, but not in a way that tells
	Failed  = "failed"  // no answer to read (timeout, an error of the server)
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
	ccJSON = regexp.MustCompile(`"(?:countryCode|requestCountry|currentCountry|region|GL|INNERTUBE_CONTEXT_GL)"\s*:\s*(?:\{\s*"id"\s*:\s*)?"([A-Z]{2})"`)
	nfReq  = regexp.MustCompile(`"requestCountry":{[^}]*"id":"([A-Z]{2})"`)
	// Gemini: the flag it was offered by until Google took it off the page,
	// the viewer's country as the page carries it now (,2,1,200,"USA"), and
	// the notice a country without Gemini gets. The notice has to be about
	// Gemini itself: the page of a country that has it may well say that one
	// feature or another is not available there. (The apostrophe of "isn't"
	// comes in many spellings: ', ’, &#39;, \x27, \u2019.)
	gmOn      = regexp.MustCompile(`45631641(?:,null,|\\?":)true`)
	gmOff     = regexp.MustCompile(`45631641(?:,null,|\\?":)false`)
	gmCountry = regexp.MustCompile(`,2,1,200,\\?"([A-Z]{3})\\?"`)
	gmNotice  = regexp.MustCompile(`(?i)\b(?:gemini|bard)(?: apps?)? (?:isn.{1,8}?t|is not|aren.{1,8}?t|are not)(?: currently| yet)? (?:supported|available) in your (?:country|region)`)
	ccPath    = regexp.MustCompile(`netflix\.com/([a-z]{2})(?:-[a-z]{2})?/title`)
	traceLoc  = regexp.MustCompile(`(?m)^loc=([A-Z]{2})$`)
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
	case http.StatusForbidden:
		// how Netflix refuses an address
	default:
		// an error of the server or a limit says nothing about the node
		r.Status, r.Note = Failed, fmt.Sprintf("HTTP %d", code)
		return r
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

// gemini: the app page comes with the viewer's country where Gemini is
// offered; where it is not, Google sends its "not supported in your country"
// notice instead. (The page used to carry a flag that was true where it was
// offered; it is still read when it is there.) A page with none of these is
// one the check cannot read: unknown.
func gemini(ctx context.Context, c *http.Client) Result {
	code, final, body, err := get(ctx, c, "https://gemini.google.com/", nil)
	if err != nil {
		return failed(err)
	}
	r := Result{}
	if m := gmCountry.FindStringSubmatch(body); m != nil {
		r.Region = alpha2(m[1])
	}
	host := ""
	if u, err := url.Parse(final); err == nil {
		host = u.Hostname()
	}
	switch {
	case gmNotice.MatchString(body), strings.Contains(final, "unsupported"), strings.Contains(final, "available-regions"):
		return Result{Status: No}
	case gmOn.MatchString(body):
		r.Status = Yes
	case gmOff.MatchString(body):
		return Result{Status: No}
	case code == http.StatusOK && host == "gemini.google.com" && r.Region != "":
		r.Status = Yes
	case code >= 400:
		return Result{Status: Failed, Note: fmt.Sprintf("HTTP %d", code)}
	default:
		return Result{Status: Unknown}
	}
	return r
}

// alpha3 are the three-letter country codes Google's pages use, for the
// countries nodes are usually in, with the two-letter ones the apps show.
var alpha3 = map[string]string{
	"USA": "US", "CAN": "CA", "MEX": "MX", "BRA": "BR", "ARG": "AR", "CHL": "CL", "COL": "CO", "PER": "PE",
	"GBR": "GB", "IRL": "IE", "FRA": "FR", "DEU": "DE", "NLD": "NL", "BEL": "BE", "LUX": "LU", "CHE": "CH",
	"AUT": "AT", "ITA": "IT", "ESP": "ES", "PRT": "PT", "SWE": "SE", "NOR": "NO", "DNK": "DK", "FIN": "FI",
	"ISL": "IS", "POL": "PL", "CZE": "CZ", "SVK": "SK", "HUN": "HU", "ROU": "RO", "BGR": "BG", "GRC": "GR",
	"HRV": "HR", "SVN": "SI", "SRB": "RS", "EST": "EE", "LVA": "LV", "LTU": "LT", "UKR": "UA", "MDA": "MD",
	"RUS": "RU", "TUR": "TR", "ISR": "IL", "ARE": "AE", "SAU": "SA", "QAT": "QA", "EGY": "EG", "ZAF": "ZA",
	"NGA": "NG", "KEN": "KE", "IND": "IN", "PAK": "PK", "BGD": "BD", "KAZ": "KZ", "JPN": "JP", "KOR": "KR",
	"CHN": "CN", "HKG": "HK", "MAC": "MO", "TWN": "TW", "SGP": "SG", "MYS": "MY", "THA": "TH", "VNM": "VN",
	"IDN": "ID", "PHL": "PH", "KHM": "KH", "AUS": "AU", "NZL": "NZ",
}

// alpha2 is the two-letter code of a three-letter one; the three letters
// themselves for a country the table does not have.
func alpha2(code string) string {
	if c, ok := alpha3[code]; ok {
		return c
	}
	return code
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
