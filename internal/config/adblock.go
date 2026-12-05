package config

import (
	"os"
	"path/filepath"

	"nextbox/internal/store"
)

// AdBlockSource is a rule-set the "block ads" step can use instead of the
// built-in one (Settings.AdBlockSource). Third-party lists are downloaded
// like any rule-set given by its address (through the proxy while
// connected) and refreshed once a day; until a list is on disk, and when it
// cannot be downloaded, the built-in one blocks the ads.
type AdBlockSource struct {
	ID   string `json:"id"` // "" is the built-in one
	Name string `json:"name"`
	URL  string `json:"url"`
	Note string `json:"note"`
}

// AdBlockSources are the choices, the built-in one first.
var AdBlockSources = []AdBlockSource{
	{ID: "", Name: "内置", Note: "sing-box 官方的 category-ads-all"},
	{ID: "anti-ad", Name: "anti-AD", URL: "https://raw.githubusercontent.com/privacy-protection-tools/anti-ad.github.io/master/docs/anti-ad-sing-box.srs", Note: "侧重中文网站的广告和跟踪"},
	{ID: "adrules", Name: "AdRules", URL: "https://raw.githubusercontent.com/Cats-Team/AdRules/main/adrules-singbox.srs", Note: "综合多个上游列表，规则较多"},
	{ID: "217heidai", Name: "217heidai", URL: "https://raw.githubusercontent.com/217heidai/adblockfilters/dist/adblocksingbox.srs", Note: "每 8 小时更新，规则最多"},
	{ID: "217heidai-lite", Name: "217heidai 精简版", URL: "https://raw.githubusercontent.com/217heidai/adblockfilters/dist/adblocksingboxlite.srs", Note: "只含中国网站的域名"},
	{ID: "awavenue", Name: "秋风广告规则", URL: "https://raw.githubusercontent.com/TG-Twilight/AWAvenue-Ads-Rule/main/Filters/AWAvenue-Ads-Rule-Singbox.json", Note: "AWAvenue，规则精简，误拦少"},
}

// adBlockURL is the address of the chosen list, "" for the built-in one.
func adBlockURL(s store.Settings) string {
	for _, src := range AdBlockSources {
		if src.ID != "" && src.ID == s.AdBlockSource {
			return src.URL
		}
	}
	return ""
}

// adsSet is the rule-set the "block ads" step matches.
func adsSet(s store.Settings) string {
	if u := adBlockURL(s); u != "" {
		return URLRuleSetTag(u)
	}
	return adsRuleSet
}

// withAdsFallback has the ads step use the built-in rule-set while the
// chosen list is not on disk (not downloaded yet, or the download failed).
func withAdsFallback(entries []Entry, dir string) []Entry {
	for i, e := range entries {
		if e.Source != "ads" || len(e.sets) != 1 || !IsURLRuleSet(e.sets[0]) {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.sets[0]+".srs")); err != nil {
			e.sets = []string{adsRuleSet}
			entries[i] = e
		}
	}
	return entries
}

// AdBlockTag is the rule-set tag of the chosen ad-blocking list, "" for the
// built-in one. Connecting does not wait for its download: the built-in
// list stands in until it is there (withAdsFallback).
func AdBlockTag(s store.Settings) string {
	if u := adBlockURL(s); u != "" {
		return URLRuleSetTag(u)
	}
	return ""
}

// WithoutTag leaves tag out of names.
func WithoutTag(names []string, tag string) []string {
	if tag == "" {
		return names
	}
	out := names[:0:0]
	for _, n := range names {
		if n != tag {
			out = append(out, n)
		}
	}
	return out
}
