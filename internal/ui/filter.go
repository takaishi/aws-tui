package ui

import (
	"strings"
	"unicode"

	"github.com/sahilm/fuzzy"
)

// matchNames filters names by query, fzf-style: a query starting with "'"
// matches names that contain the rest as a substring (case-insensitive),
// in their original order; any other query fuzzy-matches, best first. An
// empty query (or a lone "'") matches everything.
func matchNames(query string, names []string) []listItem {
	query = strings.TrimSpace(query)
	var out []listItem
	if term, ok := strings.CutPrefix(query, "'"); ok && term != "" {
		for i, name := range names {
			if start, end, ok := findFold(name, term); ok {
				runes := make([]int, 0, end-start)
				for r := start; r < end; r++ {
					runes = append(runes, r)
				}
				out = append(out, listItem{itemIndex: i, matchedRunes: runes})
			}
		}
		return out
	}
	if query == "" || query == "'" {
		for i := range names {
			out = append(out, listItem{itemIndex: i})
		}
		return out
	}
	for _, match := range fuzzy.Find(query, names) {
		out = append(out, listItem{itemIndex: match.Index, matchedRunes: match.MatchedIndexes})
	}
	return out
}

// findFold returns the rune range [start, end) of the first
// case-insensitive occurrence of term in s.
func findFold(s, term string) (int, int, bool) {
	sr, tr := []rune(s), []rune(term)
	for i := 0; i+len(tr) <= len(sr); i++ {
		match := true
		for j, r := range tr {
			if unicode.ToLower(sr[i+j]) != unicode.ToLower(r) {
				match = false
				break
			}
		}
		if match {
			return i, i + len(tr), true
		}
	}
	return 0, 0, false
}
