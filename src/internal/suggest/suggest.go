// Package suggest finds near misses in an ordered list of CLI names.
package suggest

import (
	"fmt"
	"unicode/utf8"
)

const (
	oneEdit              = 1
	twoEdits             = 2
	minLengthForTwoEdits = 6
)

// Distance returns the unrestricted, case-sensitive Damerau-Levenshtein
// distance in runes. Insertions, deletions, substitutions and adjacent swaps
// each cost one, including overlapping edits.
func Distance(a, b string) int {
	left, right := []rune(a), []rune(b)
	// Each cell holds the distance between two prefixes, including empty ones.
	distances := make([][]int, len(left)+1)
	for i := range distances {
		distances[i] = make([]int, len(right)+1)
		distances[i][0] = i
	}
	for j := range distances[0] {
		distances[0][j] = j
	}
	// Track one-based positions so zero marks a missing previous occurrence.
	lastRow := make(map[rune]int)
	for i, from := range left {
		lastMatchCol := 0
		for j, to := range right {
			swapRow, swapCol := lastRow[to], lastMatchCol
			cost := 1
			if from == to {
				cost = 0
				lastMatchCol = j + 1
			}
			best := min(distances[i][j+1]+1, distances[i+1][j]+1, distances[i][j]+cost)
			if swapRow > 0 && swapCol > 0 {
				// Delete intervening source runes, swap the pair, then insert
				// the intervening target runes.
				swap := distances[swapRow-1][swapCol-1] + (i - swapRow) + 1 + (j - swapCol)
				best = min(best, swap)
			}
			distances[i+1][j+1] = best
		}
		lastRow[from] = i + 1
	}
	return distances[len(left)][len(right)]
}

// Nearest returns the first candidate at the smallest positive distance from
// typed, within one edit (two for typed names of six or more runes).
func Nearest(typed string, candidates []string) (string, bool) {
	length := utf8.RuneCountInString(typed)
	limit := oneEdit
	if length >= minLengthForTwoEdits {
		limit = twoEdits
	}
	best, bestDistance := "", limit+1
	for _, candidate := range candidates {
		// Length difference is a lower bound on the number of edits.
		gap := length - utf8.RuneCountInString(candidate)
		if gap >= bestDistance || gap <= -bestDistance {
			continue
		}
		if distance := Distance(typed, candidate); distance > 0 && distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	return best, bestDistance <= limit
}

// Clause formats the suggestion that follows an unknown-name error.
func Clause(name string) string {
	return fmt.Sprintf("; did you mean %q?", name)
}
