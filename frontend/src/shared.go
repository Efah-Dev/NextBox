// Package shared embeds the files the Go side shares with the web interface,
// from where the interface keeps them: the translations and the place names.
// The root package embeds them itself (next to the built page); programs in
// cmd/, which cannot reach up to this folder, take them from here.
package shared

import _ "embed"

//go:embed i18n/en.json
var I18nEN []byte

//go:embed i18n/zh-TW.json
var I18nTW []byte

//go:embed places.json
var Places []byte
