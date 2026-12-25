// Package near finds what a misspelt name was most likely meant to be.
package near

import (
	"slices"
	"strings"
)

// To is the one of names that name is most likely a slip for: at most
// a letter in three wrong, left out, put in or changed with the one beside
// it. "" when none is that near.
func To(name string, names []string) string {
	w := []rune(strings.ToLower(strings.TrimSpace(name)))
	names = slices.Clone(names)
	slices.Sort(names)
	best, least := "", len(w)/3+1
	if len(w) < 3 {
		return ""
	}
	for _, n := range names {
		if d := slips(w, []rune(strings.ToLower(n))); d < least {
			best, least = n, d
		}
	}
	return best
}

// slips is how many letters are wrong between a and b: one put in, left out
// or changed is one, and so are two that have changed places.
func slips(a, b []rune) int {
	row := func() []int { return make([]int, len(b)+1) }
	before, prev, cur := row(), row(), row()
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], before[j-2]+1)
			}
		}
		before, prev, cur = prev, cur, before
	}
	return prev[len(b)]
}
