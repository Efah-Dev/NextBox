// Package ruleset ships the rule-sets used by rule-based routing inside the
// executable, so bypassing China domains / IPs works without any download.
//
// data/*.srs are copied unmodified from the rule-set branches of
// SagerNet/sing-geosite and SagerNet/sing-geoip.
//
// The ad list (geosite-category-ads-all, 3.1.1) is there so that ads are
// blocked on a first start without a network; its copy only stands in, see
// StandIn.
package ruleset

import (
	"bytes"
	"embed"
	"os"
)

//go:embed data/*.srs
var bundled embed.FS

// Has reports whether name (e.g. "geosite-cn") is bundled.
func Has(name string) bool {
	_, err := bundled.Open("data/" + name + ".srs")
	return err == nil
}

// StandIn reports whether the bundled copy of name only stands in until a
// newer one is downloaded: the ad list changes upstream all the time, where
// the lists of mainland China are used as they are (with the local mirror).
// The apps take the bundled copy when there is no file yet, and download the
// list as they did before it was bundled once they can.
func StandIn(name string) bool { return name == "geosite-category-ads-all" }

// IsBundledCopy reports whether the file at path is the bundled copy of
// name, byte for byte (the stand-in of StandIn is still in use).
func IsBundledCopy(name, path string) bool {
	b, err := bundled.ReadFile("data/" + name + ".srs")
	if err != nil {
		return false
	}
	on, err := os.ReadFile(path)
	return err == nil && bytes.Equal(on, b)
}

// IsBinary reports whether data begins as a binary rule-set (.srs) does.
func IsBinary(data []byte) bool { return bytes.HasPrefix(data, []byte("SRS")) }

// Install writes the bundled copy of name to dest.
func Install(name, dest string) error {
	b, err := bundled.ReadFile("data/" + name + ".srs")
	if err != nil {
		return err
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}
