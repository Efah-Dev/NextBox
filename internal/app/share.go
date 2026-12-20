package app

// 局域网分享 (v2.7): hand a backup to another NextBox on the same network.
// The computer always connects out, so that its firewall never stands in
// the way: it takes what a phone shares, and sends to a phone that waits to
// receive (see internal/lanshare).

import (
	"strconv"
	"net"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"nextbox/internal/i18n"
	"nextbox/internal/lanshare"
)

// FindShares lists the devices on this network that share or wait to
// receive (lanshare.Meta.Mode).
func (a *App) FindShares() ([]lanshare.Meta, error) {
	return lanshare.Discover(a.ctx, 2500*time.Millisecond)
}

// hostsOf reads where to reach a device: a found one's addresses, or an
// address typed in ("192.168.1.8", or with the port the device shows when
// it is not the usual one).
func hostsOf(host string, found []string) ([]string, error) {
	if len(found) > 0 {
		return found, nil
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New(i18n.T("请输入对方显示的地址"))
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(lanshare.SharePort))
	}
	return []string{host}, nil
}

// ReceiveShare takes what a phone shares with the code it shows (hosts: its
// addresses from FindShares, or one typed in) and gets it ready for the
// import dialog; it returns the file path.
func (a *App) ReceiveShare(host string, hosts []string, code string) (string, error) {
	hs, err := hostsOf(host, hosts)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	data, m, err := lanshare.FetchAny(ctx, hs, code, "")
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

// SendToPhone sends this computer's configuration (all of it, or the
// subscriptions and nodes) to a phone waiting to receive, with its code.
func (a *App) SendToPhone(host string, hosts []string, code string, all bool) (string, error) {
	hs, err := hostsOf(host, hosts)
	if err != nil {
		return "", err
	}
	if a.store.Locked() {
		return "", errors.New(i18n.T("配置已锁定"))
	}
	o := BackupOptions{Nodes: true}
	if all {
		o = allParts
	}
	a.store.Flush()
	data, err := a.backupBytes(o)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	m, err := lanshare.Push(ctx, hs, code, data)
	if err != nil {
		return "", err
	}
	msg := fmt.Sprintf(i18n.T("已发送到 %s"), m.Device)
	a.log(msg)
	return msg, nil
}
