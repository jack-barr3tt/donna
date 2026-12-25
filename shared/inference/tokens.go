package inference

import "unicode/utf8"

// TokenCount estimates tokens as one per four Unicode code points.
func TokenCount(s string) int {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return 0
	}

	return (n + 3) / 4
}
