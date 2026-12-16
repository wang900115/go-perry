# net/netip: IP Addresses as Small Comparable Values

> Go version used: `go1.26.3`. `net/netip` was added in Go 1.18; the example also uses `slices` (Go 1.21+).

## Why learn this

IP addresses show up in many places that have nothing to do with opening sockets:

- Allowlists/denylists for admin endpoints, rate limiting and audit logs keyed by client IP
- Parsing `RemoteAddr`, `X-Forwarded-For` values and config files with CIDR ranges
- Firewall-like rules, IP address management, deduplicating or sorting addresses

The older `net.IP` type is a `[]byte`: it cannot be compared with `==`, cannot be a map key, and the same IPv4 address can be stored in 4 or 16 bytes.
`net/netip` provides value types (`Addr`, `Prefix`, `AddrPort`) that are small, immutable, comparable and allocation-free to pass around.
This topic is about addresses only; for parsing URLs see `net/url`.

Docs: https://pkg.go.dev/net/netip

## Core concepts

### 1. `netip.Addr` is a value, `net.IP` is a slice

- `Addr` supports `==` and can be a map key. Two `Addr` values from parsing the same text are equal.
- `net.IP` is `[]byte`. `net.ParseIP("192.0.2.1")` returns the **16-byte** form, `To4()` the 4-byte form; the bytes differ, so `string(a) == string(b)` is false while `a.Equal(b)` is true. Code that uses `string(ip)` as a map key gets this wrong.
- The zero `Addr` is **invalid** (`IsValid() == false`, prints `invalid IP`). It is used as the "no address" / "end of range" marker.

### 2. How `Addr` is represented

From `$(go env GOROOT)/src/net/netip/netip.go` (Go 1.26.3):

```go
type Addr struct {
	addr uint128                  // hi, lo uint64: the address as a big-endian 128-bit number
	z    unique.Handle[addrDetail] // which family, and the IPv6 zone
}

type addrDetail struct {
	isV6   bool
	zoneV6 string
}
```

- Every address is stored in 128 bits. **IPv4 is stored as its IPv4-mapped IPv6 form** (`::ffff:a.b.c.d`), and the `z` field says "this is IPv4". Operations become 64-bit arithmetic instead of byte loops.
- `z` is a `unique.Handle` (see the `unique` topic): three sentinels exist, the zero handle (invalid `Addr`), `z4 = unique.Make(addrDetail{})` (IPv4) and `z6noz = unique.Make(addrDetail{isV6: true})` (IPv6 without zone). A zone string is interned, so comparing two `Addr` values is still a pointer-sized comparison, not a string comparison.
- On 64-bit platforms `unsafe.Sizeof(netip.Addr{})` is 24 bytes; `Prefix` (an `Addr` + `uint8` bits) and `AddrPort` (an `Addr` + `uint16` port) are 32 bytes. No heap pointers to byte slices.

### 3. IPv4, IPv6, IPv4-mapped IPv6

- `Is4()` is true only for real IPv4. `::ffff:1.2.3.4` is an IPv6 address with `Is4In6() == true`, and it is **not equal** to `1.2.3.4`.
- `Unmap()` turns a 4in6 address into IPv4 and leaves everything else alone. Call it at the boundary (after `AddrFromSlice`, after parsing input from dual-stack sockets) before comparing, using map keys, or calling `Prefix.Contains`.
- `As4()`, `As16()` and `AsSlice()` convert to bytes.

### 4. Zones

- Link-local IPv6 addresses need a zone (interface): `fe80::1%eth0`. The zone is part of the value, so `fe80::1%eth0 != fe80::1`.
- `Zone()` reads it, `WithZone("")` removes it. `WithZone` on an IPv4 address is a no-op, and `ParseAddr("10.0.0.1%eth0")` is an error.

### 5. Ordering and classification

- `Compare` sorts by family first (IPv4 before IPv6), then numerically, then by zone. It has the `func(a, b Addr) int` shape, so `slices.SortFunc(addrs, netip.Addr.Compare)` works directly. Sorting strings gives `10.0.0.10 < 10.0.0.9`.
- `IsLoopback`, `IsPrivate` (RFC 1918 and `fc00::/7`), `IsGlobalUnicast`, `IsLinkLocalUnicast`, `IsMulticast`, `IsUnspecified`, ... Note that `IsGlobalUnicast` is true for private addresses and for documentation ranges like `2001:db8::/32`: it is a structural check, not "routable on the internet".

### 6. `Prefix` and `AddrPort`

- `ParsePrefix("10.0.0.0/8")`; `Contains(addr)`, `Bits()`, `Addr()`, `Overlaps(other)`, and `addr.Prefix(bits)` to build one from an address.
- **Non-canonical prefixes are allowed**: `10.1.2.3/8` keeps its host bits. `Contains` ignores them, but `p != p.Masked()`. Call `Masked()` before storing prefixes or using them as map keys.
- `Contains` does not unmap: `10.0.0.0/8` does not contain `::ffff:10.1.1.1`. Zones are not allowed in `ParsePrefix`.
- `ParseAddrPort("[2001:db8::1]:443")`: IPv6 must be in brackets; `AddrPortFrom(addr, port)` builds one, and `String()` adds brackets back.
- `Next()`/`Prev()` step by one address and return the zero (invalid) `Addr` at the end of the address space.

## Example

`main.go` (run with `go run .`). Everything is parsing and arithmetic, with no network access, so the output is deterministic on every OS.

Expected output:

```text
== 1. netip.Addr vs net.IP ==
netip: a == b -> true
netip as map key: 2 distinct, 192.0.2.1 seen 2 times
net.ParseIP len=16, To4 len=4
string(ip16) == string(ip4) -> false, ip16.Equal(ip4) -> true

== 2. ParseAddr errors ==
"10.0.0.1"     ok: 10.0.0.1
"2001:db8::1"  ok: 2001:db8::1
"256.0.0.1"    error: ParseAddr("256.0.0.1"): IPv4 field has value >255
"10.0.0.01"    error: ParseAddr("10.0.0.01"): IPv4 field has octet with leading zero
"10.0.0.1/24"  error: ParseAddr("10.0.0.1/24"): unexpected character (at "/24")
"example.com"  error: ParseAddr("example.com"): unexpected character (at "example.com")
""             error: ParseAddr(""): unable to parse IP
zero Addr: IsValid=false String="invalid IP"
MustParseAddr panics: ParseAddr("not-an-ip"): unable to parse IP

== 3. IPv4, IPv6, IPv4-mapped IPv6 ==
1.2.3.4         Is4=true  Is6=false Is4In6=false BitLen=32
::ffff:1.2.3.4  Is4=false Is6=true  Is4In6=true  BitLen=128
2001:db8::1     Is4=false Is6=true  Is4In6=false BitLen=128
mapped == v4 -> false
mapped.Unmap() = 1.2.3.4, == v4 -> true
v4.As4() = [1 2 3 4], v4.As16() = [0 0 0 0 0 0 0 0 0 0 255 255 1 2 3 4]

== 4. zones ==
addr=fe80::1%eth0 zone="eth0" IsLinkLocalUnicast=true
z == WithZone("") -> false (fe80::1)
WithZone on IPv4 is ignored: 10.0.0.1
ParseAddr("10.0.0.1%eth0"): ParseAddr("10.0.0.1%eth0"): unexpected character (at "%eth0")

== 5. Compare and sorting ==
sorted: [9.255.255.255 10.0.0.9 10.0.0.10 ::1 ::ffff:10.0.0.1 2001:db8::1]
10.0.0.9 < 10.0.0.10 -> true (as strings: false)

== 6. classification ==
addr             loop  priv  glob  llu   mcast unspec
127.0.0.1        true  false false false false false
10.1.2.3         false true  true  false false false
172.16.0.1       false true  true  false false false
192.168.1.1      false true  true  false false false
8.8.8.8          false false true  false false false
169.254.1.1      false false false true  false false
224.0.0.1        false false false false true  false
0.0.0.0          false false false false false true
::1              true  false false false false false
fd00::1          false true  true  false false false
fe80::1          false false false true  false false
2001:db8::1      false false true  false false false

== 7. Prefix ==
10.0.0.0/8: Addr=10.0.0.0 Bits=8 Contains(10.200.1.1)=true Contains(11.0.0.1)=false
10.1.2.3/8: Masked=10.0.0.0/8, == Masked -> false, Contains(10.9.9.9)=true
10.0.0.0/8 Overlaps 10.20.0.0/16 -> true
10.0.0.0/16 Overlaps 10.1.0.0/16 -> false
192.168.0.0/16 Overlaps 192.168.255.0/24 -> true
2001:db8:abcd:12::1 .Prefix(48) = 2001:db8:abcd::/48
ParsePrefix("10.0.0.0/33"): netip.ParsePrefix("10.0.0.0/33"): prefix length out of range
ParsePrefix("10.0.0.0"): netip.ParsePrefix("10.0.0.0"): no '/'
ParsePrefix("2001:db8::/129"): netip.ParsePrefix("2001:db8::/129"): prefix length out of range
10.0.0.0/8 Contains(::ffff:10.1.1.1)=false, after Unmap=true

== 8. AddrPort ==
"192.0.2.1:8080"     addr=192.0.2.1 port=8080
"[2001:db8::1]:443"  addr=2001:db8::1 port=443
"2001:db8::1:443"    error: invalid ip:port "2001:db8::1:443", IPv6 addresses must be surrounded by square brackets
"192.0.2.1"          error: not an ip:port
AddrPortFrom: [2001:db8::2]:53

== 9. Next / Prev ==
192.168.10.0/30: [192.168.10.0 192.168.10.1 192.168.10.2 192.168.10.3]
192.168.10.0 Prev = 192.168.9.255
255.255.255.255 Next = invalid IP (IsValid=false)

== 10. net.IP <-> netip.Addr ==
AddrFromSlice(16-byte) = ::ffff:192.0.2.7 ok=true Is4=false Is4In6=true
after Unmap = 192.0.2.7 Is4=true
AddrFromSlice(4-byte)  = 192.0.2.7 ok=true Is4=true
AddrFromSlice(3 bytes) ok=false
AsSlice: net.IP 192.0.2.7 len=4
net.IPNet 198.51.100.0/24 -> netip.Prefix 198.51.100.0/24

== 11. allowlist ==
10.20.30.40:5555           allowed=true
[::ffff:192.168.1.9]:443   allowed=true
192.168.2.1:443            allowed=false
[2001:db8:1:ff::7]:8443    allowed=true
[fe80::1%eth0]:22          allowed=false
not-an-addr                error: not an ip:port
```

## Common pitfalls

1. **Comparing a 4in6 address with an IPv4 one.** `netip.AddrFromSlice(net.ParseIP("192.0.2.7"))` gives `::ffff:192.0.2.7` because `net.ParseIP` returns 16 bytes (section 10). It is not `==` to `192.0.2.7`, is a different map key, and is not contained in `192.0.2.0/24` (section 7).
   Call `Unmap()` on every address coming from `net.IP`, `net.Conn` or a dual-stack listener.
2. **Storing non-canonical prefixes.** `10.1.2.3/8` parses fine and `Contains` works, but it is not equal to `10.0.0.0/8`, so deduplication and map lookups fail. Normalize with `Masked()`.
3. **Using `String()` or `net.IP` as identity.** Sorting address strings gives `10.0.0.10` before `10.0.0.9`, and `string(netIP)` differs between the 4- and 16-byte forms. Use `Addr` values with `Compare` and as map keys instead.
4. (Bonus) **Forgetting the zone.** `fe80::1%eth0` and `fe80::1` are different values; the allowlist in section 11 drops the zone with `WithZone("")` before matching, which is only correct if your rules do not care about the interface.

## Exercise

Write a small IP rule engine, `type Rules struct{ ... }` with `func Parse(lines []string) (*Rules, error)` and `func (r *Rules) Decide(remoteAddr string) (allow bool, rule string)`:

- Each line is `allow <cidr>` or `deny <cidr>`, where `<cidr>` may also be a single address (treat it as `/32` or `/128`). Report the line number on parse errors.
- Normalize every prefix with `Masked()` and warn (do not fail) when a line was non-canonical, like `10.1.2.3/8`.
- The **most specific** matching prefix wins (largest `Bits()`); on a tie, `deny` wins. Default is deny.
- `remoteAddr` looks like `http.Request.RemoteAddr` (`ip:port`). Unmap IPv4-mapped addresses and drop zones before matching.
- Detect and report rules that are fully shadowed by a more specific rule set, using `Overlaps` and `Contains`.
- Bonus: produce a sorted, deduplicated list of all prefixes (sort by `Addr().Compare`, then by `Bits()`).

## References

- net/netip package: https://pkg.go.dev/net/netip
- netip.Addr: https://pkg.go.dev/net/netip#Addr
- netip.Prefix: https://pkg.go.dev/net/netip#Prefix
- netip.AddrPort: https://pkg.go.dev/net/netip#AddrPort
- net.IP: https://pkg.go.dev/net#IP
- unique package (used for the zone handle): https://pkg.go.dev/unique
- Go 1.18 release notes (net/netip): https://go.dev/doc/go1.18#netip
- Source: https://go.dev/src/net/netip/netip.go
