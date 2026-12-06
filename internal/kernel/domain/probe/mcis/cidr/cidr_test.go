package cidr

import (
	mrand "math/rand"
	"net/netip"
	"strings"
	"testing"
)

func TestParseCIDRsSplitPrefixAndRandomAddr(t *testing.T) {
	prefixes, err := ReadCIDRs(strings.NewReader("# comment\n104.16.0.5/24 # inline\n2606:4700::1/64\n"))
	if err != nil {
		t.Fatalf("ReadCIDRs returned error: %v", err)
	}
	if len(prefixes) != 2 || prefixes[0].String() != "104.16.0.0/24" || prefixes[1].String() != "2606:4700::/64" {
		t.Fatalf("prefixes = %#v", prefixes)
	}

	parts, err := SplitPrefix(netip.MustParsePrefix("104.16.0.0/16"), 2)
	if err != nil || len(parts) != 4 || parts[0].Bits() != 18 {
		t.Fatalf("SplitPrefix = %#v, err=%v", parts, err)
	}

	rng := mrand.New(mrand.NewSource(42))
	for _, prefix := range prefixes {
		addr := RandomAddr(prefix, rng)
		if !prefix.Contains(addr) {
			t.Fatalf("RandomAddr(%s) = %s outside prefix", prefix, addr)
		}
	}
}
