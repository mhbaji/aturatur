// Package textutil holds small pure text helpers used by search.
package textutil

import (
	"strings"
	"unicode/utf8"
)

// EscapeLike escapes %, _ and \ so user text can be used inside a SQL LIKE
// pattern together with "ESCAPE '\'".
func EscapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// Snippet returns about 2*radius characters of s around the first
// case-insensitive occurrence of q, with "…" marking cut ends and line breaks
// collapsed to spaces. It returns "" when q is not found.
func Snippet(s, q string, radius int) string {
	if q == "" {
		return ""
	}
	runes := []rune(s)
	lowerRunes := []rune(strings.ToLower(s))
	qRunes := []rune(strings.ToLower(q))
	// ToLower can change the rune count for a few exotic characters;
	// in that case fall back to a plain prefix so offsets never go wrong.
	if len(lowerRunes) != len(runes) {
		return prefix(runes, radius*2)
	}
	at := indexRunes(lowerRunes, qRunes)
	if at < 0 {
		return ""
	}
	start := at - radius
	if start < 0 {
		start = 0
	}
	end := at + len(qRunes) + radius
	if end > len(runes) {
		end = len(runes)
	}
	out := strings.Join(strings.Fields(string(runes[start:end])), " ")
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}

func prefix(r []rune, n int) string {
	if len(r) > n {
		return strings.Join(strings.Fields(string(r[:n])), " ") + "…"
	}
	return strings.Join(strings.Fields(string(r)), " ")
}

func indexRunes(hay, needle []rune) int {
	if len(needle) == 0 || len(needle) > len(hay) {
		return -1
	}
	for i := 0; i+len(needle) <= len(hay); i++ {
		match := true
		for j := range needle {
			if hay[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// RuneLen is utf8.RuneCountInString, exported for callers validating length.
func RuneLen(s string) int { return utf8.RuneCountInString(s) }
