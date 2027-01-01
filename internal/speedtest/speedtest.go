// Package speedtest measures the download speed of a node: a file is
// fetched through a local proxy (the temporary test core of the URL test,
// one proxy user per node) for at most a time and an amount. Shared by
// NextBox for Windows (internal/core, a sing-box process) and NextBox for
// Android (nbtest, an in-process instance); scripts/sync-android.ps1 copies it.
package speedtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"nextbox/internal/i18n"
	"nextbox/internal/store"
)

// Defaults (store.Settings.SpeedTest*).
const (
	DefaultSeconds = 10
	// 100 MB: a fast node is past 50 MB in two seconds, most of them spent
	// getting up to speed. Not more: a phone on mobile data tests dozens of
	// nodes, and a download-fastest policy group tests by itself every day.
	DefaultMB = 100
	urlBase   = "https://speed.cloudflare.com/__down?bytes="
	// fallback is tried once when the default file gives nothing: Cloudflare's
	// refuses some exit addresses and now and then does not answer, with a
	// node that works
	fallback = "https://cachefly.cachefly.net/100mb.test"
	// HeaderTimeout is how long the file's server has to answer. Its own
	// time, not the latency test's: a first connection over UDP protocols
	// can take longer than a latency test is given.
	HeaderTimeout = 10 * time.Second
)

// Why a test failed, in a word (Result.Reason): the lists show it in the
// place of the speed, the whole message on request.
const (
	ReasonTimeout = "timeout" // no answer in time
	ReasonRefused = "http"    // the file's server answered, not with the file: "http:403"
	ReasonConnect = "connect" // no connection through the node
	ReasonNoData  = "nodata"  // an answer and then nothing
	ReasonStalled = "stalled" // a few bytes and then nothing: the file's address is throttled for this node
	ReasonCut     = "cut"     // a few bytes and then the connection broke
)

// A download that brought less than stallBytes and then nothing for
// stallGap did not measure the node: something on the way lets the beginning
// of this file through and no more (nodes and their providers throttle the
// well-known test files). Counted as a speed it read "500 B/s".
var stallGap = 5 * time.Second

const stallBytes = 256 << 10

// Result is the result for one node.
type Result struct {
	ID    int64  `json:"id"`
	Speed int64  `json:"speed"` // bytes per second; 0 when it failed
	Bytes int64  `json:"bytes"` // downloaded
	Error string `json:"error,omitempty"`
	// Reason is why it failed, as one of the Reason* words ("http:403" with
	// the status); "" when it did not.
	Reason string `json:"reason,omitempty"`
	At     int64  `json:"at,omitempty"` // when it was measured (unix seconds), once saved
}

// Limits are the time and amount per node, and the file.
func Limits(s store.Settings) (time.Duration, int64, string) {
	secs, mb := s.SpeedTestSeconds, s.SpeedTestMB
	if secs <= 0 {
		secs = DefaultSeconds
	}
	if mb <= 0 {
		mb = DefaultMB
	}
	secs, mb = min(secs, 60), min(mb, 1024)
	bytes := int64(mb) << 20
	u := s.SpeedTestURL
	if u == "" {
		u = urlBase + strconv.FormatInt(bytes, 10)
	}
	return time.Duration(secs) * time.Second, bytes, u
}

// Files are the test files offered to choose from, the first being the
// default (its address is made from the amount, see Limits).
var Files = []string{"", fallback}

// Fallback is the file tried when the chosen one gives nothing: the other
// one of Files; "" when the settings name a file of their own (that one is
// then the test).
func Fallback(s store.Settings) string {
	switch s.SpeedTestURL {
	case "":
		return fallback
	case fallback:
		_, bytes, _ := Limits(store.Settings{SpeedTestSeconds: s.SpeedTestSeconds, SpeedTestMB: s.SpeedTestMB})
		return urlBase + strconv.FormatInt(bytes, 10)
	}
	return ""
}

// Run is Download and, when that got no data and other is not "", Download
// from other once more. Both failing is reported with both reasons.
func Run(ctx context.Context, proxy *url.URL, file, other string, limit time.Duration, maxBytes int64, tick func(Result)) Result {
	r := Download(ctx, proxy, file, limit, maxBytes, HeaderTimeout, tick)
	if r.Error == "" || other == "" || ctx.Err() != nil {
		return r
	}
	again := Download(ctx, proxy, other, limit, maxBytes, HeaderTimeout, tick)
	if again.Error == "" {
		return again
	}
	r.Error += i18n.T("；换备用地址再试：") + again.Error
	if r.Reason == ReasonStalled && again.Reason != ReasonStalled {
		r.Reason = again.Reason // the other file failed for a reason of its own: that one says more
	}
	return r
}

// failed is a result that says why.
func failed(err error, status int) Result {
	switch {
	case status == -1:
		return Result{Error: i18n.T("测速文件只传了一点就停了，多半是这个地址被节点限速"), Reason: ReasonStalled}
	case status == -2:
		return Result{Error: i18n.T("测速文件刚开始传，连接就断了"), Reason: ReasonCut}
	case status != 0:
		return Result{Error: fmt.Sprintf(i18n.T("测速文件返回 HTTP %d"), status), Reason: ReasonRefused + ":" + strconv.Itoa(status)}
	case err == nil:
		return Result{Error: i18n.T("没有下载到数据"), Reason: ReasonNoData}
	}
	reason := ReasonConnect
	var timeout interface{ Timeout() bool }
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		reason = ReasonTimeout
	}
	return Result{Error: FirstLine(err.Error()), Reason: reason}
}

// Download fetches file through proxy until limit or maxBytes. tick gets the
// progress a few times per second.
//
// The speed is that of the download once it runs: the time before the first
// byte does not count (setting the connection up), and neither does the
// first stretch after it, while the connection is still getting up to speed
// (a second, or a third of a download shorter than three). A fast node is
// done with the whole amount in a few seconds, and counting that start
// halved its figure.
func Download(ctx context.Context, proxy *url.URL, file string, limit time.Duration, maxBytes int64, connect time.Duration, tick func(Result)) Result {
	if connect <= 0 {
		connect = HeaderTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, connect+limit)
	defer cancel()
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), ResponseHeaderTimeout: connect, DisableCompression: true}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file, nil)
	if err != nil {
		return Result{Error: err.Error(), Reason: ReasonConnect}
	}
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return failed(err, 0)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return failed(nil, resp.StatusCode)
	}
	buf := make([]byte, 64<<10)
	var got int64
	var start, last, latest time.Time
	// nothing for stallGap: the download is ended here, not at the limit
	idle := time.AfterFunc(connect+stallGap, cancel)
	defer idle.Stop()
	// how much had arrived at each moment, to leave the start out afterwards
	type mark struct {
		at    time.Duration
		bytes int64
	}
	marks := make([]mark, 0, 256)
	// the connection broke (reset, or closed short of the file's length): not
	// the file's end, and not a limit of ours
	cut := false
	for got < maxBytes {
		n, err := resp.Body.Read(buf)
		now := time.Now()
		if n > 0 {
			if start.IsZero() {
				start, last = now, now
			}
			latest = now
			idle.Reset(stallGap)
			got += int64(n)
			if since := now.Sub(start); len(marks) == 0 || since-marks[len(marks)-1].at >= 50*time.Millisecond {
				marks = append(marks, mark{since, got})
			}
			if now.Sub(last) >= 250*time.Millisecond {
				last = now
				tick(Result{Bytes: got, Speed: rate(got, now.Sub(start))})
			}
			if now.Sub(start) >= limit {
				break
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded {
				break
			}
			if got == 0 {
				return failed(err, 0)
			}
			cut = ctx.Err() == nil
			break
		}
	}
	if got == 0 {
		return failed(nil, 0)
	}
	// A connection that broke after a few bytes measured nothing either (128
	// bytes in a millisecond read as a speed): the other file is tried. One
	// that broke after a good part is measured up to there, as below.
	if cut && got < min(stallBytes, maxBytes) {
		r := failed(nil, -2)
		r.Bytes = got
		return r
	}
	stalled := time.Since(latest) >= stallGap-200*time.Millisecond
	if stalled && got < min(stallBytes, maxBytes) {
		r := failed(nil, -1)
		r.Bytes = got
		return r
	}
	// (a download that stopped after a good part of it is measured up to
	// where it stopped: the wait after it is not the node's speed)
	total := time.Since(start)
	if stalled {
		total = latest.Sub(start)
	}
	skip := min(time.Second, total/3)
	var early mark
	for _, m := range marks {
		if m.at > skip {
			break
		}
		early = m
	}
	// too little left to measure (a tiny file, a stalled download): all of it
	if total-early.at < 100*time.Millisecond || got-early.bytes <= 0 {
		return Result{Bytes: got, Speed: rate(got, total)}
	}
	return Result{Bytes: got, Speed: rate(got-early.bytes, total-early.at)}
}

func rate(bytes int64, d time.Duration) int64 {
	if d < 50*time.Millisecond {
		d = 50 * time.Millisecond
	}
	return int64(float64(bytes) / d.Seconds())
}

// FirstLine is the useful line of an error message: when it has several,
// the first is our own prefix and the core's message follows.
func FirstLine(s string) string {
	for i, c := range s {
		if c == '\n' {
			rest := s[i+1:]
			for j, c2 := range rest {
				if c2 == '\n' {
					return rest[:j]
				}
			}
			return rest
		}
	}
	return s
}
