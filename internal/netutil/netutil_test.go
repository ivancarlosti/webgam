package netutil

import (
	"net/netip"
	"testing"
)

func TestParseAcceptsAddressesAndRanges(t *testing.T) {
	set, err := ParseString("203.0.113.0/24, 2001:db8::/32 198.51.100.7;::1")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	if len(set) != 4 {
		t.Fatalf("expected 4 prefixes, got %d (%v)", len(set), set)
	}
	want := []string{"203.0.113.0/24", "2001:db8::/32", "198.51.100.7/32", "::1/128"}
	for i, prefix := range set {
		if prefix.String() != want[i] {
			t.Errorf("prefix %d = %s, want %s", i, prefix, want[i])
		}
	}
}

func TestParseAcceptsBareIPv6Addresses(t *testing.T) {
	set, err := ParseString("2001:db8::7")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	if len(set) != 1 || set[0].String() != "2001:db8::7/128" {
		t.Fatalf("a bare IPv6 address must become a single-host range, got %v", set)
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	for _, input := range []string{"not-an-ip", "10.0.0.0/33", "2001:db8::/129", "::ffff:10.0.0.0/104"} {
		if _, err := ParseString(input); err == nil {
			t.Errorf("expected %q to be rejected", input)
		}
	}
}

func TestAllowsEmptySetAllowsEverything(t *testing.T) {
	var set Set
	if !set.Allows(netip.MustParseAddr("192.0.2.1")) {
		t.Fatal("an empty set must allow every address")
	}
	if set.Allows(netip.Addr{}) {
		t.Fatal("an invalid address must never be allowed")
	}
}

func TestAllowsIPv4AndIPv6(t *testing.T) {
	set, err := ParseString("10.0.0.0/8,2001:db8::/32")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	cases := []struct {
		addr string
		want bool
	}{
		{"10.1.2.3", true},
		{"11.1.2.3", false},
		{"2001:db8::5", true},
		{"2001:db9::5", false},
		{"::1", false},
	}
	for _, tc := range cases {
		addr := netip.MustParseAddr(tc.addr)
		if got := set.Allows(addr); got != tc.want {
			t.Errorf("Allows(%s) = %v, want %v", tc.addr, got, tc.want)
		}
	}
}

func TestAllowsUnmapsIPv4MappedAddresses(t *testing.T) {
	set, err := ParseString("203.0.113.0/24")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	mapped := netip.MustParseAddr("::ffff:203.0.113.7")
	if !set.Allows(mapped) {
		t.Fatal("an IPv4-mapped address must match the equivalent IPv4 range")
	}
}

func TestParseAddrAcceptsHostPort(t *testing.T) {
	cases := map[string]string{
		"192.0.2.5:443":       "192.0.2.5",
		"[2001:db8::1]:80":    "2001:db8::1",
		"2001:db8::1":         "2001:db8::1",
		"::ffff:198.51.100.9": "198.51.100.9",
	}
	for raw, want := range cases {
		addr, ok := ParseAddr(raw)
		if !ok {
			t.Fatalf("ParseAddr(%q) failed", raw)
		}
		if addr.String() != want {
			t.Errorf("ParseAddr(%q) = %s, want %s", raw, addr, want)
		}
	}
	if _, ok := ParseAddr(""); ok {
		t.Error("an empty address must not parse")
	}
}
