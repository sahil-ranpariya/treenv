package cli

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// shown quotes a path that could break out of its line or hide part of itself on a terminal.
func shown(p string) string {
	if !utf8.ValidString(p) || strings.ContainsFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(p)
	}
	return p
}
