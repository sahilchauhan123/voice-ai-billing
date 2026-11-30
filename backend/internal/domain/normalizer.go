package domain

import (
	"fmt"
	"strings"
)

// NormalizeHinglish trims and lowercases raw input; language & numbers are handled by the LLM.
func NormalizeHinglish(input string) string {
	return strings.ToLower(strings.TrimSpace(input))
}

// NormalizeEntityName strips common honorifics and trims whitespace for entity matching.
func NormalizeEntityName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	for _, suf := range []string{" ji", " sahab", " bhai", "ji", "sahab", "bhai"} {
		s = strings.TrimSuffix(s, suf)
	}
	return strings.TrimSpace(s)
}

// MatchScore computes a 0..1 similarity score using Levenshtein distance.
func MatchScore(query, candidate string) float64 {
	q := NormalizeEntityName(query)
	c := NormalizeEntityName(candidate)
	if q == "" || c == "" {
		return 0
	}
	if q == c {
		return 1.0
	}
	if strings.Contains(c, q) || strings.Contains(q, c) {
		return 0.90
	}
	d := levenshtein(q, c)
	maxLen := len(q)
	if len(c) > maxLen {
		maxLen = len(c)
	}
	score := 1.0 - float64(d)/float64(maxLen)
	if score < 0 {
		return 0
	}
	return score
}

func levenshtein(a, b string) int {
	la, lb := len(a), len(b)
	dp := make([][]int, la+1)
	for i := range dp {
		dp[i] = make([]int, lb+1)
		dp[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		dp[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			min := dp[i-1][j] + 1
			if dp[i][j-1]+1 < min {
				min = dp[i][j-1] + 1
			}
			if dp[i-1][j-1]+cost < min {
				min = dp[i-1][j-1] + cost
			}
			dp[i][j] = min
		}
	}
	return dp[la][lb]
}

// FormatRupeesSpeech formats paise as a clean numeric rupee string.
func FormatRupeesSpeech(paise int64) string {
	r := paise / 100
	rem := paise % 100
	if rem == 0 {
		return fmt.Sprintf("₹%d", r)
	}
	return fmt.Sprintf("₹%d.%02d", r, rem)
}
