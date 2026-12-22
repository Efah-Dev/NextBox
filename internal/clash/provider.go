package clash

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"nextbox/internal/i18n"
)

// Provider is a Clash rule provider read into a sing-box source rule-set.
type Provider struct {
	Source []byte // the source rule-set (JSON), which the core compiles
	// Skipped counts the lines left out: rules of a type a rule-set cannot
	// match by (SkippedKinds names those types, each once), and lines that
	// are no rule at all.
	Skipped      int
	SkippedKinds []string
}

// ProviderToSource converts a Clash rule provider (YAML with a payload, or
// plain text, one entry per line; behaviors domain, ipcidr and classical)
// into a sing-box source rule-set, which the core then compiles. The binary
// mrs format is not readable.
func ProviderToSource(body []byte) ([]byte, error) {
	p, err := ReadProvider(body)
	return p.Source, err
}

// clashType is how a rule type of Clash is written ("IP-ASN").
var clashType = regexp.MustCompile(`^[A-Z][A-Z0-9-]*$`)

// ReadProvider is ProviderToSource that also tells what it left out. A line
// counts only when it is what a rule provider holds: a rule of a known type
// with a value that fits it, an IP range, or a host name (as written in a
// domain list: "example.com", "+.example.com", "*.example.com",
// ".example.com"). Anything can be downloaded from an address, and a web
// page or a text about something else must not come out as a rule-set of
// "domains" that match nothing: a body that is mostly other lines is no
// rule provider.
func ReadProvider(body []byte) (Provider, error) {
	if bytes.HasPrefix(body, []byte("MRS")) {
		return Provider{}, errors.New(i18n.T("不支持 Clash 的 mrs 格式"))
	}
	var lines []string
	var doc struct {
		Payload []string `yaml:"payload"`
	}
	if bytes.Contains(body, []byte("payload:")) && yaml.Unmarshal(body, &doc) == nil {
		lines = doc.Payload
	} else {
		lines = strings.Split(string(body), "\n")
	}
	var p Provider
	fields := map[string][]string{}
	usable, other := 0, 0
	add := func(k, v string) {
		fields[k] = append(fields[k], v)
		usable++
	}
	for _, l := range lines {
		l = strings.Trim(strings.TrimSpace(l), `'"`)
		if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "//") {
			continue
		}
		if strings.Contains(l, ",") { // classical: TYPE,value[,option]
			parts := strings.Split(l, ",")
			typ, v := strings.ToUpper(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
			ok := v != ""
			switch typ {
			case "DOMAIN":
				if ok = ok && hostName(v, true); ok {
					add("domain", v)
				}
			case "DOMAIN-SUFFIX":
				v = strings.TrimPrefix(v, ".")
				if ok = ok && hostName(v, true); ok {
					add("domain_suffix", v)
				}
			case "DOMAIN-KEYWORD":
				if ok = ok && !strings.ContainsAny(v, " \t<>"); ok {
					add("domain_keyword", v)
				}
			case "DOMAIN-REGEX":
				if ok {
					add("domain_regex", v)
				}
			case "IP-CIDR", "IP-CIDR6":
				if v, ok = ipRange(v); ok {
					add("ip_cidr", v)
				}
			case "PROCESS-NAME":
				if ok {
					add("process_name", v)
				}
			default:
				ok = false
				if strings.TrimSpace(parts[0]) == typ && clashType.MatchString(typ) {
					// a rule of Clash that a rule-set has no match for
					p.Skipped++
					if !slices.Contains(p.SkippedKinds, typ) {
						p.SkippedKinds = append(p.SkippedKinds, typ)
					}
					continue
				}
			}
			if !ok {
				other++
			}
			continue
		}
		if v, ok := ipRange(l); ok {
			add("ip_cidr", v)
			continue
		}
		switch {
		case (strings.HasPrefix(l, "+.") || strings.HasPrefix(l, "*.")) && hostName(l[2:], true):
			add("domain_suffix", l[2:])
		case strings.HasPrefix(l, ".") && hostName(l[1:], true):
			add("domain_suffix", l[1:])
		case hostName(l, false):
			add("domain", l)
		default:
			other++
		}
	}
	p.Skipped += other
	if usable == 0 || other > usable {
		return p, errors.New(i18n.T("规则源里没有能识别的规则"))
	}
	// one rule per field: in one rule, a process name would have to match
	// together with the domains instead of besides them
	var rules []map[string]any
	for _, k := range []string{"domain", "domain_suffix", "domain_keyword", "domain_regex", "ip_cidr", "process_name"} {
		if v := fields[k]; len(v) > 0 {
			rules = append(rules, map[string]any{k: v})
		}
	}
	var err error
	p.Source, err = json.Marshal(map[string]any{"version": 2, "rules": rules})
	return p, err
}

// ipRange reads an IP range or a single address, as a rule-set takes it.
func ipRange(v string) (string, bool) {
	if _, _, err := net.ParseCIDR(v); err == nil {
		return v, true
	}
	if ip := net.ParseIP(v); ip != nil {
		return ip.String(), true
	}
	return "", false
}

// hostName reports whether v can be a host name: labels of letters, digits,
// "-" and "_" with dots between them, nothing else (no spaces, no markup, no
// address with its path). A name of one label ("cn", "localhost") counts
// only where the line says that it is a name (single): a word alone on a
// line is not a domain.
func hostName(v string, single bool) bool {
	v = strings.TrimSuffix(v, ".")
	if v == "" || len(v) > 253 || (!single && !strings.Contains(v, ".")) {
		return false
	}
	for _, label := range strings.Split(v, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for _, r := range label {
			if r != '-' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return false
			}
		}
	}
	return true
}
