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
	DefaultMB      = 50
	urlBase        = "https://speed.cloudflare.com/__down?bytes="
)

// Result is the result for one node.
type Result struct {
	ID    int64  `json:"id"`
	Speed int64  `json:"speed"` // bytes per second; 0 when it failed
	Bytes int64  `json:"bytes"` // downloaded
	Error string `json:"error,omitempty"`
	At    int64  `json:"at,omitempty"` // when it was measured (unix seconds), once saved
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

// Download fetches file through proxy until limit or maxBytes; the speed is
// measured from the first byte, so the connection set-up does not count.
// tick gets the progress a few times per second.
func Download(ctx context.Context, proxy *url.URL, file string, limit time.Duration, maxBytes int64, connect time.Duration, tick func(Result)) Result {
	if connect <= 0 {
		connect = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, connect+limit)
	defer cancel()
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), ResponseHeaderTimeout: connect, DisableCompression: true}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file, nil)
	if err != nil {
		return Result{Error: err.Error()}
	}
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return Result{Error: FirstLine(err.Error())}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{Error: fmt.Sprintf(i18n.T("测速文件返回 HTTP %d"), resp.StatusCode)}
	}
	buf := make([]byte, 64<<10)
	var got int64
	var start, last time.Time
	for got < maxBytes {
		n, err := resp.Body.Read(buf)
		now := time.Now()
		if n > 0 {
			if start.IsZero() {
				start, last = now, now
			}
			got += int64(n)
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
				return Result{Error: FirstLine(err.Error())}
			}
			break
		}
	}
	if got == 0 {
		return Result{Error: i18n.T("没有下载到数据")}
	}
	return Result{Bytes: got, Speed: rate(got, time.Since(start))}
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
