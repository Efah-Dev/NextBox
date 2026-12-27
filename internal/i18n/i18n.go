// Package i18n translates backend messages (errors, logs, the tray tooltip).
//
// Source strings are Simplified Chinese and double as keys. The dictionaries
// live in shared/i18n; the interface takes its English from en.json too:
//
//	en.json     Simplified Chinese -> English
//	zh-TW.json  Taiwan vocabulary phrases + simplified -> traditional characters
//
// Format strings keep their fmt verbs, so callers translate the format first:
// fmt.Sprintf(i18n.T("已导入 %d 个节点"), n).
package i18n

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"
)

var (
	mu      sync.RWMutex
	lang    = "zh-CN"
	en      = map[string]string{}
	source  = map[string]string{} // English back to the source text
	heads   = map[string]string{} // the first sentence of a source text → the English one's
	headsOf = map[string]string{} // and back
	phrases [][2]string           // longest first
	chars   = map[rune]rune{}
	twCache sync.Map
	// Traditional Chinese back to the source text, made when first asked for
	twSource map[string]string
)

// Init loads the dictionaries (the contents of en.json and zh-TW.json).
func Init(enJSON, twJSON []byte) error {
	var dict map[string]string
	if err := json.Unmarshal(enJSON, &dict); err != nil {
		return err
	}
	var tw struct {
		Phrases [][2]string `json:"phrases"`
		Chars   struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"chars"`
	}
	if err := json.Unmarshal(twJSON, &tw); err != nil {
		return err
	}
	sort.SliceStable(tw.Phrases, func(i, j int) bool {
		return len([]rune(tw.Phrases[i][0])) > len([]rune(tw.Phrases[j][0]))
	})
	from, to := []rune(tw.Chars.From), []rune(tw.Chars.To)
	back, first, firstBack := map[string]string{}, map[string]string{}, map[string]string{}
	for zh, e := range dict {
		if _, twice := back[e]; !twice {
			back[e] = zh
		}
		// "没有找到可用的节点。…" is kept as its first sentence where room is short
		if i := strings.Index(zh, "。"); i > 0 && i < len(zh)-len("。") {
			if j := strings.Index(e, ". "); j > 0 {
				first[zh[:i]], firstBack[e[:j]] = e[:j], zh[:i]
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	en = dict
	source, heads, headsOf = back, first, firstBack
	twSource = nil
	twCache.Clear()
	phrases = tw.Phrases
	for i := range from {
		if i < len(to) {
			chars[from[i]] = to[i]
		}
	}
	return nil
}

// SetLang selects zh-CN, zh-TW or en; anything else falls back to zh-CN.
func SetLang(l string) {
	if l != "zh-TW" && l != "en" {
		l = "zh-CN"
	}
	mu.Lock()
	lang = l
	mu.Unlock()
}

// T translates a Simplified Chinese source string into the current language.
func T(s string) string {
	mu.RLock()
	l := lang
	tr, ok := en[s]
	mu.RUnlock()
	switch l {
	case "en":
		if ok {
			return tr
		}
		return s
	case "zh-TW":
		return Traditional(s)
	}
	return s
}

// English is the English of a source text (the text itself when there is none).
func English(s string) string {
	mu.RLock()
	defer mu.RUnlock()
	if e, ok := en[s]; ok {
		return e
	}
	return s
}

// Local puts a text of ours that was written in another language than the
// app speaks now into the current one: a text kept from an earlier moment
// (why an update failed) follows a change of language. A text that is not
// one of ours comes back as it is.
func Local(s string) string {
	if s == "" {
		return s
	}
	mu.RLock()
	_, isSource := en[s]
	zh, isEnglish := source[s]
	_, isHead := heads[s]
	zhHead, isEnglishHead := headsOf[s]
	l := lang
	mu.RUnlock()
	switch {
	case isSource:
		return T(s)
	case isEnglish:
		return T(zh)
	case isHead:
		return head(s, l)
	case isEnglishHead:
		return head(zhHead, l)
	}
	if zh, ok := fromTraditional(s); ok {
		if hasEnglish(zh) {
			return T(zh)
		}
		return head(zh, l)
	}
	return s
}

// hasEnglish tells a whole source text from a first sentence.
func hasEnglish(s string) bool {
	mu.RLock()
	defer mu.RUnlock()
	_, ok := en[s]
	return ok
}

// fromTraditional finds the source text (or first sentence) that reads s in
// Traditional Chinese: a text kept while the app spoke that language. The
// table is made once, from every text that differs in Traditional Chinese.
func fromTraditional(s string) (string, bool) {
	mu.RLock()
	table := twSource
	mu.RUnlock()
	if table == nil {
		mu.RLock()
		keys := make([]string, 0, len(en)+len(heads))
		for zh := range heads {
			keys = append(keys, zh)
		}
		for zh := range en { // whole texts last: they win over a first sentence
			keys = append(keys, zh)
		}
		mu.RUnlock()
		table = make(map[string]string, len(keys))
		for _, zh := range keys {
			if tw := Traditional(zh); tw != zh {
				table[tw] = zh
			}
		}
		mu.Lock()
		twSource = table
		mu.Unlock()
	}
	zh, ok := table[s]
	return zh, ok
}

// head is the first sentence zh in language l.
func head(zh, l string) string {
	switch l {
	case "en":
		mu.RLock()
		defer mu.RUnlock()
		return heads[zh]
	case "zh-TW":
		return Traditional(zh)
	}
	return zh
}

// Traditional converts Simplified Chinese to Traditional Chinese (Taiwan).
func Traditional(s string) string {
	if v, ok := twCache.Load(s); ok {
		return v.(string)
	}
	mu.RLock()
	defer mu.RUnlock()
	var b strings.Builder
	rest := s
outer:
	for rest != "" {
		for _, p := range phrases {
			if strings.HasPrefix(rest, p[0]) {
				b.WriteString(p[1])
				rest = rest[len(p[0]):]
				continue outer
			}
		}
		r := []rune(rest[:runeLen(rest)])[0]
		if t, ok := chars[r]; ok {
			b.WriteRune(t)
		} else {
			b.WriteRune(r)
		}
		rest = rest[runeLen(rest):]
	}
	out := b.String()
	twCache.Store(s, out)
	return out
}

func runeLen(s string) int {
	for i := range s {
		if i > 0 {
			return i
		}
	}
	return len(s)
}
