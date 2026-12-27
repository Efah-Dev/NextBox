package store

import (
	"strings"
	"unicode"
)

// How a subscription update tells that a node with another name and another
// server is still the node the user knew (ReplaceGroupProfilesExcept).

// alikeNames reports whether two node names read as one node's: most of the
// letters of the shorter one are in the other, in their order ("香港 01" and
// "香港 01 IEPL", "Tokyo" and "JP Tokyo 1x"; not "美国" and "英国").
func alikeNames(a, b string) bool {
	x, y := nameLetters(a), nameLetters(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) < 2 {
		return false
	}
	// longest common subsequence
	prev, cur := make([]int, len(y)+1), make([]int, len(y)+1)
	for i := range x {
		for j := range y {
			switch {
			case x[i] == y[j]:
				cur[j+1] = prev[j] + 1
			case cur[j] > prev[j+1]:
				cur[j+1] = cur[j]
			default:
				cur[j+1] = prev[j+1]
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(y)]*4 >= len(x)*3
}

func nameLetters(s string) []rune {
	var out []rune
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) {
			out = append(out, r)
		}
	}
	return out
}

// sameNumber reports whether two node names carry the same number: the first
// one in each ("HK 03" and "HK 03 2x", not "HK 03" and "HK 13"), or none in
// either. Airports tell their nodes apart by it.
func sameNumber(a, b string) bool {
	return firstNumber(a) == firstNumber(b)
}

func firstNumber(s string) string {
	start := strings.IndexFunc(s, func(r rune) bool { return r >= '0' && r <= '9' })
	if start < 0 {
		return ""
	}
	end := start
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if n := strings.TrimLeft(s[start:end], "0"); n != "" {
		return n
	}
	return "0"
}
