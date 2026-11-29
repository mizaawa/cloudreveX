package setting

import (
	"fmt"
	"golang.org/x/net/idna"
	"strings"
)

// Domain filters use exact, case-insensitive DNS names. Empty allow list means unrestricted;
// deny entries take precedence. Opaque substrings and wildcards are never matched.
func DomainList(raw string) (map[string]bool, error) {
	if len(raw) > 16384 {
		return nil, fmt.Errorf("domain list too long")
	}
	names := map[string]bool{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t' }) {
		dom, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.ToLower(part), "."))
		if err != nil || len(dom) == 0 || len(dom) > 253 {
			return nil, fmt.Errorf("invalid email domain %q", part)
		}
		for _, label := range strings.Split(dom, ".") {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return nil, fmt.Errorf("invalid email domain %q", part)
			}
			for _, r := range label {
				if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
					return nil, fmt.Errorf("invalid email domain %q", part)
				}
			}
		}
		names[dom] = true
	}
	return names, nil
}
func AllowsEmail(email, allow, deny string) bool {
	pos := strings.LastIndexByte(email, '@')
	if pos <= 0 {
		return false
	}
	dom, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.ToLower(email[pos+1:]), "."))
	if err != nil || dom == "" {
		return false
	}
	a, err := DomainList(allow)
	if err != nil {
		return false
	}
	d, err := DomainList(deny)
	return err == nil && !d[dom] && (len(a) == 0 || a[dom])
}
