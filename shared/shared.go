// Package shared holds the data the core (Go) and the interface (ui/, Qt)
// both use, one copy of each, and embeds what the Go programs need:
//
//	i18n/en.json     English for the texts of the core (internal/i18n) and,
//	                 where the interface shows the same text, of the interface
//	i18n/zh-TW.json  the phrases and characters Traditional Chinese is made
//	                 with (internal/i18n)
//	places.json      words in node names that point to a country (internal/geo)
//	rule-sets.json   the site categories and IP regions there are, with the
//	                 common ones and what some of them are (internal/ruleset;
//	                 cmd/genrulesets refreshes its lists)
//	services.json    well-known services, id → name   (the interface only)
//	rule-kinds.json  what a rule matches by, id → label (the interface only)
//
// The interface takes them through ui/tools/gen-data.mjs (qml/Data.js) and
// ui/tools/i18n-build.mjs (qml/Strings.js). The Android app keeps copies of
// en.json, zh-TW.json, places.json and rule-sets.json of its own.
package shared

import _ "embed"

//go:embed i18n/en.json
var I18nEN []byte

//go:embed i18n/zh-TW.json
var I18nTW []byte

//go:embed places.json
var Places []byte

//go:embed rule-sets.json
var RuleSets []byte
