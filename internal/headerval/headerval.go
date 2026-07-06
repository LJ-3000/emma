// Package headerval provides validation for raw HTTP response header lines.
package headerval

import (
	"fmt"
	"strings"
)

// hopByHopHeaders lists headers that must not be configured on mock responses.
var hopByHopHeaders = map[string]bool{
	"connection":        true,
	"transfer-encoding": true,
	"content-length":    true,
	"keep-alive":        true,
	"proxy-authenticate": true,
	"proxy-authorization": true,
	"te":                 true,
	"trailer":            true,
	"upgrade":            true,
}

// ValidateResponseHeaders validates raw response header lines.
// Each line must be in "Name: Value" format. Unsafe/hop-by-hop headers are rejected.
// Returns an error describing all issues found.
func ValidateResponseHeaders(raw string) error {
	if raw == "" {
		return nil
	}

	lines := strings.Split(raw, "\n")
	var errs []string

	for i, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}

		colonIdx := strings.IndexByte(line, ':')
		if colonIdx <= 0 {
			errs = append(errs, fmt.Sprintf("line %d: malformed header line (missing colon or empty name)", i+1))
			continue
		}

		name := strings.TrimSpace(line[:colonIdx])
		if name == "" {
			errs = append(errs, fmt.Sprintf("line %d: empty header name", i+1))
			continue
		}

		// Validate header name characters (RFC 7230)
		for _, c := range name {
			if !isTokenChar(c) {
				errs = append(errs, fmt.Sprintf("line %d: invalid character in header name %q", i+1, name))
				break
			}
		}

		if hopByHopHeaders[strings.ToLower(name)] {
			errs = append(errs, fmt.Sprintf("line %d: unsafe or hop-by-hop header %q is not allowed", i+1, name))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("invalid response headers: %s", strings.Join(errs, "; "))
	}
	return nil
}

// ParseHeaders parses raw header lines into name-value pairs.
func ParseHeaders(raw string) [][2]string {
	if raw == "" {
		return nil
	}

	lines := strings.Split(raw, "\n")
	var result [][2]string

	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		colonIdx := strings.IndexByte(line, ':')
		if colonIdx <= 0 {
			continue
		}
		name := strings.TrimSpace(line[:colonIdx])
		value := strings.TrimSpace(line[colonIdx+1:])
		result = append(result, [2]string{name, value})
	}
	return result
}

// isTokenChar returns true for characters allowed in HTTP token (RFC 7230 section 3.2.6).
func isTokenChar(c rune) bool {
	if c >= 'a' && c <= 'z' {
		return true
	}
	if c >= 'A' && c <= 'Z' {
		return true
	}
	if c >= '0' && c <= '9' {
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}
