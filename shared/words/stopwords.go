// Package words holds shared English word lists used by cheap text matching.
package words

// Stopword reports whether word is a common English function word.
// word must already be lowercase.
func Stopword(word string) bool {
	return stopwords[word]
}

var stopwords = map[string]bool{
	"a": true, "about": true, "after": true, "again": true, "all": true, "also": true,
	"an": true, "and": true, "any": true, "are": true, "as": true, "at": true,
	"be": true, "because": true, "been": true, "before": true, "being": true,
	"but": true, "by": true, "can": true, "could": true, "did": true, "do": true,
	"does": true, "doing": true, "done": true, "for": true, "from": true,
	"had": true, "has": true, "have": true, "having": true, "he": true, "her": true,
	"here": true, "him": true, "his": true, "how": true, "i": true, "if": true,
	"in": true, "into": true, "is": true, "it": true, "its": true, "just": true,
	"me": true, "more": true, "most": true, "my": true, "no": true, "not": true,
	"of": true, "on": true, "or": true, "our": true, "out": true, "over": true,
	"she": true, "should": true, "so": true, "some": true, "than": true,
	"that": true, "the": true, "their": true, "them": true, "then": true,
	"there": true, "these": true, "they": true, "this": true, "those": true,
	"to": true, "too": true, "up": true, "us": true, "was": true, "we": true,
	"were": true, "what": true, "when": true, "where": true, "which": true,
	"who": true, "why": true, "will": true, "with": true, "would": true,
	"you": true, "your": true,
}
