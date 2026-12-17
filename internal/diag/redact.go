// Package diag removes what identifies a user or their servers from text
// that leaves the computer in a diagnostics report: server addresses,
// passwords and keys, subscription links, node and group names, public IP
// addresses, the Windows user name.
//
// Two passes. First everything NextBox knows to be private (the values in
// the user's nodes and subscriptions) is replaced wherever it occurs.
// Then what merely looks private is: IP addresses, UUIDs, the query of a
// URL, e-mail addresses, the user's folder.
package diag

import (
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"
)

// Redactor replaces known secrets and private-looking text.
type Redactor struct {
	secrets map[string]string // value → what stands in for it
	counts  map[string]int
	built   *strings.Replacer
}

func New() *Redactor {
	return &Redactor{secrets: map[string]string{}, counts: map[string]int{}}
}

// minSecret is the shortest value replaced wherever it occurs: shorter ones
// ("443", "ws", "h2") are ordinary words and numbers of a log.
const minSecret = 5

// Add marks value as private; it shows as <kind-N> in the report, the same
// N for the same value, so that lines about one server can still be told
// from lines about another.
func (r *Redactor) Add(kind, value string) {
	value = strings.TrimSpace(value)
	if len(value) < minSecret {
		return
	}
	if _, ok := r.secrets[value]; ok {
		return
	}
	r.counts[kind]++
	r.secrets[value] = fmt.Sprintf("<%s-%d>", kind, r.counts[kind])
	r.built = nil
}

// publicKeys are the fields of a sing-box outbound whose values say how a
// node works, not which node it is: they stay readable in a report.
var publicKeys = map[string]bool{
	"type": true, "network": true, "method": true, "flow": true, "security": true, "packet_encoding": true,
	"congestion_control": true, "udp_relay_mode": true, "fingerprint": true, "alpn": true, "version": true,
	"domain_strategy": true, "strategy": true, "protocol": true, "mode": true, "up": true, "down": true,
	"tcp_fast_open": true, "tcp_multi_path": true, "udp_fragment": true, "obfs_type": true,
}

// AddValues marks every text in v (a node's outbound: nested maps and lists)
// as private, except under the keys that only describe the protocol.
func (r *Redactor) AddValues(kind string, v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, sub := range t {
			if publicKeys[k] {
				continue
			}
			r.AddValues(kind, sub)
		}
	case []any:
		for _, sub := range t {
			r.AddValues(kind, sub)
		}
	case string:
		r.Add(kind, t)
	}
}

var (
	reUUID = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reIPv4 = regexp.MustCompile(`\b(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\b`)
	// candidates only: netip decides whether one is an address (a time like
	// 12:34:56 is not)
	reIPv6  = regexp.MustCompile(`(?i)(?:[0-9a-f]{0,4}:){2,7}[0-9a-f]{0,4}`)
	reQuery = regexp.MustCompile(`(https?://[^\s"'?#]+)\?[^\s"']*`)
	reAuth  = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^\s/@"']+@`)
	reMail  = regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`)
	// a user name may hold spaces: everything up to the next separator goes
	reUser = regexp.MustCompile(`(?i)\b([a-z]:\\Users\\)[^\\/"'<>|:*?\r\n]+`)
)

// Text returns s without what is private.
func (r *Redactor) Text(s string) string {
	if r.built == nil {
		// longer values first: a password that contains the server name is
		// replaced as a whole
		values := make([]string, 0, len(r.secrets))
		for v := range r.secrets {
			values = append(values, v)
		}
		sort.Slice(values, func(i, j int) bool {
			if len(values[i]) != len(values[j]) {
				return len(values[i]) > len(values[j])
			}
			return values[i] < values[j]
		})
		pairs := make([]string, 0, 2*len(values))
		for _, v := range values {
			pairs = append(pairs, v, r.secrets[v])
		}
		r.built = strings.NewReplacer(pairs...)
	}
	s = r.built.Replace(s)
	s = reAuth.ReplaceAllString(s, "$1<credentials>@")
	s = reQuery.ReplaceAllString(s, "$1?<query>")
	s = reMail.ReplaceAllString(s, "<email>")
	s = reUUID.ReplaceAllString(s, "<uuid>")
	s = reUser.ReplaceAllString(s, "${1}<user>")
	s = reIPv6.ReplaceAllStringFunc(s, func(m string) string {
		if a, err := netip.ParseAddr(m); err == nil && !keepAddr(a) {
			return "<ipv6>"
		}
		return m
	})
	return reIPv4.ReplaceAllStringFunc(s, func(m string) string {
		a, err := netip.ParseAddr(m)
		if err != nil || keepAddr(a) {
			return m
		}
		// the network stays, the host goes: enough to see that two lines are
		// about the same place
		p := strings.Split(m, ".")
		return p[0] + "." + p[1] + ".x.x"
	})
}

// keepAddr: addresses that name nobody (this computer, a home network, the
// TUN and FakeIP ranges, public DNS servers everyone uses).
func keepAddr(a netip.Addr) bool {
	if a.IsLoopback() || a.IsPrivate() || a.IsUnspecified() || a.IsLinkLocalUnicast() || a.IsMulticast() {
		return true
	}
	for _, p := range kept {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

var kept = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{"198.18.0.0/15", "1.1.1.1/32", "1.0.0.1/32", "8.8.8.8/32", "8.8.4.4/32", "223.5.5.5/32", "223.6.6.6/32", "119.29.29.29/32", "9.9.9.9/32", "fc00::/7"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()
