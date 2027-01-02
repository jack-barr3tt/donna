package tools

import (
	"sort"
	"strings"
	"unicode"

	"github.com/jack-barr3tt/donna/shared/words"
)

const (
	relevantNameWeight        = 4
	relevantServerWeight      = 2
	relevantDescriptionWeight = 2
	relevantNoteWeight        = 1
	relevantMinScore          = 2
	catalogueServer           = "catalogue"
	catalogueDescribe         = "describe"
)

// Relevant returns up to limit tools whose names, notes or descriptions share
// words with query. catalogue.describe is omitted because the prompt already
// includes its schema.
func Relevant(query string, listed []Tool, limit int) []Tool {
	queryTokens := rankTokens(query)
	if len(queryTokens) == 0 || limit <= 0 || len(listed) == 0 {
		return nil
	}

	type scored struct {
		tool  Tool
		score int
	}

	ranked := make([]scored, 0, len(listed))

	for _, tool := range listed {
		if tool.Server == catalogueServer && tool.Name == catalogueDescribe {
			continue
		}

		score := toolScore(queryTokens, tool)
		if score < relevantMinScore {
			continue
		}

		ranked = append(ranked, scored{tool: tool, score: score})
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}

		if ranked[i].tool.Server != ranked[j].tool.Server {
			return ranked[i].tool.Server < ranked[j].tool.Server
		}

		return ranked[i].tool.Name < ranked[j].tool.Name
	})

	if len(ranked) > limit {
		ranked = ranked[:limit]
	}

	out := make([]Tool, len(ranked))
	for i, item := range ranked {
		out[i] = item.tool
	}

	return out
}

func toolScore(queryTokens []string, tool Tool) int {
	name := tokenSet(rankTokens(tool.Name))
	server := tokenSet(rankTokens(tool.Server))
	description := tokenSet(rankTokens(tool.Description))
	note := tokenSet(rankTokens(tool.Note))

	score := 0

	for _, token := range queryTokens {
		if name[token] {
			score += relevantNameWeight
		}

		if server[token] {
			score += relevantServerWeight
		}

		if description[token] {
			score += relevantDescriptionWeight
		}

		if note[token] {
			score += relevantNoteWeight
		}
	}

	return score
}

func rankTokens(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})

	out := make([]string, 0, len(fields))
	seen := map[string]bool{}

	for _, field := range fields {
		if len(field) < 3 || skipRankWord(field) || seen[field] {
			continue
		}

		seen[field] = true
		out = append(out, field)

		if strings.HasSuffix(field, "s") && len(field) > 3 {
			stem := strings.TrimSuffix(field, "s")
			if !seen[stem] && !skipRankWord(stem) {
				seen[stem] = true
				out = append(out, stem)
			}
		}
	}

	return out
}

func tokenSet(tokens []string) map[string]bool {
	out := make(map[string]bool, len(tokens))
	for _, token := range tokens {
		out[token] = true
	}

	return out
}

func skipRankWord(word string) bool {
	return words.Stopword(word) || rankSkip[word]
}

var rankSkip = map[string]bool{
	"add": true, "need": true, "please": true,
}
