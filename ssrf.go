package main

import (
	"net"
	"net/url"
	"strings"
)

// isPrivateIP reports whether ip is private/loopback/link-local/reserved.
// Ported faithfully from the original isPrivateIp() in index.js.
func isPrivateIP(ip net.IP) bool {
	// IPv4 (To4 also unwraps IPv4-mapped IPv6 like ::ffff:1.2.3.4).
	if ip4 := ip.To4(); ip4 != nil {
		a, b, c := ip4[0], ip4[1], ip4[2]
		switch {
		case a == 0: // 0.0.0.0/8
			return true
		case a == 10: // 10/8
			return true
		case a == 127: // 127/8 loopback
			return true
		case a == 169 && b == 254: // 169.254/16 link-local
			return true
		case a == 172 && b >= 16 && b <= 31: // 172.16/12
			return true
		case a == 192 && b == 168: // 192.168/16
			return true
		case a == 100 && b >= 64 && b <= 127: // 100.64/10 CGNAT
			return true
		case a == 192 && b == 0 && c == 0: // 192.0.0/24
			return true
		case a == 198 && b >= 18 && b <= 19: // 198.18/15 benchmark
			return true
		case a >= 224: // multicast / reserved
			return true
		}
		return false
	}

	// IPv6
	s := strings.ToLower(ip.String())
	switch {
	case s == "::1": // loopback
		return true
	case strings.HasPrefix(s, "fe80"): // link-local
		return true
	case strings.HasPrefix(s, "fc"), strings.HasPrefix(s, "fd"): // ULA
		return true
	case s == "::":
		return true
	}
	return false
}

// isValidURL reproduces the original async SSRF check: parse, require
// http/https, resolve DNS, and reject if ANY resolved address is private.
func isValidURL(rawurl string) bool {
	parsed, err := url.Parse(rawurl)
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	hostname := strings.ToLower(parsed.Hostname())
	if hostname == "" || hostname == "localhost" {
		return false
	}
	addresses, err := net.LookupHost(hostname)
	if err != nil || len(addresses) == 0 {
		return false
	}
	for _, addr := range addresses {
		ip := net.ParseIP(strings.Trim(addr, "[]"))
		if ip == nil || isPrivateIP(ip) {
			return false
		}
	}
	return true
}
