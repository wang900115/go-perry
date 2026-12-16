// net_netip: IP addresses as small comparable values with net/netip.
//
// Everything here is pure parsing and arithmetic: no sockets, no DNS,
// so the output is the same on every OS and every run.
package main

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
)

func main() {
	valueVsSlice()
	parsing()
	v4v6()
	zones()
	sorting()
	classification()
	prefixes()
	addrPorts()
	iteration()
	fromNetIP()
	allowlist()
}

// 1. netip.Addr is a comparable value; net.IP is a byte slice.
func valueVsSlice() {
	fmt.Println("== 1. netip.Addr vs net.IP ==")

	a := netip.MustParseAddr("192.0.2.1")
	b := netip.MustParseAddr("192.0.2.1")
	fmt.Printf("netip: a == b -> %v\n", a == b)

	seen := map[netip.Addr]int{}
	for _, s := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.1"} {
		seen[netip.MustParseAddr(s)]++
	}
	fmt.Printf("netip as map key: %d distinct, 192.0.2.1 seen %d times\n",
		len(seen), seen[a])

	// net.IP is []byte: == does not compile, and the same IPv4 address
	// can be stored in a 4-byte or a 16-byte form.
	ip16 := net.ParseIP("192.0.2.1")
	ip4 := ip16.To4()
	fmt.Printf("net.ParseIP len=%d, To4 len=%d\n", len(ip16), len(ip4))
	fmt.Printf("string(ip16) == string(ip4) -> %v, ip16.Equal(ip4) -> %v\n",
		string(ip16) == string(ip4), ip16.Equal(ip4))
	fmt.Println()
}

// 2. ParseAddr returns errors; MustParseAddr panics (constants and tests only).
func parsing() {
	fmt.Println("== 2. ParseAddr errors ==")
	for _, s := range []string{
		"10.0.0.1",
		"2001:db8::1",
		"256.0.0.1",
		"10.0.0.01",
		"10.0.0.1/24",
		"example.com",
		"",
	} {
		a, err := netip.ParseAddr(s)
		if err != nil {
			fmt.Printf("%-14q error: %v\n", s, err)
			continue
		}
		fmt.Printf("%-14q ok: %v\n", s, a)
	}

	var zero netip.Addr
	fmt.Printf("zero Addr: IsValid=%v String=%q\n", zero.IsValid(), zero.String())

	func() {
		defer func() { fmt.Printf("MustParseAddr panics: %v\n", recover()) }()
		netip.MustParseAddr("not-an-ip")
	}()
	fmt.Println()
}

// 3. IPv4, IPv6 and IPv4-mapped IPv6 are three different things.
func v4v6() {
	fmt.Println("== 3. IPv4, IPv6, IPv4-mapped IPv6 ==")
	for _, s := range []string{"1.2.3.4", "::ffff:1.2.3.4", "2001:db8::1"} {
		a := netip.MustParseAddr(s)
		fmt.Printf("%-15s Is4=%-5v Is6=%-5v Is4In6=%-5v BitLen=%d\n",
			s, a.Is4(), a.Is6(), a.Is4In6(), a.BitLen())
	}

	v4 := netip.MustParseAddr("1.2.3.4")
	mapped := netip.MustParseAddr("::ffff:1.2.3.4")
	fmt.Printf("mapped == v4 -> %v\n", mapped == v4)
	fmt.Printf("mapped.Unmap() = %v, == v4 -> %v\n", mapped.Unmap(), mapped.Unmap() == v4)
	fmt.Printf("v4.As4() = %v, v4.As16() = %v\n", v4.As4(), v4.As16())
	fmt.Println()
}

// 4. IPv6 zones (scope IDs) are part of the value.
func zones() {
	fmt.Println("== 4. zones ==")
	z := netip.MustParseAddr("fe80::1%eth0")
	noZone := z.WithZone("")
	fmt.Printf("addr=%v zone=%q IsLinkLocalUnicast=%v\n", z, z.Zone(), z.IsLinkLocalUnicast())
	fmt.Printf("z == WithZone(\"\") -> %v (%v)\n", z == noZone, noZone)
	fmt.Printf("WithZone on IPv4 is ignored: %v\n",
		netip.MustParseAddr("10.0.0.1").WithZone("eth0"))
	_, err := netip.ParseAddr("10.0.0.1%eth0")
	fmt.Printf("ParseAddr(\"10.0.0.1%%eth0\"): %v\n", err)
	fmt.Println()
}

// 5. Compare/Less: IPv4 sorts before IPv6, then numeric order.
func sorting() {
	fmt.Println("== 5. Compare and sorting ==")
	var addrs []netip.Addr
	for _, s := range []string{
		"10.0.0.10", "2001:db8::1", "10.0.0.9", "::ffff:10.0.0.1", "9.255.255.255", "::1",
	} {
		addrs = append(addrs, netip.MustParseAddr(s))
	}
	slices.SortFunc(addrs, netip.Addr.Compare)
	fmt.Println("sorted:", addrs)

	a, b := netip.MustParseAddr("10.0.0.9"), netip.MustParseAddr("10.0.0.10")
	fmt.Printf("10.0.0.9 < 10.0.0.10 -> %v (as strings: %v)\n",
		a.Less(b), a.String() < b.String())
	fmt.Println()
}

// 6. Classification helpers.
func classification() {
	fmt.Println("== 6. classification ==")
	fmt.Println("addr             loop  priv  glob  llu   mcast unspec")
	for _, s := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "8.8.8.8",
		"169.254.1.1", "224.0.0.1", "0.0.0.0", "::1", "fd00::1", "fe80::1", "2001:db8::1",
	} {
		a := netip.MustParseAddr(s)
		fmt.Printf("%-16s %-5v %-5v %-5v %-5v %-5v %v\n", s,
			a.IsLoopback(), a.IsPrivate(), a.IsGlobalUnicast(),
			a.IsLinkLocalUnicast(), a.IsMulticast(), a.IsUnspecified())
	}
	fmt.Println()
}

// 7. netip.Prefix: CIDR blocks.
func prefixes() {
	fmt.Println("== 7. Prefix ==")
	p := netip.MustParsePrefix("10.0.0.0/8")
	fmt.Printf("%v: Addr=%v Bits=%d Contains(10.200.1.1)=%v Contains(11.0.0.1)=%v\n",
		p, p.Addr(), p.Bits(),
		p.Contains(netip.MustParseAddr("10.200.1.1")),
		p.Contains(netip.MustParseAddr("11.0.0.1")))

	// A non-canonical prefix keeps its host bits.
	nc := netip.MustParsePrefix("10.1.2.3/8")
	fmt.Printf("%v: Masked=%v, == Masked -> %v, Contains(10.9.9.9)=%v\n",
		nc, nc.Masked(), nc == nc.Masked(), nc.Contains(netip.MustParseAddr("10.9.9.9")))

	pairs := [][2]string{
		{"10.0.0.0/8", "10.20.0.0/16"},
		{"10.0.0.0/16", "10.1.0.0/16"},
		{"192.168.0.0/16", "192.168.255.0/24"},
	}
	for _, pr := range pairs {
		a, b := netip.MustParsePrefix(pr[0]), netip.MustParsePrefix(pr[1])
		fmt.Printf("%v Overlaps %v -> %v\n", a, b, a.Overlaps(b))
	}

	// Building a prefix from an address.
	pp, _ := netip.MustParseAddr("2001:db8:abcd:12::1").Prefix(48)
	fmt.Printf("2001:db8:abcd:12::1 .Prefix(48) = %v\n", pp)

	for _, s := range []string{"10.0.0.0/33", "10.0.0.0", "2001:db8::/129"} {
		_, err := netip.ParsePrefix(s)
		fmt.Printf("ParsePrefix(%q): %v\n", s, err)
	}

	// Contains does not unmap: a 4in6 address is not in an IPv4 prefix.
	m := netip.MustParseAddr("::ffff:10.1.1.1")
	fmt.Printf("10.0.0.0/8 Contains(::ffff:10.1.1.1)=%v, after Unmap=%v\n",
		p.Contains(m), p.Contains(m.Unmap()))
	fmt.Println()
}

// 8. AddrPort: address + port, with IPv6 brackets.
func addrPorts() {
	fmt.Println("== 8. AddrPort ==")
	for _, s := range []string{"192.0.2.1:8080", "[2001:db8::1]:443", "2001:db8::1:443", "192.0.2.1"} {
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			fmt.Printf("%-20q error: %v\n", s, err)
			continue
		}
		fmt.Printf("%-20q addr=%v port=%d\n", s, ap.Addr(), ap.Port())
	}
	ap := netip.AddrPortFrom(netip.MustParseAddr("2001:db8::2"), 53)
	fmt.Printf("AddrPortFrom: %v\n", ap)
	fmt.Println()
}

// 9. Next/Prev walk addresses; the zero Addr marks the end.
func iteration() {
	fmt.Println("== 9. Next / Prev ==")
	p := netip.MustParsePrefix("192.168.10.0/30")
	var all []netip.Addr
	for a := p.Addr(); p.Contains(a); a = a.Next() {
		all = append(all, a)
	}
	fmt.Printf("%v: %v\n", p, all)
	fmt.Printf("192.168.10.0 Prev = %v\n", p.Addr().Prev())

	last := netip.MustParseAddr("255.255.255.255")
	fmt.Printf("255.255.255.255 Next = %v (IsValid=%v)\n", last.Next(), last.Next().IsValid())
	fmt.Println()
}

// 10. Converting between net.IP and netip.Addr.
func fromNetIP() {
	fmt.Println("== 10. net.IP <-> netip.Addr ==")
	ip := net.ParseIP("192.0.2.7") // 16-byte form
	a, ok := netip.AddrFromSlice(ip)
	fmt.Printf("AddrFromSlice(16-byte) = %v ok=%v Is4=%v Is4In6=%v\n", a, ok, a.Is4(), a.Is4In6())
	fmt.Printf("after Unmap = %v Is4=%v\n", a.Unmap(), a.Unmap().Is4())

	b, ok := netip.AddrFromSlice(ip.To4())
	fmt.Printf("AddrFromSlice(4-byte)  = %v ok=%v Is4=%v\n", b, ok, b.Is4())

	_, ok = netip.AddrFromSlice([]byte{1, 2, 3})
	fmt.Printf("AddrFromSlice(3 bytes) ok=%v\n", ok)

	back := net.IP(a.Unmap().AsSlice())
	fmt.Printf("AsSlice: net.IP %v len=%d\n", back, len(back))

	// net.IPNet -> netip.Prefix
	_, ipnet, _ := net.ParseCIDR("198.51.100.0/24")
	ones, _ := ipnet.Mask.Size()
	na, _ := netip.AddrFromSlice(ipnet.IP)
	fmt.Printf("net.IPNet %v -> netip.Prefix %v\n", ipnet, netip.PrefixFrom(na.Unmap(), ones))
	fmt.Println()
}

// 11. A small allowlist check, e.g. for an admin endpoint.
func allowlist() {
	fmt.Println("== 11. allowlist ==")
	var allowed []netip.Prefix
	for _, s := range []string{"10.0.0.0/8", "192.168.1.0/24", "2001:db8:1::/48"} {
		allowed = append(allowed, netip.MustParsePrefix(s))
	}

	isAllowed := func(remote string) (bool, error) {
		ap, err := netip.ParseAddrPort(remote) // like http.Request.RemoteAddr
		if err != nil {
			return false, err
		}
		ip := ap.Addr().Unmap().WithZone("")
		for _, p := range allowed {
			if p.Contains(ip) {
				return true, nil
			}
		}
		return false, nil
	}

	for _, remote := range []string{
		"10.20.30.40:5555",
		"[::ffff:192.168.1.9]:443",
		"192.168.2.1:443",
		"[2001:db8:1:ff::7]:8443",
		"[fe80::1%eth0]:22",
		"not-an-addr",
	} {
		ok, err := isAllowed(remote)
		if err != nil {
			fmt.Printf("%-26s error: %v\n", remote, err)
			continue
		}
		fmt.Printf("%-26s allowed=%v\n", remote, ok)
	}
}
