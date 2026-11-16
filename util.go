package main

import (
	crand "crypto/rand"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	errorLineRe = regexp.MustCompile(`ERROR:\s*(.+)`)
	pathMaskRe  = regexp.MustCompile(`/[^\s'"]*/`)
)

// extractYtDlpError mirrors the original index.js helper: take the LAST
// "ERROR:" line, mask absolute paths, collapse whitespace, cap at 160 chars.
func extractYtDlpError(stderr string) *string {
	matches := errorLineRe.FindAllStringSubmatch(stderr, -1)
	if len(matches) == 0 {
		return nil
	}
	sanitized := pathMaskRe.ReplaceAllString(matches[len(matches)-1][1], "<path>")
	sanitized = strings.Join(strings.Fields(sanitized), " ")
	if sanitized == "" {
		return nil
	}
	runes := []rune(sanitized)
	if len(runes) > 160 {
		sanitized = string(runes[:157]) + "..."
	}
	return &sanitized
}

// encodePathComponent mirrors JavaScript's encodeURIComponent so download
// links look the same as before (unreserved: A-Z a-z 0-9 - _ . ! ~ * ' ( )).
func encodePathComponent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if isUnreserved(c) {
			b.WriteByte(c)
			i++
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		if size == 0 {
			size = 1
		}
		for _, by := range []byte(s[i : i+size]) {
			fmt.Fprintf(&b, "%%%02X", by)
		}
		i += size
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
		return true
	}
	switch c {
	case '-', '_', '.', '!', '~', '*', '\'', '(', ')':
		return true
	}
	return false
}

// clientIP reproduces Express `trust proxy = 1`: first X-Forwarded-For entry,
// falling back to the socket address. IPv4-mapped IPv6 forms are normalized.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return normalizeIP(first)
		}
	}
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	return normalizeIP(host)
}

func normalizeIP(s string) string {
	s = strings.Trim(s, "[]")
	if strings.HasPrefix(s, "::ffff:") {
		return strings.TrimPrefix(s, "::ffff:")
	}
	return s
}

// randSuffix returns n random base36 characters (like Math.random().toString(36)).
func randSuffix(n int) string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		for i := range b {
			b[i] = byte(i)
		}
	}
	out := make([]byte, n)
	for i, by := range b {
		out[i] = alphabet[int(by)%len(alphabet)]
	}
	return string(out)
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func strPtr(s string) *string { return &s }
