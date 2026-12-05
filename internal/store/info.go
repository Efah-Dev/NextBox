package store

import "strings"

// Many subscriptions put their usage, expiry date or web address in as fake
// nodes ("剩余流量：265.3 GB", "套餐到期：2027-01-30"). They cannot carry
// traffic: the apps show them greyed out as information, and they are not
// selected, tested or picked automatically.
var infoWords = []string{
	"剩余流量", "剩余：", "剩余:", "已用流量", "总流量",
	"套餐到期", "到期时间", "过期时间", "到期：", "到期:", "距离下次重置", "下次重置", "重置剩余",
	"官网", "官方网站", "最新网址", "网址：", "网址:", "发布页", "客服", "订阅地址",
	"traffic:", "remaining", "expire", "expiration", "reset in", "website",
}

// IsInfoName reports whether a node name is one of those information entries.
func IsInfoName(name string) bool {
	n := strings.ToLower(name)
	for _, w := range infoWords {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// IsInfo reports whether p is an information entry of its subscription
// (IsInfoName), not a node. Chains and nodes added by hand never are.
func (p Profile) IsInfo() bool {
	return !p.IsChain() && IsInfoName(p.Name)
}

// WithoutInfo leaves the information entries out of ps (tests skip them).
func WithoutInfo(ps []Profile) []Profile {
	out := ps[:0:0]
	for _, p := range ps {
		if !p.IsInfo() {
			out = append(out, p)
		}
	}
	return out
}
