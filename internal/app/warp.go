package app

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"nextbox/internal/i18n"
	"nextbox/internal/store"
	"nextbox/internal/warp"
)

// WarpGroup is the group WARP nodes are added to.
const WarpGroup = "WARP"

// AddWarp creates a Cloudflare WARP device and adds it as a WireGuard node
// to the "WARP" group (made when missing). The request goes through the
// proxy while connected.
func (a *App) AddWarp() (store.Profile, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if a.isRunning() {
		if pu, err := url.Parse("http://" + proxyAddr(a.store.Settings())); err == nil {
			transport.Proxy = http.ProxyURL(pu)
		}
	}
	defer transport.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	name, ob, err := warp.Register(ctx, &http.Client{Transport: transport})
	if err != nil {
		return store.Profile{}, err
	}
	p, err := addWarpNode(a.store, name, ob)
	if err != nil {
		return store.Profile{}, err
	}
	a.log(i18n.T("已添加 WARP 节点: ") + p.Name)
	a.emitProfiles(p.GroupID)
	a.emitState()
	return p, nil
}

// addWarpNode adds the node to the WARP group.
func addWarpNode(st *store.Store, name string, ob map[string]any) (store.Profile, error) {
	var gid int64
	for _, g := range st.Groups() {
		if g.Name == WarpGroup && g.URL == "" {
			gid = g.ID
		}
	}
	if gid == 0 {
		g, err := st.AddGroup(store.Group{Name: WarpGroup})
		if err != nil {
			return store.Profile{}, err
		}
		gid = g.ID
	}
	added, err := st.AddProfiles(gid, []store.Profile{{Name: name, Type: "wireguard", Outbound: ob}})
	if err != nil || len(added) == 0 {
		return store.Profile{}, err
	}
	return added[0], nil
}
