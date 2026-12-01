package engine

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

const maxDisplayLen = 256

// NormalizeTarget formats a blocked destination as bare host for ports 80/443,
// or host:port for any other positive port.
func NormalizeTarget(host string, port int) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || strings.HasPrefix(h, "-") {
		return ""
	}
	if port == 80 || port == 443 || port <= 0 {
		return h
	}
	return fmt.Sprintf("%s:%d", h, port)
}

// NeutralizeMarkup strips control characters, replaces angle brackets with
// lookalike guillemets so untrusted text cannot be parsed as HTML/Pango markup,
// and bounds length to maxDisplayLen runes.
func NeutralizeMarkup(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	count := 0
	for _, r := range s {
		if count >= maxDisplayLen {
			break
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		switch r {
		case '<':
			b.WriteRune('\u2039')
		case '>':
			b.WriteRune('\u203a')
		default:
			if unicode.IsPrint(r) {
				b.WriteRune(r)
			}
		}
		count++
	}
	return strings.TrimSpace(b.String())
}

// ResolveDisplayName picks the human-friendly VM label (alias, then folder basename, then name)
// and neutralizes any markup/control characters.
func ResolveDisplayName(alias, folder, name string) string {
	candidate := strings.TrimSpace(alias)
	if candidate == "" && folder != "" {
		candidate = filepath.Base(folder)
	}
	if candidate == "" || candidate == "." || candidate == "/" {
		candidate = name
	}
	return NeutralizeMarkup(candidate)
}
