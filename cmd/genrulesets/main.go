// genrulesets refreshes the two name lists of shared/rule-sets.json, the
// catalogue of site categories and IP regions (internal/ruleset): every
// "geosite-<name>.srs" and "geoip-<name>.srs" there is in the rule-set
// branches of SagerNet/sing-geosite and SagerNet/sing-geoip. It is run by
// hand when the lists should be brought up to date, never by a build, and
// reads two files; it does not use the network itself:
//
//	curl -o geosite.json https://api.github.com/repos/SagerNet/sing-geosite/git/trees/rule-set
//	curl -o geoip.json   https://api.github.com/repos/SagerNet/sing-geoip/git/trees/rule-set
//	go run ./cmd/genrulesets geosite.json geoip.json
//	powershell -ExecutionPolicy Bypass -File scripts\sync-android.ps1
//
// Each file is GitHub's listing of the branch (JSON, as above) or a plain
// list of names, one per line, with or without the prefix and ".srs". The
// rest of the catalogue (what is bundled, the common categories, the hints)
// is written by hand in shared/rule-sets.json and kept as it is; the tool
// refuses to write when one of those names is not in the new lists.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"nextbox/internal/ruleset"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: go run ./cmd/genrulesets <geosite list> <geoip list>")
	}
	out := filepath.Join("shared", "rule-sets.json")
	var c ruleset.Catalog
	if b, err := os.ReadFile(out); err == nil {
		if err := json.Unmarshal(b, &c); err != nil {
			log.Fatalf("%s: %v", out, err)
		}
	}
	var day string
	c.Geosite, day = names(os.Args[1], "geosite-")
	c.GeoIP, _ = names(os.Args[2], "geoip-")
	c.Version = day
	if len(c.Geosite) < 1000 || len(c.GeoIP) < 200 {
		log.Fatalf("only %d site categories and %d IP regions: these are not the whole lists", len(c.Geosite), len(c.GeoIP))
	}
	if err := ruleset.CheckCatalog(c); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(out, write(c), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %s: %d site categories, %d IP regions (%s)\n", out, len(c.Geosite), len(c.GeoIP), c.Version)
}

// names reads a list of rule-set names (see above) and the day the file was
// written, which is the day the list was taken.
func names(path, prefix string) ([]string, string) {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	st, _ := os.Stat(path)
	var lines []string
	if text := bytes.TrimSpace(b); len(text) > 0 && text[0] == '{' {
		var tree struct {
			Truncated bool `json:"truncated"`
			Tree      []struct {
				Path string `json:"path"`
			} `json:"tree"`
		}
		if err := json.Unmarshal(text, &tree); err != nil {
			log.Fatalf("%s: %v", path, err)
		}
		if tree.Truncated {
			log.Fatalf("%s: GitHub cut the listing short", path)
		}
		for _, e := range tree.Tree {
			if strings.HasPrefix(e.Path, prefix) && strings.HasSuffix(e.Path, ".srs") {
				lines = append(lines, e.Path)
			}
		}
	} else {
		lines = strings.Split(string(b), "\n")
	}
	var out []string
	for _, l := range lines {
		l = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(l), prefix), ".srs")
		if l != "" && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out, st.ModTime().Format("2006-01-02")
}

// write lays the catalogue out so that it stays small and a change to it
// can still be read: the hand-written parts first, a hint a line; the lists
// wrapped.
func write(c ruleset.Catalog) []byte {
	var b bytes.Buffer
	str := func(s string) string {
		j, _ := json.Marshal(s)
		return string(bytes.ReplaceAll(j, []byte(`\u0026`), []byte("&")))
	}
	list := func(key string, items []string, last bool) {
		fmt.Fprintf(&b, "  %s: [\n", str(key))
		line := "   "
		for i, it := range items {
			piece := " " + str(it)
			if i < len(items)-1 {
				piece += ","
			}
			if len(line)+len(piece) > 118 {
				b.WriteString(line + "\n")
				line = "   "
			}
			line += piece
		}
		if strings.TrimSpace(line) != "" {
			b.WriteString(line + "\n")
		}
		b.WriteString("  ]")
		if !last {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("{\n")
	fmt.Fprintf(&b, "  \"version\": %s,\n", str(c.Version))
	list("bundled", c.Bundled, false)
	list("common", c.Common, false)
	b.WriteString("  \"hints\": {\n")
	// in the order of common, then the others by name
	keys := slices.Clone(c.Common)
	var rest []string
	for k := range c.Hints {
		if !slices.Contains(c.Common, k) {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	keys = append(keys, rest...)
	keys = slices.DeleteFunc(keys, func(k string) bool { _, ok := c.Hints[k]; return !ok })
	for i, k := range keys {
		comma := ","
		if i == len(keys)-1 {
			comma = ""
		}
		fmt.Fprintf(&b, "    %s: %s%s\n", str(k), str(c.Hints[k]), comma)
	}
	b.WriteString("  },\n")
	list("geosite", c.Geosite, false)
	list("geoip", c.GeoIP, true)
	b.WriteString("}\n")
	return b.Bytes()
}
