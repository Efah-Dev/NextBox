package store

import "testing"

func TestIsInfoName(t *testing.T) {
	for name, want := range map[string]bool{
		"剩余流量：265.3 GB":          true,
		"🇭🇰 套餐到期：2027-01-30":     true,
		"距离下次重置剩余：12 天":          true,
		"官网 xxx.com":             true,
		"Traffic: 100 GB / 1 TB": true,
		"Expire: 2027-01-01":     true,
		"🇭🇰 香港 01 | 流量倍率 0.1":    false,
		"🇯🇵 东京 IPLC 2x":          false,
		"新加坡01-0.1倍 | 电信联通推荐":    false,
		"US Reset-Proof 01":      false,
	} {
		if got := IsInfoName(name); got != want {
			t.Errorf("%q: %v, want %v", name, got, want)
		}
	}
}
