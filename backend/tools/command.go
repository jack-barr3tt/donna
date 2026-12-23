package tools

import (
	"fmt"
	"strings"
	"unicode"
)

// splitCommand splits a stdio command line into argv, honouring quotes.
func splitCommand(command string) ([]string, error) {
	var (
		args []string
		b    strings.Builder
	)

	inQuote := rune(0)
	escaped := false
	flush := func() {
		if b.Len() == 0 {
			return
		}

		args = append(args, b.String())
		b.Reset()
	}

	for _, r := range command {
		switch {
		case escaped:
			b.WriteRune(r)

			escaped = false
		case r == '\\' && inQuote != '\'':
			escaped = true
		case inQuote != 0:
			if r == inQuote {
				inQuote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '"' || r == '\'':
			inQuote = r
		case unicode.IsSpace(r):
			flush()
		default:
			b.WriteRune(r)
		}
	}

	if escaped || inQuote != 0 {
		return nil, fmt.Errorf("unterminated quote in command")
	}

	flush()

	if len(args) == 0 {
		return nil, fmt.Errorf("command is empty")
	}

	return args, nil
}
