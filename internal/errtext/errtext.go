// Package errtext turns a message of failure into words a person can act on:
// what failed, and for the faults everybody meets (no answer in time, a name
// that does not resolve, a server that says 403) why and what to try. The
// message of any other fault is kept as it is.
package errtext

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"nextbox/internal/i18n"
)

// Told is a failure as it is shown.
type Told struct {
	// Title is what failed ("下载订阅失败") when the message says so, the kind
	// of fault ("连接超时") when it does not, and the whole message when it is
	// neither.
	Title string `json:"title"`
	// Detail is the reason with what can be done for a known fault, the rest
	// of the message for any other, "" when Title says it all.
	Detail string `json:"detail"`
	// Retry: the same thing may work when it is tried again (the network was
	// at fault, not what was asked).
	Retry bool `json:"retry"`
}

var (
	listenPort = regexp.MustCompile(`listen (?:tcp|udp)[46]? \S*?:(\d+): `)
	httpStatus = regexp.MustCompile(`(?i)(?:\bHTTP|\bstatus(?: code)?:?)\s*(\d{3})\b|\b(\d{3}) (?:Forbidden|Not Found|Unauthorized|Too Many Requests|Bad Gateway|Service Unavailable|Gateway Timeout|Internal Server Error)\b`)
)

// Explain reads a message of failure.
func Explain(msg string) Told {
	msg = strings.TrimSpace(msg)
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = strings.TrimSpace(msg[:i])
	}
	head, rest := split(msg)
	title, detail, retry, known := fault(rest)
	switch {
	case known && head != "":
		return Told{Title: head, Detail: detail, Retry: retry}
	case known:
		return Told{Title: title, Detail: detail, Retry: retry}
	case head != "":
		return Told{Title: head, Detail: rest}
	}
	return Told{Title: msg}
}

// Short is a failure in a few words, for a place that has one line: the kind
// of fault when it is one of those everybody meets ("连接超时", "服务器返回
// 403"), else what failed, else the first sentence of the message (what
// follows it is detail: the beginning of a web page that was no subscription).
// counted are the texts with a number in them that are kept beside a
// subscription (Local reads the number and writes them anew).
var counted = []string{"%d 条链接读取失败"}

// Local puts a reason that was kept earlier (Short's answer, stored with a
// subscription) into the language the app speaks now.
func Local(text string) string {
	if text == "" {
		return text
	}
	for _, key := range counted {
		for _, form := range []string{key, i18n.English(key), i18n.Traditional(key)} {
			var n int
			if _, err := fmt.Sscanf(text, form, &n); err == nil && fmt.Sprintf(form, n) == text {
				return fmt.Sprintf(i18n.T(key), n)
			}
		}
	}
	return i18n.Local(text)
}

func Short(msg string) string {
	msg = strings.TrimSpace(msg)
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = strings.TrimSpace(msg[:i])
	}
	head, rest := split(msg)
	if title, _, _, known := fault(rest); known {
		return title
	}
	if head != "" {
		msg = head
	}
	if i := strings.Index(msg, "。"); i > 0 {
		return msg[:i]
	}
	return msg
}

// split takes the sentence of ours in front of a message ("下载订阅失败: Get
// …") from the fault behind it. A message that starts with the fault itself
// (`Get "https://…": context deadline exceeded`, "dial tcp …: i/o timeout")
// has no such sentence.
func split(msg string) (head, rest string) {
	i, n := strings.Index(msg, "："), len("：")
	if j := strings.Index(msg, ": "); j >= 0 && (i < 0 || j < i) {
		i, n = j, 2
	}
	if i <= 0 {
		return "", msg
	}
	head = strings.TrimSpace(msg[:i])
	if utf8.RuneCountInString(head) > 40 || strings.ContainsAny(head, "\"`") {
		return "", msg
	}
	first, _ := utf8.DecodeRuneInString(head)
	ours := false
	for _, r := range head {
		if unicode.Is(unicode.Han, r) {
			ours = true
			break
		}
	}
	// a sentence in English starts with a capital and has more than one word
	if !ours && unicode.IsUpper(first) && strings.Contains(head, " ") {
		ours = true
	}
	if !ours {
		return "", msg
	}
	return head, strings.TrimSpace(msg[i+n:])
}

// fault names the faults it knows.
func fault(s string) (title, detail string, retry, known bool) {
	low := strings.ToLower(s)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("only one usage of each socket address", "address already in use"):
		if m := listenPort.FindStringSubmatch(s); m != nil {
			return i18n.T("端口被占用"), fmt.Sprintf(i18n.T("端口 %s 正被别的程序使用。换一个端口，或关掉占用它的程序。"), m[1]), false, true
		}
		return i18n.T("端口被占用"), i18n.T("这个端口正被别的程序使用。换一个端口，或关掉占用它的程序。"), false, true
	case has("deadline exceeded", "client.timeout", "i/o timeout", "timed out", "timeout awaiting"):
		return i18n.T("连接超时"), i18n.T("对方在限定时间内没有回应。可以换个网络，或稍后再试。"), true, true
	case has("no such host", "server misbehaving", "no answer from dns", "getaddrinfow"):
		return i18n.T("域名解析失败"), i18n.T("没有找到这个域名的地址。检查地址有没有写错，或换一个 DNS 再试。"), true, true
	case has("connection refused", "actively refused"):
		return i18n.T("连接被拒绝"), i18n.T("对方没有在这个端口上接受连接：服务可能没有开，或者端口不对。"), false, true
	case has("x509:", "certificate is", "certificate has", "certificate signed by", "tls: failed to verify"):
		return i18n.T("证书没有通过验证"), i18n.T("对方的证书不被信任。检查这台设备的日期和时间；在公共网络上，这个地址也可能被劫持了。"), false, true
	case has("network is unreachable", "no route to host", "unreachable network", "unreachable host"):
		return i18n.T("网络不通"), i18n.T("现在连不上网络。检查网络连接后再试。"), true, true
	case has("connection reset", "forcibly closed", "connection was aborted", "unexpected eof", "broken pipe") || strings.HasSuffix(low, ": eof") || low == "eof":
		return i18n.T("连接被中断"), i18n.T("连接建立后被断开了。可以再试一次，或换个网络。"), true, true
	}
	if m := httpStatus.FindStringSubmatch(s); m != nil {
		code := m[1] + m[2]
		title = fmt.Sprintf(i18n.T("服务器返回 %s"), code)
		switch {
		case code == "401":
			return title, i18n.T("服务器要求登录，或者口令不对。"), false, true
		case code == "403":
			return title, i18n.T("服务器拒绝了这次请求。有的订阅会拦截它不认识的客户端，可以在设置里换一个订阅 User-Agent 再试。"), false, true
		case code == "404":
			return title, i18n.T("这个地址不存在。检查链接是否完整、有没有过期。"), false, true
		case code == "429":
			return title, i18n.T("请求太频繁，被服务器限制了。过一会儿再试。"), true, true
		case code[0] == '5':
			return title, i18n.T("服务器自己出了错。过一会儿再试。"), true, true
		case code[0] == '4':
			return title, i18n.T("服务器不接受这次请求。"), false, true
		}
	}
	return "", "", false, false
}
