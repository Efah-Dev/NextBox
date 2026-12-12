package app

// 局域网分享 (v2.7): hand a backup to another NextBox on the same network.
// This computer shares with a QR code for a phone to scan, and receives
// from a phone that shows a six-digit code (see internal/lanshare).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"rsc.io/qr"

	"nextbox/internal/i18n"
	"nextbox/internal/lanshare"
	"nextbox/internal/store"
)

// ShareView is an open share as the window shows it.
type ShareView struct {
	Code    string   `json:"code"`
	URI     string   `json:"uri"`
	QR      string   `json:"qr"` // an SVG picture of URI
	Addrs   []string `json:"addrs"`
	Port    int      `json:"port"`
	Expires int64    `json:"expires"` // unix seconds
}

// StartShare shares this computer's configuration: everything, or only the
// subscriptions and nodes (with the policy groups).
func (a *App) StartShare(all bool) (ShareView, error) {
	if a.store.Locked() {
		return ShareView{}, errors.New(i18n.T("配置已锁定"))
	}
	o := BackupOptions{Nodes: true}
	if all {
		o = allParts
	}
	a.store.Flush()
	data, err := a.backupBytes(o)
	if err != nil {
		return ShareView{}, err
	}
	sum := lanshare.Summary{Settings: all}
	if raw, err := a.store.ExportData(); err == nil {
		if d, err := store.SummarizeData(raw); err == nil {
			sum.Groups, sum.Nodes, sum.Policies = d.Subscriptions, d.Nodes+d.Chains, d.Policies
		}
	}
	if all {
		for _, r := range a.store.Settings().Rules {
			if !r.IsStep() {
				sum.Rules++
			}
		}
	}
	a.StopShare()
	sh, err := lanshare.Start(data, sum, deviceName(), backupPlatform, true)
	if err != nil {
		return ShareView{}, err
	}
	a.mu.Lock()
	a.share = sh
	a.mu.Unlock()
	a.log(i18n.T("已开始局域网分享，5 分钟内有效"))
	return ShareView{Code: sh.Code, URI: sh.URI(), QR: qrSVG(sh.URI()), Addrs: sh.Addrs, Port: sh.Port, Expires: sh.Expires.Unix()}, nil
}

// ShareStatus is the state of the open share (lanshare.Waiting, Done, …;
// "" when there is none) and who took it.
func (a *App) ShareStatus() map[string]string {
	a.mu.Lock()
	sh := a.share
	a.mu.Unlock()
	if sh == nil {
		return map[string]string{"status": ""}
	}
	st, peer := sh.Status()
	return map[string]string{"status": st, "peer": peer}
}

// StopShare ends the open share.
func (a *App) StopShare() {
	a.mu.Lock()
	sh := a.share
	a.share = nil
	a.mu.Unlock()
	if sh != nil {
		sh.Stop()
	}
}

// FindShares lists the devices sharing on this network.
func (a *App) FindShares() ([]lanshare.Meta, error) {
	return lanshare.Discover(a.ctx, 1500*time.Millisecond)
}

// ReceiveShare takes the share at host ("ip:port", or a QR text) with the
// code, and gets it ready for the import dialog; it returns the file path.
func (a *App) ReceiveShare(host, code string) (string, error) {
	secret := ""
	if h, c, k, ok := lanshare.ParseURI(host); ok {
		host, code, secret = h, c, k
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return "", errors.New(i18n.T("请输入对方显示的地址"))
	}
	if !strings.Contains(host, ":") {
		return "", errors.New(i18n.T("地址要带端口，例如 192.168.1.8:47123"))
	}
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	data, m, err := lanshare.Fetch(ctx, host, code, secret)
	if errors.Is(err, lanshare.ErrWrongCode) {
		return "", errors.New(i18n.T("配对码不对"))
	}
	if err != nil {
		return "", err
	}
	if !json.Valid(data) {
		return "", errors.New(i18n.T("不是有效的备份文件"))
	}
	a.log(fmt.Sprintf(i18n.T("已收到 %s 的分享"), m.Device))
	return a.incoming(data, "share-"+time.Now().Format("150405")+".json")
}

// qrSVG draws text as a QR code.
func qrSVG(text string) string {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return ""
	}
	n, quiet := c.Size, 2
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="#fff"/><path fill="#000" d="`, n+2*quiet, n+2*quiet)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}
