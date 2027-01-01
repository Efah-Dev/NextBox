package core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"nextbox/internal/i18n"
	"strconv"
	"time"
)

// API is a minimal client for the sing-box clash API.
type API struct {
	Addr   string // host:port
	Secret string
	client *http.Client
}

func NewAPI(addr, secret string) *API {
	return &API{Addr: addr, Secret: secret, client: &http.Client{}}
}

func (a *API) request(ctx context.Context, method, path string) (*http.Response, error) {
	return a.send(ctx, method, path, nil)
}

func (a *API) send(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://"+a.Addr+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if a.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+a.Secret)
	}
	return a.client.Do(req)
}

func (a *API) getJSON(ctx context.Context, path string, v any) error {
	resp, err := a.request(ctx, http.MethodGet, path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return apiError(resp)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func apiError(resp *http.Response) error {
	var e struct {
		Message string `json:"message"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		return errors.New(e.Message)
	}
	return fmt.Errorf("HTTP %d", resp.StatusCode)
}

func (a *API) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var v map[string]any
	return a.getJSON(ctx, "/version", &v)
}

// SelectProxy makes the selector outbound `group` use the outbound `name`.
// Connections that are already open stay on the outbound they started with.
func (a *API) SelectProxy(ctx context.Context, group, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	body, err := json.Marshal(map[string]string{"name": name})
	if err != nil {
		return err
	}
	resp, err := a.send(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return apiError(resp)
	}
	return nil
}

// SelectedProxy returns the outbound the selector `group` currently uses.
func (a *API) SelectedProxy(ctx context.Context, group string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var v struct {
		Now string `json:"now"`
	}
	err := a.getJSON(ctx, "/proxies/"+url.PathEscape(group), &v)
	return v.Now, err
}

// Delay runs a URL test through the outbound with the given tag.
func (a *API) Delay(ctx context.Context, tag, testURL string, timeoutMs int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs+2000)*time.Millisecond)
	defer cancel()
	q := url.Values{}
	q.Set("url", testURL)
	q.Set("timeout", strconv.Itoa(timeoutMs))
	var v struct {
		Delay int `json:"delay"`
	}
	if err := a.getJSON(ctx, "/proxies/"+url.PathEscape(tag)+"/delay?"+q.Encode(), &v); err != nil {
		return -1, err
	}
	if v.Delay <= 0 {
		return -1, errors.New(i18n.T("超时"))
	}
	return v.Delay, nil
}

// TestGroup has a policy group test its members now; an automatic
// (urltest) group then switches to the fastest one.
func (a *API) TestGroup(ctx context.Context, tag string, timeoutMs int) error {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs+2000)*time.Millisecond)
	defer cancel()
	q := url.Values{}
	q.Set("timeout", strconv.Itoa(timeoutMs))
	var v map[string]any
	return a.getJSON(ctx, "/group/"+url.PathEscape(tag)+"/delay?"+q.Encode(), &v)
}

type ConnMetadata struct {
	Network         string `json:"network"`
	Type            string `json:"type"`
	SourceIP        string `json:"sourceIP"`
	DestinationIP   string `json:"destinationIP"`
	SourcePort      string `json:"sourcePort"`
	DestinationPort string `json:"destinationPort"`
	Host            string `json:"host"`
	ProcessPath     string `json:"processPath"`
}

type Connection struct {
	ID       string       `json:"id"`
	Metadata ConnMetadata `json:"metadata"`
	Upload   int64        `json:"upload"`
	Download int64        `json:"download"`
	Start    string       `json:"start"`
	Chains   []string     `json:"chains"`
	Rule     string       `json:"rule"`
	// Match is filled in by NextBox: the routing step the connection took.
	Match *ConnMatch `json:"match,omitempty"`
}

type Connections struct {
	DownloadTotal int64        `json:"downloadTotal"`
	UploadTotal   int64        `json:"uploadTotal"`
	Memory        int64        `json:"memory"`
	Connections   []Connection `json:"connections"`
}

func (a *API) Connections(ctx context.Context) (*Connections, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	v := &Connections{}
	if err := a.getJSON(ctx, "/connections", v); err != nil {
		return nil, err
	}
	if v.Connections == nil {
		v.Connections = []Connection{}
	}
	return v, nil
}

func (a *API) CloseConnection(ctx context.Context, id string) error {
	path := "/connections"
	if id != "" {
		path += "/" + url.PathEscape(id)
	}
	return a.delete(ctx, path)
}

// delete sends a DELETE. An answer that is an error is one: a reset the core
// refused has not been done.
func (a *API) delete(ctx context.Context, path string) error {
	resp, err := a.request(ctx, http.MethodDelete, path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return apiError(resp)
	}
	return nil
}

// ResetProxied has the core close the connections that go through a node and
// drop the connections its nodes keep open to their servers; the direct
// connections stay (NextBox-core's DELETE /connections?scope=proxy).
func (a *API) ResetProxied(ctx context.Context) error {
	return a.delete(ctx, "/connections?scope=proxy")
}

// ResetOutbound is ResetProxied for one node: only the connections that go
// through the outbound tag are closed, and only that outbound drops what it
// keeps open to its server (NextBox-core's DELETE
// /connections?scope=proxy&outbound=<tag>). A core that does not know the
// parameter yet (1.0.6 and older) takes it for ResetProxied.
func (a *API) ResetOutbound(ctx context.Context, tag string) error {
	return a.delete(ctx, "/connections?scope=proxy&outbound="+url.QueryEscape(tag))
}

// StreamTraffic calls fn every second with the current up/down speed (bytes/s)
// until ctx is cancelled or the core goes away.
func (a *API) StreamTraffic(ctx context.Context, fn func(up, down int64)) error {
	resp, err := a.request(ctx, http.MethodGet, "/traffic")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return apiError(resp)
	}
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		var t struct {
			Up   int64 `json:"up"`
			Down int64 `json:"down"`
		}
		if json.Unmarshal(sc.Bytes(), &t) == nil {
			fn(t.Up, t.Down)
		}
	}
	return sc.Err()
}

// ConnMatch is the routing step a connection matched, as the connections
// page names it.
type ConnMatch struct {
	// Source is "rule" (one of the user's rules or rule sets), "scene",
	// "private" (LAN addresses), "excluded" (TUN exclusions), "dns" (DNS
	// queries the core answers itself), "probe" (the exit and unlock checks
	// NextBox makes itself), "final" (no step matched) or
	// "other" (Rule says which).
	Source string `json:"source"`
	Scene  string `json:"scene,omitempty"`
	// For a rule: what it is called and what it matches, so that the page
	// can name it the way the rules page does.
	Name   string   `json:"name,omitempty"`
	App    string   `json:"app,omitempty"`
	Kind   string   `json:"kind,omitempty"`
	Values []string `json:"values,omitempty"` // the first few
	Count  int      `json:"count,omitempty"`  // values (or items of a rule set) in all
}
