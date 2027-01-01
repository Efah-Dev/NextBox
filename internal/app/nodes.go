package app

// Groups, subscriptions, nodes and latency tests.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"nextbox/internal/config"
	"nextbox/internal/errtext"
	"nextbox/internal/i18n"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"nextbox/internal/core"
	"nextbox/internal/link"
	"nextbox/internal/store"
	"nextbox/internal/sub"
)

// ---------------------------------------------------------------- groups

func (a *App) SetCurrentGroup(id int64) error {
	err := a.store.SetCurrentGroup(id)
	a.emitState()
	return err
}

func (a *App) AddGroup(name string) (store.Group, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return store.Group{}, errors.New(i18n.T("请输入分组名称"))
	}
	g, err := a.store.AddGroup(store.Group{Name: name})
	if err == nil {
		a.store.SetCurrentGroup(g.ID)
	}
	a.emitState()
	return g, err
}

// AddSubscription adds a subscription and downloads it. name is the name the
// user typed or the link itself carries (link.Classified.Named); with none,
// the subscription is called what its server calls it, else by the host of
// its address, and that name follows the server from then on
// (store.Group.AutoName). A download that fails leaves the group, which can
// then be updated again.
func (a *App) AddSubscription(name, url string) (string, error) {
	return a.addSubscription(name, url, "")
}

func (a *App) addSubscription(name, url, userAgent string) (string, error) {
	url = strings.TrimSpace(url)
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", errors.New(i18n.T("订阅地址必须以 http:// 或 https:// 开头"))
	}
	g := store.Group{Name: strings.TrimSpace(name), URL: url, UserAgent: strings.TrimSpace(userAgent)}
	if g.Name == "" {
		// the host for now: the update below renames it when the server sends a title
		g.Name, g.AutoName = hostName(url), true
	}
	g, err := a.store.AddGroup(g)
	if err != nil {
		return "", err
	}
	a.store.SetCurrentGroup(g.ID)
	a.emitState()
	return a.UpdateSubscription(g.ID)
}

// hostName is the name of a subscription nothing names: its host, or the
// placeholder when the address has none to show.
func hostName(url string) string {
	if h := store.HostName(url); h != "" {
		return h
	}
	return i18n.T("新订阅")
}

// SubscriptionAdd is what AddSubscriptionAuto did.
type SubscriptionAdd struct {
	Message string `json:"message,omitempty"`
}

// AddSubscriptionAuto adds a subscription found in the clipboard, a dropped
// file or the import button. Its name is the one given (typed, or the link's
// own), else the one its server sends, else the host of its address: nobody
// is asked. Without a name it is downloaded first, so that an address that
// does not answer adds nothing.
func (a *App) AddSubscriptionAuto(url, name string) (SubscriptionAdd, error) {
	return a.AddSubscriptionUA(url, name, "")
}

// AddSubscriptionUA is AddSubscriptionAuto for a subscription that is to be
// downloaded with a User-Agent of its own from the start (3.1: some servers
// only answer the client they expect); "" is the one of the settings.
func (a *App) AddSubscriptionUA(url, name, userAgent string) (SubscriptionAdd, error) {
	url, userAgent = strings.TrimSpace(url), strings.TrimSpace(userAgent)
	if strings.TrimSpace(name) != "" {
		msg, err := a.addSubscription(name, url, userAgent)
		return SubscriptionAdd{Message: msg}, err
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return SubscriptionAdd{}, errors.New(i18n.T("订阅地址必须以 http:// 或 https:// 开头"))
	}
	a.log(i18n.T("正在读取订阅: ") + sub.MaskURL(url))
	res, err := a.fetchSubscription(url, userAgent)
	if err != nil {
		a.log(err.Error())
		return SubscriptionAdd{}, err
	}
	g, err := a.store.AddGroup(store.Group{Name: hostName(url), AutoName: true, URL: url, UserAgent: userAgent})
	if err != nil {
		return SubscriptionAdd{}, err
	}
	a.store.SetCurrentGroup(g.ID)
	a.emitState()
	msg, err := a.addedSubscription(g, res)
	return SubscriptionAdd{Message: msg}, err
}

// addedSubscription fills a new subscription group with what was downloaded
// already; a failure leaves the group, which can then be updated again.
func (a *App) addedSubscription(g store.Group, res *sub.Result) (string, error) {
	a.log(i18n.T("正在更新订阅: ") + g.Name)
	return a.applySubscription(g.ID, res, nil)
}

// ClassifyText tells what pasted or dropped text holds (see link.Classify).
func (a *App) ClassifyText(text string) link.Classified { return link.Classify(text) }

func (a *App) EditGroup(g store.Group) error {
	old, ok := a.store.Group(g.ID)
	if !ok {
		return errors.New(i18n.T("分组不存在"))
	}
	wasSub := old.URL != ""
	if name := strings.TrimSpace(g.Name); name != old.Name {
		// a name of the user's own: updates leave it alone from now on
		old.Name, old.AutoName = name, false
	}
	// the links: the first is the subscription's address, the others follow
	// (a group that is none has none, and stays one)
	if wasSub || g.URL != "" {
		if err := old.SetLinks(append([]string{g.URL}, g.MoreURLs...)); err != nil {
			return err
		}
	}
	old.KeepWorking = g.KeepWorking && old.URL != ""
	old.UserAgent = strings.TrimSpace(g.UserAgent)
	// the front and landing nodes of its nodes (前置代理, 落地代理): a node
	// that is there and is no chain proxy, and not the same one twice
	through := func(id int64) int64 {
		if p, ok := a.store.Profile(id); !ok || p.IsChain() || p.Info {
			return 0
		}
		return id
	}
	was := [2]int64{old.Front, old.Landing}
	old.Front, old.Landing = through(g.Front), through(g.Landing)
	if old.Landing == old.Front {
		old.Landing = 0
	}
	err := a.store.UpdateGroup(old) // its DNS is set in Settings → DNS (SetGroupDNS)
	a.emitState()
	if err == nil && was != [2]int64{old.Front, old.Landing} {
		a.emitProfiles(old.ID)
		err = a.restartIfRunning()
	}
	return err
}

func (a *App) DeleteGroup(id int64) error {
	g, had := a.store.Group(id)
	err := a.store.DeleteGroup(id)
	// What it brought goes with it: its rules leave the routing and its
	// scheme goes, and so do the policy groups and DNS overrides its Clash
	// config made (3.1: they stayed behind, the groups without a node and
	// the overrides still in use).
	if err == nil && had {
		for _, p := range a.store.Policies() {
			if p.From == id {
				a.DeletePolicy(p.ID)
			}
		}
		if kept := a.dropSubScheme(g); kept != "" {
			a.notice(kept, "info")
		}
		a.reconnectIfUsed()
	}
	a.emitState()
	return err
}

// UpdateSubscription downloads a subscription again. The nodes keep the
// order they have (sorted, dragged or the subscription's own); new nodes
// are added at the end in the order of the subscription, and nodes it no
// longer has are removed.
func (a *App) UpdateSubscription(groupID int64) (string, error) {
	g, ok := a.store.Group(groupID)
	if !ok {
		return "", errors.New(i18n.T("分组不存在"))
	}
	if g.URL == "" {
		return "", errors.New(i18n.T("这个分组不是订阅"))
	}
	return a.finishUpdate(groupID, a.downloadSubscription(g))
}

// subDownload is a subscription as downloaded, before it is applied.
type subDownload struct {
	res *sub.Result
	how []sub.LinkResult
	err error
}

// downloadSubscription reads every link of a subscription into the one list;
// a link that cannot be read keeps the nodes it had.
func (a *App) downloadSubscription(g store.Group) subDownload {
	a.log(i18n.T("正在更新订阅: ") + g.Name)
	var d subDownload
	d.res, d.how, d.err = sub.FetchLinks(g.Links(), func(u string) (*sub.Result, error) { return a.fetchSubscription(u, g.UserAgent) })
	return d
}

// finishUpdate applies a downloaded subscription, or notes why it failed.
func (a *App) finishUpdate(groupID int64, d subDownload) (string, error) {
	err := d.err
	if err == nil {
		var msg string
		if msg, err = a.applySubscription(groupID, d.res, d.how); err == nil {
			return msg, nil
		}
	}
	// why it failed stays with the subscription until an update gets through
	a.log(err.Error())
	a.store.SetUpdateError(groupID, errtext.Short(err.Error()))
	a.emitState()
	return "", err
}

// subUpdateWorkers is how many subscriptions are downloaded at a time when
// several are updated (3.1; one after another before, where one that did
// not answer held up all the others for its whole timeout).
const subUpdateWorkers = 8

// updateSubscriptions updates the given subscriptions: downloaded several
// at a time, applied one after another in their order, and the core, when
// their rules changed the routing, restarted once at the end. It gives the
// error of each (nil: updated), in the order of groups.
func (a *App) updateSubscriptions(groups []store.Group) []error {
	got := make([]subDownload, len(groups))
	sem := make(chan struct{}, subUpdateWorkers)
	var wg sync.WaitGroup
	for i, g := range groups {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			got[i] = a.downloadSubscription(g)
		}()
	}
	wg.Wait()
	a.mu.Lock()
	if a.holdRestart == 0 {
		// (only the first of several batches at once: a later one must not
		// forget the restart an earlier one is still waiting with)
		a.heldRestart, a.heldUsed = false, false
	}
	a.holdRestart++
	a.mu.Unlock()
	errs := make([]error, len(groups))
	for i, g := range groups {
		_, errs[i] = a.finishUpdate(g.ID, got[i])
	}
	a.mu.Lock()
	a.holdRestart--
	restart := a.heldRestart && a.holdRestart == 0
	a.mu.Unlock()
	if restart {
		if err := a.restartIfRunning(); err != nil {
			a.log(err.Error())
		}
	}
	return errs
}

// subNodeWait is how long a download through the node may take while a
// direct one is still to be tried after it: not the half minute of a download
// that has no second way.
const subNodeWait = 15 * time.Second

// fetchSubscription downloads a subscription with the group's User-Agent,
// or the one of the settings when the group has none (a request without a
// User-Agent is refused by some sites, and others choose the format by it).
// While connected it goes through the node (a subscription site may be
// blocked here), and directly when that fails; Settings.SubFetch can make
// it always direct or always through the node.
//
// Through the node means the node itself since 3.0.6 (nodeProxy), whatever
// the routing rules say about the site: sent to the ordinary proxy port, the
// download of a site that counts as mainland (its name, or the address a CDN
// gives it) left directly in rule mode, which from many networks is the slow
// way or no way at all.
func (a *App) fetchSubscription(url, userAgent string) (*sub.Result, error) {
	s := a.store.Settings()
	userAgent = subUserAgent(userAgent, s)
	mode := s.SubFetch
	if mode == "" && s.SubUpdateByProxy {
		mode = "proxy"
	}
	if mode == "direct" || !a.isRunning() {
		return sub.Fetch(a.ctx, url, userAgent, a.directProxy())
	}
	via := a.nodeProxy()
	if via == "" {
		via = "http://" + proxyAddr(s) // (a core started without the exit check's inbound)
	}
	ctx := a.ctx
	if mode == "" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(a.ctx, subNodeWait)
		defer cancel()
	}
	res, err := sub.Fetch(ctx, url, userAgent, via)
	if err != nil && mode == "" {
		a.log(i18n.T("经代理获取订阅失败，改为直连: ") + err.Error())
		return sub.Fetch(a.ctx, url, userAgent, a.directProxy())
	}
	return res, err
}

// nodeProxy is the way a request of NextBox itself goes straight to the node
// (or policy group) in use, past the routing rules: the first account of the
// exit check's inbound (config.TagProbe). "" when no core runs or it has no
// such inbound.
func (a *App) nodeProxy() string {
	a.mu.Lock()
	running, probe := a.proc != nil, a.probe
	a.mu.Unlock()
	if !running || probe == nil || probe.Port == 0 {
		return ""
	}
	u := url.URL{Scheme: "http", User: url.UserPassword(probe.User, probe.Password), Host: "127.0.0.1:" + strconv.Itoa(probe.Port)}
	return u.String()
}

// subUserAgent is the User-Agent a subscription is downloaded with: its own,
// else the one of the settings, else the default.
func subUserAgent(own string, s store.Settings) string {
	if own = strings.TrimSpace(own); own != "" {
		return own
	}
	if ua := strings.TrimSpace(s.SubUserAgent); ua != "" {
		return ua
	}
	return store.DefaultSubUserAgent
}

// directProxy is the way a request of NextBox itself leaves directly. Without
// the TUN that is "" (no proxy: the request is not touched). With the TUN up
// every request of this computer is taken by it and sent where the rules say,
// so a direct one goes through the running core's direct account instead
// (config.ProbeDirectUser).
func (a *App) directProxy() string {
	a.mu.Lock()
	running, tun, probe := a.proc != nil, a.tunActive, a.probe
	a.mu.Unlock()
	if !running || !tun || probe == nil {
		return ""
	}
	u := url.URL{Scheme: "http", User: url.UserPassword(config.ProbeDirectUser, probe.Password), Host: "127.0.0.1:" + strconv.Itoa(probe.Port)}
	return u.String()
}

// applySubscription puts a downloaded subscription into its group. how is
// how each of its links went (nil: it has one, and that one was read).
func (a *App) applySubscription(groupID int64, res *sub.Result, how []sub.LinkResult) (string, error) {
	profiles := make([]store.Profile, 0, len(res.Nodes))
	for i, n := range res.Nodes {
		p := store.Profile{Name: n.Name, Type: n.Type(), Outbound: n.Outbound}
		if i < len(res.Links) {
			p.Link = res.Links[i]
		}
		profiles = append(profiles, p)
	}
	// failed: the links that could not be read; partial: the ones read only
	// in part (a proxy-provider of theirs did not download). The nodes either
	// kind had stay, since the update cannot tell which of them are gone.
	failed, partial := map[int]bool{}, map[int]bool{}
	var states []store.LinkState
	for i, h := range how {
		st := store.LinkState{Nodes: h.Nodes, Usage: h.Usage, Partial: h.Partial}
		if h.Err != nil {
			failed[i] = true
			st.Error = errtext.Short(h.Err.Error())
			a.log(fmt.Sprintf(i18n.T("第 %d 条链接读取失败: "), i+1) + h.Err.Error())
		}
		if h.Partial != nil {
			partial[i] = true
		}
		states = append(states, st)
	}
	if len(how) < 2 {
		states = nil
	}
	// (a subscription that was downloaded before it was added comes without how)
	if how == nil && res.Partial != nil {
		partial[0] = true
	}
	// copies within the subscription are left out, unless the user keeps them
	var gone *store.Deduped
	if !a.store.Settings().KeepDuplicates {
		profiles, gone = store.Dedupe(profiles)
	}
	// the nodes there were, to count what came and what went: a node is the
	// same one when the update kept it (its ID), also under another name or
	// with another server (3.0.7; counted by the way to connect before, a
	// renamed node the update took for the old one read as one new and one
	// removed)
	before := map[int64]bool{}
	for _, p := range a.store.Profiles(groupID) {
		before[p.ID] = true
	}
	hadNodes := len(before) > 0
	if err := a.store.ReplaceGroupProfilesPartly(groupID, profiles, true, failed, partial); err != nil {
		return "", err
	}
	// what went: not the nodes the update left in place though it did not
	// bring them (favourites, nodes that still work, those of a link that
	// could not be read): they are still there
	now := a.store.Profiles(groupID)
	added, removed := 0, len(before)
	for _, p := range now {
		if before[p.ID] {
			removed--
		} else {
			added++
		}
	}
	go a.locateServers(idsOf(now), false)
	g, _ := a.store.Group(groupID)
	g.UpdatedAt = time.Now().Unix()
	// a name nobody typed follows what the server calls the subscription
	if was := g.Name; g.FollowTitle(res.Title) {
		a.log(fmt.Sprintf(i18n.T("订阅“%s”改名为“%s”（服务器给的名称）"), was, g.Name))
	}
	if res.Usage != nil {
		g.Usage, g.UsageAt = res.Usage, g.UpdatedAt
	}
	// the DNS the subscription names, offered in Settings → DNS
	g.SuggestedDNS = nil
	if res.Clash != nil {
		g.SuggestedDNS = res.Clash.SubDNS
	}
	// the addresses its hosts give its own nodes, always used for them
	g.NodeHosts = res.NodeHosts()
	// what this update left out, kept with the subscription (shown on its row)
	g.Skipped = store.SummariseSkipped(res.Skipped)
	g.LinkState = states
	// (some of its links read, others not: the row says so until all are)
	g.UpdateError = ""
	if len(failed) > 0 {
		g.UpdateError = fmt.Sprintf(i18n.T("%d 条链接读取失败"), len(failed))
	}
	// read only in part: the row says so until an update reads all of it
	g.Partial = res.Partial
	a.store.UpdateGroup(g)
	msg := fmt.Sprintf(i18n.T("“%s”更新完成：%d 个节点"), g.Name, len(now))
	if len(failed) > 0 {
		msg += "，" + g.UpdateError
	}
	if p := g.Partial; p != nil {
		msg += "，" + fmt.Sprintf(i18n.T("只读到一部分：%d 个来源里有 %d 个没下载到，它原来的节点先留着"), p.Sources, p.Failed)
	}
	if hadNodes && added+removed > 0 {
		msg += fmt.Sprintf(i18n.T("，新增 %d · 移除 %d"), added, removed)
	}
	msg += a.dedupeNote(g, gone)
	msg += a.skipNote(res.Skipped)
	if res.Clash != nil {
		a.setClashExtras(groupID, res.Clash)
		if g.Clash != nil {
			if sum, err := a.applyClash(g, res.Clash, *g.Clash, false); err != nil {
				a.log(err.Error())
			} else {
				msg += "；" + sum.String()
			}
		}
	}
	a.log(msg)
	a.emitState()
	a.emitProfiles(groupID)
	// the update may have moved a node the running core works with to
	// another server, or taken it away
	a.reconnectIfUsed()
	return msg, nil
}

func (a *App) UpdateAllSubscriptions() (string, error) {
	var ok int
	var failed []string
	var groups []store.Group
	for _, g := range a.store.Groups() {
		if g.URL != "" {
			groups = append(groups, g)
		}
	}
	for i, err := range a.updateSubscriptions(groups) {
		if err != nil {
			failed = append(failed, groups[i].Name)
		} else {
			ok++
		}
	}
	// which one failed is said by name; why is on its row
	switch {
	case ok+len(failed) == 0:
		return "", errors.New(i18n.T("还没有添加订阅"))
	case len(failed) == 0:
		return fmt.Sprintf(i18n.T("%d 个订阅已更新"), ok), nil
	case len(failed) == 1:
		return fmt.Sprintf(i18n.T("%d 个已更新，「%s」失败"), ok, failed[0]), nil
	}
	return fmt.Sprintf(i18n.T("%d 个已更新，「%s」等 %d 个失败"), ok, failed[0], len(failed)), nil
}

// ---------------------------------------------------------------- profiles

func (a *App) GetProfiles(groupID int64) []ProfileView {
	return a.views(a.store.Profiles(groupID))
}

// SetFavorite gives the nodes their star or takes it away (3.0.6).
func (a *App) SetFavorite(ids []int64, on bool) error {
	if err := a.store.SetFavorite(ids, on); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, p := range a.store.ProfilesByIDs(ids) {
		if !seen[p.GroupID] {
			seen[p.GroupID] = true
			a.emitProfiles(p.GroupID)
		}
	}
	return nil
}

// GetFavorites are the nodes with a star, of every group.
func (a *App) GetFavorites() []ProfileView {
	return a.views(a.store.Favorites())
}

// SubscriptionLinkToday is the address a link is read from today: the link
// with its dates filled in (sub.ExpandDates), "" for a link without any.
func (a *App) SubscriptionLinkToday(link string) string {
	link = strings.TrimSpace(link)
	if today := sub.ExpandDates(link, time.Now()); today != link {
		return today
	}
	return ""
}

func (a *App) GetProfile(id int64) (ProfileView, error) {
	p, ok := a.store.Profile(id)
	if !ok {
		return ProfileView{}, errors.New(i18n.T("节点不存在"))
	}
	return a.view(p), nil
}

// ImportText imports share links / subscription content into a group.
func (a *App) ImportText(text string, groupID int64) (string, error) {
	return a.importText(text, groupID, "")
}

// importText is ImportText for text that may have come from a file: a node
// that has no name of its own (an OpenVPN profile) is called by the file's.
func (a *App) importText(text string, groupID int64, fileName string) (string, error) {
	nodes, skipped, err := link.ParseContent(text)
	if err != nil {
		a.skipNote(skipped)
		return "", err
	}
	// (a profile is one node, with no name of its own but its file's)
	if fileName != "" && len(nodes) == 1 && (nodes[0].Type() == "openvpn-client" || link.LooksLikeWGConf(text)) {
		nodes[0].Name = fileName
	}
	list := make([]store.Profile, 0, len(nodes))
	for _, n := range nodes {
		list = append(list, store.Profile{Name: n.Name, Type: n.Type(), Outbound: n.Outbound})
	}
	added, err := a.store.AddProfiles(groupID, list)
	if err != nil {
		return "", err
	}
	a.emitProfiles(groupID)
	go a.locateServers(idsOf(added), false)
	msg := fmt.Sprintf(i18n.T("已导入 %d 个节点"), len(list))
	msg += a.skipNote(skipped)
	msg += link.OVPNNote(text)
	return msg, nil
}

func (a *App) SaveProfile(p store.Profile) (store.Profile, error) {
	typ, _ := p.Outbound["type"].(string)
	if typ == "" {
		return p, errors.New(i18n.T("出站配置缺少 type 字段"))
	}
	p.Chain = nil // chain proxies are saved by SaveChain
	delete(p.Outbound, "tag")
	// (AmneziaWG settings the core refuses would keep the whole core from starting)
	if err := link.CheckWireGuard(p.Outbound); err != nil {
		return p, err
	}
	p.Type = typ
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		p.Name = typ
	}
	if p.ID != 0 {
		if old, ok := a.store.Profile(p.ID); ok {
			p.Upload, p.Download = old.Upload, old.Download
			if sameJSON(old.Outbound, p.Outbound) {
				p.CopyResults(old)
				p.Country, p.CountryIP, p.CountrySource, p.CountryAt = old.Country, old.CountryIP, old.CountrySource, old.CountryAt
			} else {
				// It connects another way now: what was measured, and where it
				// was found to be, belongs to the server it had. (3.1.1; the
				// results stayed before, so a node repaired after a failed test
				// still read as failed, and 清理失效节点 would have deleted it.)
				p.DropResults()
			}
		}
	}
	saved, err := a.store.SaveProfile(p)
	if err != nil {
		return saved, err
	}
	a.emitProfiles(saved.GroupID)
	go a.locateServers([]int64{saved.ID}, false)
	a.reconnectIfUsed()
	return saved, nil
}

func (a *App) DeleteProfiles(ids []int64) error {
	groups := map[int64]bool{}
	for _, p := range a.store.ProfilesByIDs(ids) {
		groups[p.GroupID] = true
	}
	err := a.store.DeleteProfiles(ids)
	for g := range groups {
		a.emitProfiles(g)
	}
	a.emitState()
	if err == nil {
		a.reconnectIfUsed()
	}
	return err
}

// dedupeNote keeps what an update or an import left out as duplicates (nil:
// nothing), tells the interface, which can then show which nodes went
// ("deduped", store.Deduped), and returns the suffix for the result message.
func (a *App) dedupeNote(g store.Group, gone *store.Deduped) string {
	a.mu.Lock()
	if a.deduped == nil {
		a.deduped = map[int64]*store.Deduped{}
	}
	// what an earlier update of the group left out is no longer true
	delete(a.deduped, g.ID)
	if last := a.deduped[0]; last != nil && last.GroupID == g.ID {
		delete(a.deduped, 0)
	}
	if gone != nil {
		gone.Group, gone.GroupID = g.Name, g.ID
		a.deduped[g.ID], a.deduped[0] = gone, gone
	}
	a.mu.Unlock()
	if gone == nil {
		return ""
	}
	a.emit("deduped", gone)
	return fmt.Sprintf(i18n.T("（去掉了 %d 个重复节点）"), gone.Count)
}

// GetDeduped returns the duplicate nodes the last update of a group left out
// (0: the last update or import of any group that left some out), each with
// the node it is a copy of. Count is 0 when there are none: the update left
// nothing out, duplicates are kept (Settings.KeepDuplicates), or the group
// has not been updated since NextBox started.
func (a *App) GetDeduped(groupID int64) store.Deduped {
	a.mu.Lock()
	defer a.mu.Unlock()
	if d := a.deduped[groupID]; d != nil {
		return *d
	}
	return store.Deduped{GroupID: groupID, Items: []store.DedupedItem{}}
}

// FindDuplicates lists the nodes of all groups that connect the same way as
// another one (see store.FindDuplicates), for the confirmation.
func (a *App) FindDuplicates() []store.DupSet {
	return a.store.FindDuplicates(a.runningNode())
}

// DeleteDuplicates removes them and returns how many went.
func (a *App) DeleteDuplicates() (int, error) {
	a.settingsMu.Lock() // (it points rules at the copies that stay: a change of the settings)
	n, err := a.store.DeleteDuplicates(a.runningNode())
	a.settingsMu.Unlock()
	if n > 0 {
		for _, g := range a.store.Groups() {
			a.emitProfiles(g.ID)
		}
		a.emitState()
		// (a copy that went may have been a node the running core works with)
		a.reconnectIfUsed()
	}
	return n, err
}

// runningNode is the node the core runs, 0 when it is stopped.
func (a *App) runningNode() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.proc == nil {
		return 0
	}
	return a.runningID
}

// SortGroup sorts a group's nodes and remembers it (store.SortGroup): by a
// store.SortBy* key, dir "asc", "desc" or "" (the normal order).
func (a *App) SortGroup(groupID int64, by, dir string) error {
	err := a.store.SortGroup(groupID, by, dir)
	a.emitState() // the group may now have a manual order
	a.emitProfiles(groupID)
	return err
}

// ReorderProfiles saves the order the nodes of a group were dragged into.
func (a *App) ReorderProfiles(groupID int64, ids []int64) error {
	err := a.store.ReorderProfiles(groupID, ids)
	a.emitState()
	a.emitProfiles(groupID)
	return err
}

// ExportLinks returns the share links of the given nodes, one per line. A
// node that has no share link fails a single export; among several it is
// left out (the caller counts the lines), so the others are still copied.
func (a *App) ExportLinks(ids []int64) (string, error) {
	var lines []string
	var firstErr error
	for _, p := range a.store.ProfilesByIDs(ids) {
		if p.IsChain() {
			continue // there is no share-link format for chain proxies
		}
		l, err := link.Export(p.Name, p.Outbound)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", p.Name, err)
			}
			continue
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 && firstErr != nil {
		return "", firstErr
	}
	return strings.Join(lines, "\n"), nil
}

// ExportOVPNTo writes an OpenVPN node as a profile (.ovpn) that other OpenVPN
// clients read, to path, which the interface asked the user for. It returns
// the path written.
func (a *App) ExportOVPNTo(id int64, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New(i18n.T("请选择保存位置"))
	}
	list := a.store.ProfilesByIDs([]int64{id})
	if len(list) == 0 {
		return "", errors.New(i18n.T("节点不存在"))
	}
	text, _, err := link.ExportOVPN(list[0].Outbound)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(path), ".ovpn") {
		path += ".ovpn"
	}
	// the file holds the account's keys: for this user only
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// ---------------------------------------------------------------- latency

// groupsOf lists the groups of nodes, each once.
func groupsOf(nodes []store.Profile) []int64 {
	var out []int64
	for _, n := range nodes {
		if !slices.Contains(out, n.GroupID) {
			out = append(out, n.GroupID)
		}
	}
	return out
}

// TestBegin announces a latency test, so the UI can show its progress.
type TestBegin struct {
	IDs  []int64 `json:"ids"`
	Mode string  `json:"mode,omitempty"`
	// Names of the nodes, and the group they are in ("" when several): the
	// progress bar shows them whatever group the page shows
	Names map[int64]string `json:"names"`
	Group string           `json:"group"`
}

// testBegin describes a test of nodes for its progress bar.
func (a *App) testBegin(nodes []store.Profile, mode string) TestBegin {
	b := TestBegin{Mode: mode, Names: map[int64]string{}}
	groups := map[int64]bool{}
	for _, n := range nodes {
		b.IDs = append(b.IDs, n.ID)
		b.Names[n.ID] = n.Name
		groups[n.GroupID] = true
	}
	if len(groups) == 1 {
		for id := range groups {
			if g, ok := a.store.Group(id); ok {
				b.Group = g.Name
			}
		}
	}
	return b
}

// TestLatency tests nodes in the background. It emits "latency-begin", then
// "latency-start" (node id) when a node's measurement begins and "latency"
// with its result, and finally "latency-done". mode is store.TestURL or
// store.TestTCP. When sortBy is not empty, the groups of the tested nodes
// are sorted afterwards (SortGroup), unless the test was stopped.
// testable leaves the nodes out that a test core must not connect with while
// the core is running (store.OneSession). When nothing is left for that
// reason, it says so.
func (a *App) testable(nodes []store.Profile) ([]store.Profile, error) {
	if !a.isRunning() {
		return nodes, nil
	}
	out := store.WithoutOneSession(nodes)
	if len(out) == 0 && len(nodes) > 0 {
		return nil, errors.New(i18n.T("连接着的时候不能单独测试 OpenVPN 节点，断开后再测"))
	}
	return out, nil
}

func (a *App) TestLatency(ids []int64, mode string, sortBy string) error {
	nodes, err := a.testable(store.WithoutInfo(a.store.ProfilesByIDs(ids)))
	if err != nil {
		return err
	}
	if len(nodes) == 0 {
		return errors.New(i18n.T("没有要测试的节点"))
	}
	a.mu.Lock()
	if a.testCancel != nil {
		a.mu.Unlock()
		return errors.New(i18n.T("正在测试，请稍候"))
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.testCancel = cancel
	a.mu.Unlock()
	a.emit("latency-begin", a.testBegin(nodes, mode))
	a.emitState()

	s := a.store.Settings()
	groups := groupsOf(nodes) // before nodes is narrowed down below
	go func() {
		defer func() {
			finished := ctx.Err() == nil
			cancel()
			a.mu.Lock()
			a.testCancel = nil
			a.mu.Unlock()
			if sortBy != "" && finished {
				for _, gid := range groups {
					a.store.SortAfterTest(gid, sortBy)
					a.emitProfiles(gid)
				}
			}
			a.store.Flush()
			a.emit("latency-done")
			a.emitState()
		}()
		progress := core.Progress{
			Start: func(id int64) { a.emit("latency-start", id) },
			Result: func(r core.LatencyResult) {
				now := time.Now().Unix()
				if !r.Skipped {
					a.store.SetLatency(r.ID, r.Latency, r.Error, now, r.Kind)
				}
				if r.Exit != nil {
					a.store.SetCountry(r.ID, r.Exit.Country, r.Exit.IP, store.CountryExit, now)
					// (what the 出口 IP column shows, unless one kind of address is asked for there)
					if a.store.Settings().ExitFamily == "" {
						a.store.SetExit(r.ID, r.Exit.IP, r.Exit.Country, "", "", now)
					}
				}
				a.emit("latency", r)
			},
			Member:   a.store.Profile,
			Locate:   a.wantsExitLookup,
			GroupDNS: a.store.GroupDNS(),
		}
		go a.locateServers(idsOf(nodes), false)
		base := progress // the wrappers below must not call themselves
		withKind := func(kind string) core.Progress {
			p := base
			p.Result = func(r core.LatencyResult) {
				r.Kind = kind
				base.Result(r)
			}
			return p
		}
		// With the TUN up a TCP handshake from this program is answered by the
		// TUN itself, at once, whatever the node: every node would read 1 ms (or,
		// with fake addresses and nothing behind them, time out). The nodes are
		// then measured by a request through each of them, like the ones a
		// handshake cannot measure.
		if mode == "tcp" && s.TunEnabled && a.isRunning() {
			mode = "url"
			a.log(i18n.T("TUN 已开启：TCP 握手会被 TUN 接管，本次改用 URL 测试"))
		}
		if mode == "tcp" {
			// nodes a TCP handshake cannot measure get a URL test instead
			var tcp, url []store.Profile
			groupDNS := a.store.GroupDNS()
			for _, n := range nodes {
				if core.URLOnly(n) || ownNodeDNS(n, s, groupDNS) {
					url = append(url, n)
				} else {
					tcp = append(tcp, n)
				}
			}
			core.TCPPing(ctx, s, tcp, withKind("tcp"))
			nodes = url
			if len(nodes) == 0 {
				return
			}
		}
		progress = withKind("url")
		// a chain proxy with a missing member would fail the whole batch
		usable := nodes[:0:0]
		for _, n := range nodes {
			if err := a.chainError(n); err != nil {
				progress.Start(n.ID)
				progress.Result(core.LatencyResult{ID: n.ID, Latency: -1, Error: err.Error()})
				continue
			}
			usable = append(usable, n)
		}
		core.TestURL(ctx, a.corePath(), a.cacheDir(), s, usable, progress)
		a.clearCache()
	}()
	return nil
}

// testGroup tests a whole group the way the settings say, from outside the
// window (hotkey, tray menu). Its order afterwards follows
// Settings.SortAfterTest; while that was never chosen (the window asks on
// the first test) the order stays as it is.
func (a *App) testGroup(groupID int64) error {
	s := a.store.Settings()
	var ids []int64
	for _, p := range a.store.Profiles(groupID) {
		ids = append(ids, p.ID)
	}
	by := s.SortAfterTest
	if by == store.SortNone || len(ids) < 2 {
		by = ""
	}
	return a.TestLatency(ids, s.TestMode, by)
}

func (a *App) StopTest() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.testCancel != nil {
		a.testCancel()
	}
}

// TestSpeed downloads through the given nodes one after another (see
// core.TestSpeed). Events: "speed-begin" (the IDs), "speed-start" (an ID),
// "speed-tick" and "speed" (core.SpeedResult), "speed-done". The results
// are saved on the nodes (store.Profile.Speed) until tested again or cleared
// (ClearResults). StopTest stops it.
func (a *App) TestSpeed(ids []int64) error {
	nodes, err := a.testable(store.WithoutInfo(a.store.ProfilesByIDs(ids)))
	if err != nil {
		return err
	}
	if len(nodes) == 0 {
		return errors.New(i18n.T("没有要测试的节点"))
	}
	a.mu.Lock()
	if a.testCancel != nil {
		a.mu.Unlock()
		return errors.New(i18n.T("正在测试，请稍候"))
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.testCancel = cancel
	a.speedTest = true
	a.mu.Unlock()
	a.emit("speed-begin", a.testBegin(nodes, ""))
	a.emitState()
	s := a.store.Settings()
	go func() {
		defer func() {
			cancel()
			a.mu.Lock()
			a.testCancel = nil
			a.speedTest = false
			a.mu.Unlock()
			// a group sorted by speed stays sorted by the new results (one node
			// tested alone is not moved)
			if len(nodes) > 1 {
				for _, gid := range groupsOf(nodes) {
					if g, ok := a.store.Group(gid); ok && g.SortDir != "" && g.SortBy == store.SortBySpeed {
						a.store.SortGroup(gid, g.SortBy, g.SortDir)
						a.emitProfiles(gid)
					}
				}
			}
			a.emit("speed-done")
			a.emitState()
		}()
		usable := nodes[:0:0]
		for _, n := range nodes {
			if err := a.chainError(n); err != nil {
				a.setSpeed(core.SpeedResult{ID: n.ID, Error: err.Error()})
				continue
			}
			usable = append(usable, n)
		}
		core.TestSpeed(ctx, a.corePath(), a.cacheDir(), s, usable, core.SpeedProgress{
			Start:    func(id int64) { a.emit("speed-start", id) },
			Tick:     func(r core.SpeedResult) { a.emit("speed-tick", r) },
			Result:   a.setSpeed,
			Member:   a.store.Profile,
			GroupDNS: a.store.GroupDNS(),
		})
		a.clearCache()
		if err := a.store.Flush(); err != nil {
			log.Println("save speed results:", err)
		}
	}()
	return nil
}

// LookupExits asks through the given nodes where their traffic leaves (see
// core.LookupExits; Settings.ExitFamily says which kind of address). Events:
// "exitlookup-begin" (TestBegin), "exitlookup-start" (an ID), "exitlookup" (core.ExitResult),
// "exitlookup-done". The results are saved on the nodes (store.Profile.ExitIP)
// until looked up again or cleared with the latency. StopTest stops it.
func (a *App) LookupExits(ids []int64) error {
	nodes, err := a.testable(store.WithoutInfo(a.store.ProfilesByIDs(ids)))
	if err != nil {
		return err
	}
	if len(nodes) == 0 {
		return errors.New(i18n.T("没有要测试的节点"))
	}
	a.mu.Lock()
	if a.testCancel != nil {
		a.mu.Unlock()
		return errors.New(i18n.T("正在测试，请稍候"))
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.testCancel = cancel
	a.mu.Unlock()
	a.emit("exitlookup-begin", a.testBegin(nodes, ""))
	a.emitState()
	s := a.store.Settings()
	go func() {
		defer func() {
			cancel()
			a.mu.Lock()
			a.testCancel = nil
			a.mu.Unlock()
			a.emit("exitlookup-done")
			a.emitState()
		}()
		setExit := func(r core.ExitResult) {
			r.At = time.Now().Unix()
			a.store.SetExit(r.ID, r.IP, r.Country, r.Error, s.ExitFamily, r.At)
			// the country of the list follows, where it comes from the exit
			// and the lookup was not limited to one kind of address
			if r.Error == "" && s.ExitFamily == "" && s.CountrySource == store.CountryExit {
				a.store.SetCountry(r.ID, r.Country, r.IP, store.CountryExit, r.At)
			}
			a.emit("exitlookup", r)
		}
		usable := nodes[:0:0]
		for _, n := range nodes {
			if err := a.chainError(n); err != nil {
				setExit(core.ExitResult{ID: n.ID, Error: err.Error()})
				continue
			}
			usable = append(usable, n)
		}
		core.LookupExits(ctx, a.corePath(), a.cacheDir(), s, usable, s.ExitFamily, core.ExitProgress{
			Start:    func(id int64) { a.emit("exitlookup-start", id) },
			Result:   setExit,
			Member:   a.store.Profile,
			GroupDNS: a.store.GroupDNS(),
		})
		a.clearCache()
		if err := a.store.Flush(); err != nil {
			log.Println("save exit results:", err)
		}
	}()
	return nil
}

func (a *App) setSpeed(r core.SpeedResult) {
	r.At = time.Now().Unix()
	a.store.SetSpeed(r.ID, r.Speed, r.Error, r.Reason, r.At)
	a.emit("speed", r)
}

// GetSpeeds returns the saved download speed results of all nodes.
func (a *App) GetSpeeds() []core.SpeedResult {
	var out []core.SpeedResult
	for _, p := range a.store.Profiles(0) {
		if p.SpeedAt != 0 {
			out = append(out, core.SpeedResult{ID: p.ID, Speed: p.Speed, Error: p.SpeedError, Reason: p.SpeedReason, At: p.SpeedAt})
		}
	}
	return out
}

// ClearResults forgets the latency and / or download speed results of the
// given nodes (the "清除…结果" items of the test menu) and returns how many
// had one.
func (a *App) ClearResults(ids []int64, latency, speed bool) (int, error) {
	n, err := a.store.ClearResults(ids, latency, speed)
	if err != nil || n == 0 {
		return n, err
	}
	groups := map[int64]bool{}
	for _, p := range a.store.ProfilesByIDs(ids) {
		groups[p.GroupID] = true
	}
	for g := range groups {
		a.emitProfiles(g)
	}
	a.emit("results-cleared", map[string]any{"ids": ids, "latency": latency, "speed": speed})
	return n, nil
}

// NetworkInterfaces lists the adapters a node can be bound to.
func (a *App) NetworkInterfaces() []config.Interface { return config.Interfaces() }

// SetNodesInterface binds nodes to a network adapter ("" = the default
// one); a running core that has one of them loaded restarts.
func (a *App) SetNodesInterface(ids []int64, nic string) error {
	if err := a.store.SetInterface(ids, strings.TrimSpace(nic)); err != nil {
		return err
	}
	a.emitProfiles(a.store.CurrentGroupID())
	a.mu.Lock()
	loaded := false
	for _, id := range ids {
		if _, ok := a.nodeTags[id]; ok {
			loaded = true
		}
	}
	a.mu.Unlock()
	if loaded {
		go a.restartIfRunning()
	}
	return nil
}

// DeadNodes says what deleting the dead nodes of a group would remove: the
// nodes whose last test failed (names, the first few) and how many nodes
// were never tested.
func (a *App) DeadNodes(groupID int64) map[string]any {
	dead, untested := a.store.Dead(groupID)
	names := []string{}
	for i, p := range dead {
		if i == 5 {
			break
		}
		names = append(names, p.Name)
	}
	return map[string]any{"count": len(dead), "names": names, "untested": untested}
}

// DeleteDeadNodes deletes the nodes of a group whose last test failed;
// exclude keeps them out of later updates of the subscription.
func (a *App) DeleteDeadNodes(groupID int64, exclude bool) (int, error) {
	dead, _ := a.store.Dead(groupID)
	if len(dead) == 0 {
		return 0, nil
	}
	if exclude {
		if err := a.store.Exclude(groupID, dead); err != nil {
			return 0, err
		}
	}
	ids := make([]int64, len(dead))
	for i, p := range dead {
		ids[i] = p.ID
	}
	return len(ids), a.DeleteProfiles(ids)
}

// SetHideDead says whether a group's list leaves out the nodes whose last
// test failed (they stay in the group and are tested with it).
func (a *App) SetHideDead(groupID int64, on bool) error {
	err := a.store.SetHideDead(groupID, on)
	a.emitState()
	return err
}

// RestoreExcluded forgets which nodes of a subscription were deleted for
// good (DeleteDeadNodes with exclude): its next update brings them back.
func (a *App) RestoreExcluded(groupID int64) error {
	err := a.store.ClearExcluded(groupID)
	a.emitState()
	return err
}

// ReorderGroups saves the order the groups were dragged into.
func (a *App) ReorderGroups(ids []int64) error {
	err := a.store.ReorderGroups(ids)
	a.emitState()
	return err
}
