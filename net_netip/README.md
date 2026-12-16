# net_netip

IP addresses, CIDR prefixes and `ip:port` pairs as small value types with `net/netip` (no network access needed).

- `netip.Addr` is comparable: use `==` and map keys. `net.IP` is a `[]byte` with 4-byte and 16-byte forms of the same IPv4 address.
- `ParseAddr` is strict (no leading zeros, no `/bits`, no host names); `MustParseAddr` panics; the zero `Addr` is invalid.
- IPv4, IPv6 and IPv4-mapped IPv6 (`::ffff:1.2.3.4`) are different values: call `Unmap` before comparing or matching.
- IPv6 zones (`fe80::1%eth0`) are part of the value; `WithZone("")` drops them.
- `Compare`/`Less` sort numerically (IPv4 before IPv6) and work with `slices.SortFunc`.
- `Prefix`: `Contains`, `Masked`, `Bits`, `Overlaps`; `10.1.2.3/8` parses but is not equal to its `Masked()` form.
- `AddrPort` requires brackets for IPv6; `Next`/`Prev` walk addresses; `AddrFromSlice` of a 16-byte `net.IP` gives a 4in6 address.
- Use case: an allowlist of CIDR blocks checked against `RemoteAddr`.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
