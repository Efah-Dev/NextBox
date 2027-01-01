package stall

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

// IssueURL is where a report goes.
const IssueURL = "https://github.com/Efah-Dev/NextBox/issues/new"

// HideHosts hides the sites and addresses the record names: in its log lines
// and in what its checks failed with. (Once only the log lines were gone
// through: the test address and the server's address stayed in the errors.)
func (r *Record) HideHosts() {
	for i, l := range r.Logs {
		r.Logs[i] = MaskHosts(l)
	}
	for i := range r.Checks {
		r.Checks[i].Err = MaskHosts(r.Checks[i].Err)
	}
}

// Report words a record for an issue: the title and the text (Markdown).
// The node's name never goes in; the sites and addresses of the log lines and
// of the checks' errors only when keepHosts is set.
func Report(r *Record, keepHosts bool) (title, body string) {
	if !keepHosts {
		c := *r
		c.Logs, c.Checks = append([]string(nil), r.Logs...), append([]Check(nil), r.Checks...)
		c.HideHosts()
		r = &c
	}
	title = "[" + i18n.T("断流") + "] " + r.Label + " · " + r.Dur
	if r.Info.NodeType != "" {
		title += " · " + r.Info.NodeType
	}
	if r.Info.App != "" {
		title += " · v" + r.Info.App
	}
	var b strings.Builder
	at := func(unix int64, layout string) string { return time.Unix(unix, 0).Format(layout) }
	b.WriteString("### " + i18n.T("断流报告") + "\n")
	when := at(r.Start, "2006-01-02 15:04:05")
	if r.End != 0 {
		when += " – " + at(r.End, "15:04:05")
	}
	fmt.Fprintf(&b, "- %s%s（%s）\n", i18n.T("时间："), when, r.Dur)
	fmt.Fprintf(&b, "- %s%s\n", i18n.T("判断："), r.Label)
	if r.Text != "" {
		fmt.Fprintf(&b, "- %s%s\n", i18n.T("依据："), r.Text)
	}
	var ver []string
	if r.Info.App != "" {
		ver = append(ver, "NextBox "+r.Info.App)
	}
	for _, v := range []string{r.Info.Core, r.Info.OS} {
		if v != "" {
			ver = append(ver, v)
		}
	}
	fmt.Fprintf(&b, "- %s%s\n", i18n.T("版本："), strings.Join(ver, " · "))
	var doing []string
	for _, v := range []string{r.Info.Mode, r.Info.Route} {
		if v != "" {
			doing = append(doing, v)
		}
	}
	if r.Info.NodeType != "" {
		doing = append(doing, i18n.T("节点类型 ")+r.Info.NodeType)
	}
	if r.Info.Network != "" {
		doing = append(doing, r.Info.Network)
	}
	if r.Info.Since != 0 && r.Start > r.Info.Since {
		doing = append(doing, i18n.T("已连接 ")+Duration(int(r.Start-r.Info.Since)))
	}
	fmt.Fprintf(&b, "- %s%s\n", i18n.T("当时："), strings.Join(doing, " · "))
	if r.EndedBy != "" {
		fmt.Fprintf(&b, "- %s%s\n", i18n.T("结束于："), r.EndedBy)
	}

	b.WriteString("\n#### " + i18n.T("对照") + "\n")
	fmt.Fprintf(&b, "| %s | %s |\n| --- | --- |\n", i18n.T("检查"), i18n.T("结果"))
	for _, c := range r.Checks {
		res := c.Result
		if c.Err != "" {
			res += "（" + cell(c.Err) + "）"
		}
		fmt.Fprintf(&b, "| %s | %s |\n", c.Label, res)
	}
	if r.Pending > 0 {
		fmt.Fprintf(&b, "| %s | %s |\n", i18n.T("卡住的连接"), fmt.Sprintf(i18n.T("%d 条一直没有收到数据"), r.Pending))
	}
	notes := i18n.T("无")
	if len(r.Notes) > 0 {
		var parts []string
		for _, n := range r.Notes {
			parts = append(parts, at(n.At, "15:04:05")+" "+n.Text)
		}
		notes = strings.Join(parts, "；")
	}
	fmt.Fprintf(&b, "| %s | %s |\n", i18n.T("期间的变动"), notes)

	marks := make([]byte, 0, len(r.Probes))
	for _, p := range r.Probes {
		marks = append(marks, "x+."[p.S%3])
	}
	if len(marks) > 0 {
		fmt.Fprintf(&b, "\n%s`%s`\n", i18n.T("探测（+ 通，x 不通，. 没探测）："), marks)
	}
	if r.Snapshot {
		b.WriteString("\n" + i18n.T("这条记录带有内核的运行快照，它太长，放不进这里：请在 NextBox 里点「导出诊断包」，把生成的 zip 拖进这个 issue。") + "\n")
	}

	logs := r.Logs
	fmt.Fprintf(&b, "\n#### %s\n<details>\n\n```\n%s\n```\n\n</details>\n", fmt.Sprintf(i18n.T("日志（%d 行，已脱敏）"), len(logs)), strings.Join(logs, "\n"))
	return title, b.String()
}

func cell(s string) string { return strings.ReplaceAll(s, "|", "/") }

// NodeKind names how a node connects, without where: "vless · reality",
// "hysteria2".
func NodeKind(kind string, outbound map[string]any) string {
	if tls, ok := outbound["tls"].(map[string]any); ok {
		if r, ok := tls["reality"].(map[string]any); ok && r["enabled"] != false {
			kind += " · reality"
		}
	}
	if tr, ok := outbound["transport"].(map[string]any); ok {
		if t, _ := tr["type"].(string); t != "" {
			kind += " · " + t
		}
	}
	return kind
}

// NodeUDP reports whether a node of this kind reaches its server over UDP
// only (Info.UDP): Hysteria, TUIC, WireGuard, MASQUE over HTTP/3, and what
// runs on QUIC. (An app that knows of more such kinds adds them.)
func NodeUDP(kind string, outbound map[string]any) bool {
	switch kind {
	case "hysteria", "hysteria2", "tuic", "wireguard":
		return true
	case "masque-client":
		v, _ := outbound["version"].(float64)
		n, _ := outbound["version"].(int)
		return v != 2 && n != 2 // (2: over HTTP/2, which is TCP)
	case "naive":
		quic, _ := outbound["quic"].(bool)
		return quic
	}
	tr, _ := outbound["transport"].(map[string]any)
	return tr != nil && tr["type"] == "quic"
}

var (
	// a site's name: labels with dots between, the last one letters (or the
	// ASCII form of a name in another script)
	hostForm = regexp.MustCompile(`\b(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?\.)+([a-zA-Z]{2,24}|[xX][nN]--[a-zA-Z0-9-]{1,59})\b`)
	// a name in another script, as it is written there (例子.测试)
	nameForm = regexp.MustCompile(`[\p{L}\p{N}][\p{L}\p{N}-]*(?:\.[\p{L}\p{N}][\p{L}\p{N}-]*)*\.(\p{L}{2,24})`)
	ip4Form  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	// a link, up to where it ends
	linkForm = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s"'<>]+`)
	// "?key=value…" wherever it stands, also written %3F: tokens and keys live there
	queryForm = regexp.MustCompile(`(?:\?|%3[Ff])[\w.%~-]+=[^\s"'<>#]*`)
	// endings that are files, not sites
	notHosts = map[string]bool{"exe": true, "dll": true, "json": true, "log": true, "txt": true, "srs": true, "db": true, "yaml": true, "yml": true, "kt": true}
)

// MaskHosts hides the sites and addresses a line names: a.example.com
// becomes ●●●.com, an address (IPv4 or IPv6) ●●●. The loopback address stays.
// Of a link only how and where it goes is left: not the name and password
// before its host, not its path and what follows (a subscription's token is
// in one or the other).
func MaskHosts(line string) string {
	line = linkForm.ReplaceAllStringFunc(line, maskLink)
	line = queryForm.ReplaceAllString(line, "")
	line = maskIP6(line)
	line = maskNames(line)
	return ip4Form.ReplaceAllStringFunc(line, func(ip string) string {
		if strings.HasPrefix(ip, "127.") {
			return ip
		}
		return "●●●"
	})
}

// maskLink keeps a link's scheme, host and port.
func maskLink(link string) string {
	at := strings.Index(link, "://") + 3
	rest := link[at:]
	end := len(rest)
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		end = i
	}
	host := rest[:end]
	// (the last @: a password may hold one)
	if i := strings.LastIndexByte(host, '@'); i >= 0 {
		host = host[i+1:]
	}
	tail := rest[end:]
	// (what ends a sentence is not part of the link)
	cut := strings.TrimRight(tail, ".,;:)")
	if cut == "" || cut == "/" {
		return link[:at] + host + tail
	}
	return link[:at] + host + "/…" + tail[len(cut):]
}

// maskNames hides the names of sites (hostForm). What looks like one and is
// none stays: a file (game.exe), a place in the code (outbound.go:142), a
// name of the code (net.OpError: two parts, the second one capitalised).
func maskNames(line string) string {
	locs := hostForm.FindAllStringIndex(line, -1)
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		h, after := line[loc[0]:loc[1]], line[loc[1]:]
		b.WriteString(line[last:loc[0]])
		last = loc[1]
		labels := strings.Split(h, ".")
		tld := labels[len(labels)-1]
		keep := notHosts[strings.ToLower(tld)]
		if len(labels) == 2 {
			// outbound.go:142
			keep = keep || (tld == "go" && len(after) > 1 && after[0] == ':' && after[1] >= '0' && after[1] <= '9')
			// net.OpError, Client.Timeout
			keep = keep || (tld[0] >= 'A' && tld[0] <= 'Z' && tld != strings.ToUpper(tld))
		}
		if keep {
			b.WriteString(h)
		} else {
			b.WriteString("●●●." + tld)
		}
	}
	b.WriteString(line[last:])
	// (the ones in plain letters are done; and no \b here, it knows those only)
	return nameForm.ReplaceAllStringFunc(b.String(), func(h string) string {
		if strings.IndexFunc(h, func(r rune) bool { return r >= 0x80 && r != '●' }) < 0 {
			return h
		}
		return "●●●" + h[strings.LastIndexByte(h, '.'):]
	})
}

// maskIP6 hides the IPv6 addresses of a line, in whatever way they are
// written: with a port or a colon after them ("2001:db8::1:", and
// "fe80::1:443" is read as one address), beginning with colons (::ffff:c000:221),
// ending in an IPv4 address (64:ff9b::192.0.2.33). What is none stays: a time
// of day (20:41:02), a hardware address. netip decides.
func maskIP6(line string) string {
	if strings.Count(line, ":") < 2 {
		return line
	}
	word := func(c byte) bool {
		return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
	part := func(c byte) bool {
		return c == ':' || c == '.' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
	}
	var b strings.Builder
	for i := 0; i < len(line); {
		// an address does not begin inside a word
		if !part(line[i]) || (i > 0 && word(line[i-1])) {
			b.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < len(line) && part(line[j]) {
			j++
		}
		run := line[i:j]
		// … and does not end inside one: the letters that begin a word go
		if j < len(line) && word(line[j]) {
			run = run[:strings.LastIndexAny(run, ":.")+1]
		}
		n := 0
		if strings.Count(run, ":") >= 2 {
			for cut := len(run); cut > 0 && n == 0; cut = strings.LastIndexAny(run[:cut-1], ":.") + 1 {
				// (a cut behind a colon or a dot, then before it)
				for _, c := range []string{run[:cut], strings.TrimRight(run[:cut], ":.")} {
					addr, err := netip.ParseAddr(c)
					if err != nil || c == "" {
						continue
					}
					n = len(c)
					if addr.Unmap().IsLoopback() || addr.IsUnspecified() {
						b.WriteString(c)
					} else {
						b.WriteString("●●●")
					}
					break
				}
			}
		}
		if n == 0 {
			n = len(run)
			if n == 0 {
				n = 1
			}
			b.WriteString(line[i : i+n])
		}
		i += n
	}
	return b.String()
}
