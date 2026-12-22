package geo

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
)

// The words that point to a country in node names are shared with the
// interface (shared/places.json): [code, Chinese words, Latin words], checked
// in order. main.go hands them over with LoadPlaces.
type place struct {
	code  string
	zh    []string
	latin *regexp.Regexp
	words []string // zh and the Latin words, for searching (PlaceWords)
	name  string   // the first Latin word: the country's own name ("japan")
}

var (
	placesMu sync.RWMutex
	places   []place
	codes    = map[string]bool{}
)

var codeAliases = map[string]string{"UK": "GB"}

// LoadPlaces reads the places table (see above).
func LoadPlaces(data []byte) error {
	var raw [][]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	list := make([]place, 0, len(raw))
	set := map[string]bool{}
	for _, r := range raw {
		if len(r) != 3 {
			continue
		}
		var p place
		var latin []string
		if json.Unmarshal(r[0], &p.code) != nil || json.Unmarshal(r[1], &p.zh) != nil || json.Unmarshal(r[2], &latin) != nil {
			continue
		}
		quoted := make([]string, len(latin))
		for i, w := range latin {
			quoted[i] = regexp.QuoteMeta(w)
		}
		if len(quoted) > 0 {
			p.latin = regexp.MustCompile(`(^|[^a-z])(` + strings.Join(quoted, "|") + `)($|[^a-z])`)
		}
		p.words = append(append([]string{}, p.zh...), latin...)
		if len(latin) > 0 {
			p.name = latin[0]
		}
		list = append(list, p)
		set[p.code] = true
	}
	placesMu.Lock()
	places, codes = list, set
	placesMu.Unlock()
	return nil
}

// PlaceWords lists, by country code, the words that name it (Chinese first,
// then Latin): a search for "日本" or "tokyo" finds the nodes of JP.
func PlaceWords() map[string][]string {
	placesMu.RLock()
	defer placesMu.RUnlock()
	out := make(map[string][]string, len(places))
	for _, p := range places {
		out[p.code] = append(out[p.code], p.words...)
	}
	return out
}

// RegionWords lists what a region is called itself, in lower case: its code
// ("uk" too for GB) and, from the table, its first Chinese word and its first
// Latin one ("jp", "日本", "japan"). The words after those name cities, which
// say less than the region. nil for no code.
func RegionWords(code string) []string {
	if code == "" {
		return nil
	}
	out := []string{strings.ToLower(code)}
	for alias, c := range codeAliases {
		if c == code {
			out = append(out, strings.ToLower(alias))
		}
	}
	placesMu.RLock()
	defer placesMu.RUnlock()
	for _, p := range places {
		if p.code != code {
			continue
		}
		if len(p.zh) > 0 {
			out = append(out, p.zh[0])
		}
		if p.name != "" {
			out = append(out, p.name)
		}
		break
	}
	return out
}

var bareCode = regexp.MustCompile(`(?:^|[^A-Za-z])([A-Z]{2})(?:$|[^A-Za-z])`)

// Lower case codes count only where node names put a code, not a word:
// in brackets ("[tw]", "| fr |"), before a number ("us-01", "fr 02", "jp1"),
// or at the start before a dash ("us-lax-01"). Keep in step with
// lowerCode in ui/qml/Places.js (ui/tools/check-places.mjs compares the two).
var lowerCodes = []*regexp.Regexp{
	regexp.MustCompile(`[\[(【（|]\s*([a-z]{2})\s*[\])】）|]`),
	regexp.MustCompile(`(?:^|[^a-z0-9])([a-z]{2})[-_ .]?[0-9]`),
	regexp.MustCompile(`^([a-z]{2})-[a-z]`),
}

// lowerWords are English words: never a country at the start before a dash.
var lowerWords = map[string]bool{"to": true, "in": true, "is": true, "it": true, "on": true, "or": true, "of": true, "at": true, "as": true, "by": true, "be": true, "do": true, "go": true, "me": true, "my": true, "no": true, "so": true, "up": true, "an": true, "am": true, "we": true, "he": true, "if": true}

func lowerCode(name string) string {
	for i, re := range lowerCodes {
		for _, m := range re.FindAllStringSubmatch(name, -1) {
			code := strings.ToUpper(m[1])
			if a, ok := codeAliases[code]; ok {
				code = a
			}
			if i == 2 && lowerWords[m[1]] {
				continue
			}
			if codes[code] {
				return code
			}
		}
	}
	return ""
}

// Guess reads the country from a node name like the UI does: a flag emoji,
// a place name, or an upper case country code. "" when nothing points to one.
func Guess(name string) string {
	if code := flagCode(name); code != "" {
		return code
	}
	placesMu.RLock()
	defer placesMu.RUnlock()
	for _, p := range places {
		for _, w := range p.zh {
			if strings.Contains(name, w) {
				return p.code
			}
		}
	}
	lower := strings.ToLower(name)
	for _, p := range places {
		if p.latin != nil && p.latin.MatchString(lower) {
			return p.code
		}
	}
	// the expression consumes the character after a code, so walk manually
	for i := 0; i < len(name); {
		m := bareCode.FindStringSubmatchIndex(name[i:])
		if m == nil {
			break
		}
		code := name[i+m[2] : i+m[3]]
		if a, ok := codeAliases[code]; ok {
			code = a
		}
		if codes[code] && !afterNumber(name[:i+m[2]], code) {
			return code
		}
		i += m[3]
	}
	return lowerCode(name)
}

// afterNumber tells a size from a country: "GB" right after a number
// ("剩余流量：123.45 GB", "500GB") is gigabytes, not Great Britain.
func afterNumber(before, code string) bool {
	if code != "GB" {
		return false
	}
	before = strings.TrimRight(before, " ")
	return before != "" && before[len(before)-1] >= '0' && before[len(before)-1] <= '9'
}

// flagCode decodes the first flag emoji (a pair of regional indicators).
func flagCode(name string) string {
	var prev rune
	for _, r := range name {
		if r >= 0x1F1E6 && r <= 0x1F1FF {
			if prev != 0 {
				return string([]rune{prev - 0x1F1E6 + 'A', r - 0x1F1E6 + 'A'})
			}
			prev = r
			continue
		}
		prev = 0
	}
	return ""
}
