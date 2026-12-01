// Package netutil parses and matches the IPv4/IPv6 ranges used by the per-token
// API allow-lists and by TRUSTED_PROXIES. Addresses are normalised with Unmap so
// a caller that reaches the server through a dual-stack socket as
// ::ffff:203.0.113.7 still matches an IPv4 rule such as 203.0.113.0/24.
package netutil

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// Set is a list of CIDR prefixes. An empty set accepts every address.
type Set []netip.Prefix

// Split breaks a raw list on commas, semicolons or whitespace.
func Split(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ',', ';', '\n', '\r', '\t', ' ':
			return true
		default:
			return false
		}
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if trimmed := strings.TrimSpace(field); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// Parse converts entries into prefixes. A bare address becomes a single-host
// range (/32 for IPv4, /128 for IPv6).
func Parse(entries []string) (Set, error) {
	set := make(Set, 0, len(entries))
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			prefix, err := netip.ParsePrefix(entry)
			if err != nil {
				return nil, fmt.Errorf("%q is not a valid CIDR range", entry)
			}
			if prefix.Addr().Is4In6() {
				return nil, fmt.Errorf("%q is an IPv4-mapped IPv6 range; write it as IPv4", entry)
			}
			set = append(set, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(entry)
		if err != nil {
			return nil, fmt.Errorf("%q is not a valid IP address or CIDR range", entry)
		}
		addr = addr.Unmap()
		set = append(set, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return set, nil
}

// ParseString is Parse over a raw comma/space separated string.
func ParseString(raw string) (Set, error) {
	return Parse(Split(raw))
}

// Allows reports whether addr is inside the set. An empty set allows every
// address, but never an invalid one: the caller passes the peer address and an
// unparsable value must fail closed.
func (s Set) Allows(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	if len(s) == 0 {
		return true
	}
	addr = addr.Unmap()
	for _, prefix := range s {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// Strings renders the set back into the canonical CIDR notation.
func (s Set) Strings() []string {
	out := make([]string, 0, len(s))
	for _, prefix := range s {
		out = append(out, prefix.String())
	}
	return out
}

// ParseAddr parses an address, accepting a trailing zone and surrounding
// brackets. It returns the unmapped address.
func ParseAddr(raw string) (netip.Addr, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return netip.Addr{}, false
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	raw = strings.Trim(raw, "[]")
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}
