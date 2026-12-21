package config

import (
	"golang.org/x/net/idna"
)

// ASCIIDomain is the form of a domain name that is on the wire: a name
// written in another script ("www.例子.com") becomes its "xn--" form, which
// is what a connection's server name and a DNS query carry and so what a
// rule has to name to match. An ASCII name, and one that cannot be
// converted, is returned as it is.
func ASCIIDomain(d string) string {
	ascii := true
	for i := 0; i < len(d); i++ {
		if d[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return d
	}
	if a, err := idna.ToASCII(d); err == nil && a != "" {
		return a
	}
	return d
}
