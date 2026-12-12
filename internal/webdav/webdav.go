// Package webdav keeps backups on a WebDAV server (坚果云, Nextcloud, a NAS):
// upload, list, download and prune the backups of one folder.
package webdav

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

// Config is where the backups go. Dir is a folder under URL ("NextBox/").
type Config struct {
	URL      string `json:"url"`
	User     string `json:"user"`
	Password string `json:"password"`
	Dir      string `json:"dir"`
	// Auto is "" (off), AutoOnChange or AutoDaily.
	Auto string `json:"auto,omitempty"`
	// BackupPassword, when set, encrypts the backups uploaded (the files
	// hold the subscription links).
	BackupPassword string `json:"backupPassword,omitempty"`
}

const (
	AutoOnChange = "change"
	AutoDaily    = "daily"
	// DefaultDir is the folder used when none is given.
	DefaultDir = "NextBox"
	// Keep is how many backups of one device stay on the server.
	Keep = 30
)

// Ready reports whether the server is filled in.
func (c Config) Ready() bool { return strings.TrimSpace(c.URL) != "" }

// File is a backup on the server.
type File struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Device   string    `json:"device"` // from the name, see FileName
}

// FileName names a backup of device made at t: NextBox-<device>-<time>.json.
func FileName(device string, t time.Time) string {
	return "NextBox-" + cleanDevice(device) + "-" + t.Format("20060102-150405") + ".json"
}

func cleanDevice(d string) string {
	d = strings.TrimSpace(d)
	var b strings.Builder
	for _, r := range d {
		switch {
		case r == '-' || r == '/' || r == '\\' || r == ' ' || r == ':' || r < 32:
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "device"
	}
	return b.String()
}

// deviceOf reads the device back from a FileName.
func deviceOf(name string) string {
	s := strings.TrimSuffix(strings.TrimPrefix(name, "NextBox-"), ".json")
	if i := strings.LastIndex(s, "-"); i > 0 {
		s = s[:i] // the time's second part
		if j := strings.LastIndex(s, "-"); j > 0 {
			return s[:j]
		}
	}
	return ""
}

// Client talks to one server.
type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{cfg: cfg, http: hc}
}

// dirURL is the folder's URL, ending in "/".
func (c *Client) dirURL() (string, error) {
	base := strings.TrimSpace(c.cfg.URL)
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New(i18n.T("WebDAV 地址无效"))
	}
	dir := strings.Trim(strings.TrimSpace(c.cfg.Dir), "/")
	if dir == "" {
		dir = DefaultDir
	}
	u.Path = path.Join("/", u.Path, dir) + "/"
	return u.String(), nil
}

func (c *Client) do(ctx context.Context, method, target string, body []byte, header map[string]string) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rd)
	if err != nil {
		return nil, err
	}
	if c.cfg.User != "" || c.cfg.Password != "" {
		req.SetBasicAuth(c.cfg.User, c.cfg.Password)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		resp.Body.Close()
		return nil, errors.New(i18n.T("WebDAV 用户名或密码错误"))
	}
	return resp, nil
}

func statusErr(resp *http.Response) error {
	return fmt.Errorf(i18n.T("WebDAV 服务器返回 %s"), resp.Status)
}

// Check makes sure the folder is there (creating it) and can be listed.
func (c *Client) Check(ctx context.Context) error {
	if _, err := c.List(ctx); err == nil {
		return nil
	}
	if err := c.mkdir(ctx); err != nil {
		return err
	}
	_, err := c.List(ctx)
	return err
}

// mkdir creates the folder and the folders above it.
func (c *Client) mkdir(ctx context.Context) error {
	full, err := c.dirURL()
	if err != nil {
		return err
	}
	u, _ := url.Parse(full)
	base, _ := url.Parse(strings.TrimSpace(c.cfg.URL))
	rest := strings.TrimPrefix(strings.Trim(u.Path, "/"), strings.Trim(base.Path, "/"))
	cur := *base
	for _, part := range strings.Split(strings.Trim(rest, "/"), "/") {
		if part == "" {
			continue
		}
		cur.Path = path.Join("/", cur.Path, part) + "/"
		resp, err := c.do(ctx, "MKCOL", cur.String(), nil, nil)
		if err != nil {
			return err
		}
		resp.Body.Close()
		// 405: there already
		if resp.StatusCode >= 300 && resp.StatusCode != http.StatusMethodNotAllowed {
			return statusErr(resp)
		}
	}
	return nil
}

// Upload stores a backup under name.
func (c *Client) Upload(ctx context.Context, name string, data []byte) error {
	dir, err := c.dirURL()
	if err != nil {
		return err
	}
	put := func() (*http.Response, error) {
		return c.do(ctx, http.MethodPut, dir+url.PathEscape(name), data, map[string]string{"Content-Type": "application/json"})
	}
	resp, err := put()
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusNotFound {
		// no folder yet
		if err := c.mkdir(ctx); err != nil {
			return err
		}
		if resp, err = put(); err != nil {
			return err
		}
		resp.Body.Close()
	}
	if resp.StatusCode >= 300 {
		return statusErr(resp)
	}
	return nil
}

// Download fetches a backup.
func (c *Client) Download(ctx context.Context, name string) ([]byte, error) {
	dir, err := c.dirURL()
	if err != nil {
		return nil, err
	}
	resp, err := c.do(ctx, http.MethodGet, dir+url.PathEscape(name), nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, statusErr(resp)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

// Delete removes a backup.
func (c *Client) Delete(ctx context.Context, name string) error {
	dir, err := c.dirURL()
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, http.MethodDelete, dir+url.PathEscape(name), nil, nil)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotFound {
		return statusErr(resp)
	}
	return nil
}

type multistatus struct {
	Responses []struct {
		Href  string `xml:"href"`
		Props []struct {
			Prop struct {
				Length     int64  `xml:"getcontentlength"`
				Modified   string `xml:"getlastmodified"`
				Collection *struct {
					XMLName xml.Name
				} `xml:"resourcetype>collection"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// List gives the backups in the folder, newest first.
func (c *Client) List(ctx context.Context) ([]File, error) {
	dir, err := c.dirURL()
	if err != nil {
		return nil, err
	}
	body := []byte(`<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:getcontentlength/><d:getlastmodified/><d:resourcetype/></d:prop></d:propfind>`)
	resp, err := c.do(ctx, "PROPFIND", dir, body, map[string]string{"Depth": "1", "Content-Type": "application/xml"})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus && resp.StatusCode != http.StatusOK {
		return nil, statusErr(resp)
	}
	var ms multistatus
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&ms); err != nil {
		return nil, errors.New(i18n.T("WebDAV 服务器的回复无法识别"))
	}
	var out []File
	for _, r := range ms.Responses {
		href, _ := url.PathUnescape(r.Href)
		name := path.Base(strings.TrimSuffix(href, "/"))
		if !strings.HasPrefix(name, "NextBox-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		f := File{Name: name, Device: deviceOf(name)}
		for _, ps := range r.Props {
			if ps.Prop.Collection != nil {
				continue
			}
			if ps.Prop.Length > 0 {
				f.Size = ps.Prop.Length
			}
			if t, err := http.ParseTime(ps.Prop.Modified); err == nil {
				f.Modified = t
			}
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name || (out[i].Name == out[j].Name && out[i].Modified.After(out[j].Modified)) })
	sort.SliceStable(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out, nil
}

// Prune deletes the backups of device beyond the newest keep.
func (c *Client) Prune(ctx context.Context, device string, keep int) error {
	files, err := c.List(ctx)
	if err != nil {
		return err
	}
	dev := cleanDevice(device)
	n := 0
	for _, f := range files {
		if f.Device != dev {
			continue
		}
		n++
		if n > keep {
			if err := c.Delete(ctx, f.Name); err != nil {
				return err
			}
		}
	}
	return nil
}
