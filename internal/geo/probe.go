package geo

// Measuring a request through a proxy and asking where it leaves (the exit
// IP and its network): the home page's exit check on both systems, and the
// URL test of NextBox for Windows.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

const (
	// DefaultTestURL is the test URL of new installs (the one FlClash uses).
	DefaultTestURL = "https://www.gstatic.com/generate_204"
	// GoogleTestURL was the default until Windows 2.5.3 / Android 2.3.3.
	GoogleTestURL = "https://www.google.com/generate_204"
)

// FallbackTestURL is asked when testURL does not answer through a node,
// before the node counts as down: a test URL can fail where the node works
// (a node relayed by Cloudflare cannot reach Cloudflare's own sites, such as
// cp.cloudflare.com). Neither of the two is on Cloudflare.
func FallbackTestURL(testURL string) string {
	if testURL == DefaultTestURL {
		return GoogleTestURL
	}
	return DefaultTestURL
}

// RTT is a measured test URL: MS is the round trip on an open connection
// (the second request), First how long the first one took, connecting to
// the node and its handshakes included.
type RTT struct {
	MS    int
	First time.Duration
}

// MeasureRTT sends two requests over one kept-alive connection through the
// proxy and times the second one. The first request pays for the TCP and
// TLS / Reality handshakes; the second shows the real round trip a user feels
// on an open connection (the same method NekoBox uses for "URL test").
//
// The node works when the first request is answered within timeout. Should
// only the second one fail, the first one's time stands in for it.
func MeasureRTT(ctx context.Context, proxy *url.URL, testURL string, timeout time.Duration) (int, error) {
	r, err := Measure(ctx, proxy, testURL, timeout)
	return r.MS, err
}

// Measure is MeasureRTT with the time of the first request.
func Measure(ctx context.Context, proxy *url.URL, testURL string, timeout time.Duration) (RTT, error) {
	return measure(ctx, proxy, testURL, timeout, false)
}

// measure is Measure; once: only the first request is made, and its time is
// the result (for a caller that asks whether there is an answer, not how fast
// an open connection is).
func measure(ctx context.Context, proxy *url.URL, testURL string, timeout time.Duration, once bool) (RTT, error) {
	tr := &http.Transport{
		Proxy:               http.ProxyURL(proxy),
		MaxIdleConnsPerHost: 1,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: timeout,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: timeout}

	get := func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, testURL, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		if resp.StatusCode >= 500 {
			return fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return nil
	}
	start := time.Now()
	if err := get(); err != nil {
		return RTT{MS: -1}, SimplifyErr(err)
	}
	first := time.Since(start)
	if once {
		return RTT{MS: millis(first), First: first}, nil
	}
	start = time.Now()
	if err := get(); err != nil {
		return RTT{MS: millis(first), First: first}, nil
	}
	return RTT{MS: millis(time.Since(start)), First: first}, nil
}

func millis(d time.Duration) int { return max(1, int(d.Milliseconds())) }

// MeasureEither asks whether testURL or FallbackTestURL(testURL) answers
// through the proxy: a test URL can fail where the way works (see
// FallbackTestURL), and the stall monitor must not take that for a node that
// is down. One request each, side by side: the fallback is asked as soon as
// the first address has failed, or has kept silent for a third of the
// timeout. Whichever answers first is the result, and all of it is over
// within timeout (the fallback has what is left of it: two thirds when the
// first address is silent).
//
// The time reported, MS and First alike, is how long the request that
// answered took by itself, connecting to the node and its handshakes
// included: not counted from the start when it was the fallback's. That is
// the node's time, which is what a caller compares with a limit of its own
// (stall.SlowMs). When neither answers, the error is the first address's.
func MeasureEither(ctx context.Context, proxy *url.URL, testURL string, timeout time.Duration) (RTT, error) {
	return measureEither(ctx, proxy, testURL, FallbackTestURL(testURL), timeout)
}

func measureEither(ctx context.Context, proxy *url.URL, testURL, alt string, timeout time.Duration) (RTT, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel() // the one that is still on its way is given up
	type answer struct {
		rtt RTT
		err error
		alt bool
	}
	out := make(chan answer, 2)
	start := time.Now()
	go func() {
		r, err := measure(ctx, proxy, testURL, timeout, true)
		out <- answer{r, err, false}
	}()
	head := time.NewTimer(timeout / 3)
	defer head.Stop()
	left, asked := 1, false
	ask := func() {
		rest := timeout - time.Since(start)
		if asked || rest <= 0 {
			return
		}
		asked = true
		left++
		go func() {
			r, err := measure(ctx, proxy, alt, rest, true)
			out <- answer{r, err, true}
		}()
	}
	var first, second error
	for left > 0 {
		select {
		case <-head.C:
			ask()
		case a := <-out:
			left--
			if a.err == nil {
				return a.rtt, nil
			}
			if a.alt {
				second = a.err
			} else {
				first = a.err
				ask()
			}
		}
	}
	if first == nil {
		first = second
	}
	return RTT{MS: -1}, first
}

// Exit is what ProbeExit learned about the node in use.
type Exit struct {
	MS int // the latency; -1 when neither test URL answered
	Location
	// TestErr is set when the test URL did not answer but its fallback did:
	// the node works, only the test URL cannot be reached through it.
	TestErr error
	// Log tells what was asked and how it went, for the debug log.
	Log string
}

// ProbeExit measures the test URL through proxy (see Measure), falls back to
// FallbackTestURL when it does not answer, and asks where requests leave.
// The error is a *ProbeError: ProbeStepTest when no test URL answered (the
// node is down), ProbeStepTrace when only the location is unknown.
func ProbeExit(ctx context.Context, proxy *url.URL, testURL string, timeout time.Duration) (Exit, error) {
	var e Exit
	var log []string
	r, err := Measure(ctx, proxy, testURL, timeout)
	log = append(log, rttLog(testURL, r, err))
	if err != nil && ctx.Err() == nil {
		alt := FallbackTestURL(testURL)
		r2, err2 := Measure(ctx, proxy, alt, timeout)
		log = append(log, rttLog(alt, r2, err2))
		if err2 == nil {
			e.TestErr, r, err = err, r2, nil
		}
	}
	e.MS = r.MS
	if err != nil {
		e.MS = -1
		e.Log = strings.Join(log, "; ")
		return e, &ProbeError{ProbeStepTest, err}
	}
	loc, src, err := locate(ctx, proxy, timeout)
	if err != nil {
		log = append(log, "location: "+SimplifyErr(err).Error())
	} else {
		log = append(log, "location: "+src)
	}
	e.Location = loc
	e.Log = strings.Join(log, "; ")
	if err != nil {
		return e, &ProbeError{ProbeStepTrace, SimplifyErr(err)}
	}
	return e, nil
}

func rttLog(u string, r RTT, err error) string {
	host := u
	if p, e := url.Parse(u); e == nil && p.Host != "" {
		host = p.Host
	}
	if err != nil {
		return host + ": " + err.Error()
	}
	return fmt.Sprintf("%s: first %d ms, then %d ms", host, r.First.Milliseconds(), r.MS)
}

// Locate asks where requests sent through the proxy come from. Each try is
// a new connection through the node: the Cloudflare trace, then ipinfo.io
// (a node relayed by Cloudflare cannot reach Cloudflare's own sites), then
// the trace at Cloudflare's DNS address (no name lookup on the node). The
// first error is reported when none answers.
func Locate(ctx context.Context, proxy *url.URL, timeout time.Duration) (Location, error) {
	loc, _, err := locate(ctx, proxy, timeout)
	return loc, err
}

func locate(ctx context.Context, proxy *url.URL, timeout time.Duration) (Location, string, error) {
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), ForceAttemptHTTP2: true, TLSHandshakeTimeout: timeout}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: timeout}
	loc, err := Trace(ctx, client)
	if err == nil || ctx.Err() != nil {
		return loc, "cloudflare", err
	}
	if IPInfoURL != "" {
		if l, err2 := IPInfoAt(ctx, client, IPInfoURL); err2 == nil {
			return l, "ipinfo.io", nil
		}
	}
	if TraceFallbackURL != "" && ctx.Err() == nil {
		if l, err2 := TraceAt(ctx, client, TraceFallbackURL); err2 == nil {
			return l, "1.1.1.1", nil
		}
	}
	return loc, "", err
}

// The Cloudflare trace at addresses of one kind: asked by address, so that
// the answer can only be the node's exit of that kind. Tests point them at a
// local server.
var (
	TraceV4URLs = []string{"https://1.1.1.1/cdn-cgi/trace", "https://1.0.0.1/cdn-cgi/trace"}
	TraceV6URLs = []string{"https://[2606:4700:4700::1111]/cdn-cgi/trace", "https://[2606:4700:4700::1001]/cdn-cgi/trace"}
)

// LocateFamily is Locate for one kind of address: family "4" or "6" asks
// where requests to an IPv4 (IPv6) address come from, "" is Locate. A node
// without a way out of that kind gives an error.
func LocateFamily(ctx context.Context, proxy *url.URL, timeout time.Duration, family string) (Location, error) {
	var urls []string
	switch family {
	case "4":
		urls = TraceV4URLs
	case "6":
		urls = TraceV6URLs
	default:
		return Locate(ctx, proxy, timeout)
	}
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), ForceAttemptHTTP2: true, TLSHandshakeTimeout: timeout}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: timeout}
	var first error
	for _, u := range urls {
		loc, err := TraceAt(ctx, client, u)
		if err == nil {
			err = wrongFamily(loc, family) // (trace.go)
		}
		if err == nil || ctx.Err() != nil {
			return loc, err
		}
		if first == nil {
			first = err
		}
	}
	return Location{}, first
}

// IPInfoURL answers with the IP and country a request comes from, outside
// Cloudflare; tests point it at a local server.
var IPInfoURL = "https://ipinfo.io/json"

// IPInfoAt asks an ipinfo.io style service ({"ip": ..., "country": "US"}).
func IPInfoAt(ctx context.Context, client *http.Client, rawURL string) (Location, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Location{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Location{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Location{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var v struct {
		IP      string `json:"ip"`
		Country string `json:"country"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&v); err != nil {
		return Location{}, err
	}
	loc := Location{Country: Code(v.Country)}
	if net.ParseIP(v.IP) != nil {
		loc.IP = v.IP
	}
	if loc.IP == "" || loc.Country == "" {
		return loc, errors.New("no country in the answer")
	}
	return loc, nil
}

// Which request of ProbeExit failed.
const (
	ProbeStepTest  = "test"  // no test URL answered: the node is down
	ProbeStepTrace = "trace" // where requests leave is unknown
)

// ProbeError is a failed ProbeExit: Step says which request it was.
type ProbeError struct {
	Step string
	Err  error
}

func (e *ProbeError) Error() string { return e.Err.Error() }
func (e *ProbeError) Unwrap() error { return e.Err }

// ExitNetwork asks, through the proxy, which network ip belongs to.
func ExitNetwork(ctx context.Context, proxy *url.URL, ip string, timeout time.Duration) (Network, error) {
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), ForceAttemptHTTP2: true, TLSHandshakeTimeout: timeout}
	defer tr.CloseIdleConnections()
	n, err := LookupASN(ctx, &http.Client{Transport: tr, Timeout: timeout}, ip)
	if err != nil {
		return n, SimplifyErr(err)
	}
	return n, nil
}

// SimplifyErr strips Go's "Get \"url\": proxyconnect ..." wrapping.
func SimplifyErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
		return errors.New(i18n.T("超时"))
	}
	return err
}
