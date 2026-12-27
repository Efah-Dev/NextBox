package errtext

import (
	"os"
	"testing"

	"nextbox/internal/i18n"
)

// A reason kept with a subscription was written in the language of that
// moment; shown later it follows the language the app speaks then.
func TestLocal(t *testing.T) {
	en, err := os.ReadFile("../../shared/i18n/en.json")
	if err != nil {
		t.Skip(err)
	}
	if err := i18n.Init(en, []byte(`{"phrases":[],"chars":{"from":"","to":""}}`)); err != nil {
		t.Fatal(err)
	}
	defer i18n.SetLang("zh-CN")
	cases := []struct{ zh, en string }{
		{"连接被拒绝", "The connection was refused"},
		{"3 条链接读取失败", "3 links could not be read"},
		{"没有找到可用的节点", "No usable nodes found"},
	}
	for _, c := range cases {
		i18n.SetLang("en")
		if got := Local(c.zh); got != c.en {
			t.Errorf("in English, %q → %q, want %q", c.zh, got, c.en)
		}
		if got := Local(c.en); got != c.en {
			t.Errorf("in English, %q → %q", c.en, got)
		}
		i18n.SetLang("zh-CN")
		if got := Local(c.en); got != c.zh {
			t.Errorf("in Chinese, %q → %q, want %q", c.en, got, c.zh)
		}
		if got := Local(c.zh); got != c.zh {
			t.Errorf("in Chinese, %q → %q", c.zh, got)
		}
	}
	// what is not ours stays
	for _, s := range []string{"", "HTTP 503", "some server said no"} {
		if got := Local(s); got != s {
			t.Errorf("%q → %q", s, got)
		}
	}
}

// A reason kept while the app spoke Traditional Chinese follows the language
// too (before, it stayed in Traditional Chinese whatever was chosen later).
func TestLocalFromTraditional(t *testing.T) {
	en, err := os.ReadFile("../../shared/i18n/en.json")
	if err != nil {
		t.Skip(err)
	}
	tw, err := os.ReadFile("../../shared/i18n/zh-TW.json")
	if err != nil {
		t.Skip(err)
	}
	if err := i18n.Init(en, tw); err != nil {
		t.Fatal(err)
	}
	defer i18n.Init(en, []byte(`{"phrases":[],"chars":{"from":"","to":""}}`))
	defer i18n.SetLang("zh-CN")
	cases := []struct{ zh, en string }{
		{"连接被拒绝", "The connection was refused"},
		{"3 条链接读取失败", "3 links could not be read"},
		{"没有找到可用的节点", "No usable nodes found"},
	}
	for _, c := range cases {
		i18n.SetLang("zh-TW")
		kept := Local(c.zh) // what was stored then
		if kept == c.zh {
			t.Fatalf("%q reads the same in Traditional Chinese: the case tests nothing", c.zh)
		}
		if got := Local(kept); got != kept {
			t.Errorf("in Traditional Chinese, %q → %q", kept, got)
		}
		i18n.SetLang("zh-CN")
		if got := Local(kept); got != c.zh {
			t.Errorf("in Chinese, %q → %q, want %q", kept, got, c.zh)
		}
		i18n.SetLang("en")
		if got := Local(kept); got != c.en {
			t.Errorf("in English, %q → %q, want %q", kept, got, c.en)
		}
	}
	// a text of somebody else that happens to be Chinese stays
	i18n.SetLang("zh-CN")
	if got := Local("伺服器忙碌中"); got != "伺服器忙碌中" {
		t.Errorf("a text that is not ours became %q", got)
	}
}
