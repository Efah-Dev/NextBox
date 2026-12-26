package errtext

import "testing"

func TestExplain(t *testing.T) {
	for _, c := range []struct {
		msg, title, detail string
		retry              bool
	}{
		{`下载订阅失败: Get "https://example.com/sub": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`, "下载订阅失败", "对方在限定时间内没有回应。可以换个网络，或稍后再试。", true},
		{`Get "https://example.com/sub": context deadline exceeded`, "连接超时", "对方在限定时间内没有回应。可以换个网络，或稍后再试。", true},
		{"下载订阅失败: HTTP 403", "下载订阅失败", "服务器拒绝了这次请求。有的订阅会拦截它不认识的客户端，可以在设置里换一个订阅 User-Agent 再试。", false},
		{"下载订阅失败: HTTP 502", "下载订阅失败", "服务器自己出了错。过一会儿再试。", true},
		{"listen tcp 127.0.0.1:2030: bind: Only one usage of each socket address (protocol/network address/port) is normally permitted.", "端口被占用", "端口 2030 正被别的程序使用。换一个端口，或关掉占用它的程序。", false},
		{"dial tcp: lookup sub.example.com: no such host", "域名解析失败", "没有找到这个域名的地址。检查地址有没有写错，或换一个 DNS 再试。", true},
		{"dial tcp 203.0.113.7:443: connectex: No connection could be made because the target machine actively refused it.", "连接被拒绝", "对方没有在这个端口上接受连接：服务可能没有开，或者端口不对。", false},
		{`备用远程 DNS 的地址不能用：不支持的 DNS 协议 "abc"`, "备用远程 DNS 的地址不能用", `不支持的 DNS 协议 "abc"`, false},
		{"分组不存在", "分组不存在", "", false},
		{"订阅地址必须以 http:// 或 https:// 开头", "订阅地址必须以 http:// 或 https:// 开头", "", false},
		{"Checking for updates failed: read tcp 10.0.0.2:5123->203.0.113.7:443: wsarecv: An existing connection was forcibly closed by the remote host.", "Checking for updates failed", "连接建立后被断开了。可以再试一次，或换个网络。", true},
		{"unknown method Foo\nsecond line", "unknown method Foo", "", false},
		{"tls: failed to verify certificate: x509: certificate has expired or is not yet valid", "证书没有通过验证", "对方的证书不被信任。检查这台设备的日期和时间；在公共网络上，这个地址也可能被劫持了。", false},
	} {
		got := Explain(c.msg)
		if got.Title != c.title || got.Detail != c.detail || got.Retry != c.retry {
			t.Errorf("%q:\n got  %q | %q | %v\n want %q | %q | %v", c.msg, got.Title, got.Detail, got.Retry, c.title, c.detail, c.retry)
		}
	}
}

func TestShort(t *testing.T) {
	for msg, want := range map[string]string{
		"下载订阅失败: Get \"https://sub.example.com/a?token=x\": context deadline exceeded": "连接超时",
		"下载订阅失败: HTTP 403":                                         "服务器返回 403",
		"下载订阅失败: Get \"https://sub.example.com/a\": something new": "下载订阅失败",
		"没有找到可用的节点。":                                               "没有找到可用的节点",
		"没有找到可用的节点。<html> 链接：不支持的链接格式":                             "没有找到可用的节点",
		"无法识别的订阅内容":                                                "无法识别的订阅内容",
	} {
		if got := Short(msg); got != want {
			t.Errorf("%q: %q, want %q", msg, got, want)
		}
	}
}
