package stall

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

// IssueURL is where a report goes.
const IssueURL = "https://github.com/Efah-Dev/NextBox/issues/new"

// Report words a record for an issue: the title and the text (Markdown).
// The node's name never goes in; the sites of the log lines only when
// keepHosts is set.
func Report(r *Record, keepHosts bool) (title, body string) {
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
	if !keepHosts {
		logs = make([]string, len(r.Logs))
		for i, l := range r.Logs {
			logs[i] = MaskHosts(l)
		}
	}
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

var (
	hostForm = regexp.MustCompile(`\b(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?\.)+([a-zA-Z]{2,24})\b`)
	ip4Form  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	// endings that are files and code, not sites
	notHosts = map[string]bool{"go": true, "exe": true, "dll": true, "json": true, "log": true, "txt": true, "srs": true, "db": true, "zip": true, "yaml": true, "yml": true, "kt": true, "so": true}
)

// MaskHosts hides the sites and addresses a line names: a.example.com
// becomes ●●●.com, an address ●●●. The loopback address stays.
func MaskHosts(line string) string {
	line = hostForm.ReplaceAllStringFunc(line, func(h string) string {
		tld := h[strings.LastIndexByte(h, '.')+1:]
		// a Go identifier like net.OpError, a file, a package path
		if notHosts[strings.ToLower(tld)] || tld != strings.ToLower(tld) {
			return h
		}
		return "●●●." + tld
	})
	return ip4Form.ReplaceAllStringFunc(line, func(ip string) string {
		if strings.HasPrefix(ip, "127.") {
			return ip
		}
		return "●●●"
	})
}
