package agent

import (
	"unicode/utf8"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/tools"
)

const contextCutNote = "\n[cut to the context token limit]"

func fitThread(thread Thread, listed []tools.Tool, system string, maxTokens int) (string, error) {
	text, err := renderThread(thread, listed)
	if err != nil {
		return "", err
	}

	budget := maxTokens - inference.TokenCount(system)
	if budget < 1 {
		budget = 1
	}

	if inference.TokenCount(text) <= budget {
		return text, nil
	}

	fitted := thread
	if thread.Parent != nil {
		parent := *thread.Parent
		fitted.Parent = &parent
	}

	fitted.Messages = shrinkFirstUser(fitted.Messages, func(messages []Message) bool {
		fitted.Messages = messages

		rendered, renderErr := renderThread(fitted, listed)
		if renderErr != nil {
			err = renderErr
			return false
		}

		return inference.TokenCount(rendered) <= budget
	})

	if err != nil {
		return "", err
	}

	text, err = renderThread(fitted, listed)
	if err != nil {
		return "", err
	}

	if inference.TokenCount(text) <= budget {
		return text, nil
	}

	if fitted.Parent != nil {
		fitted.Parent.Messages = shrinkFirstUser(fitted.Parent.Messages, func(messages []Message) bool {
			fitted.Parent.Messages = messages

			rendered, renderErr := renderThread(fitted, listed)
			if renderErr != nil {
				err = renderErr
				return false
			}

			return inference.TokenCount(rendered) <= budget
		})

		if err != nil {
			return "", err
		}

		text, err = renderThread(fitted, listed)
		if err != nil {
			return "", err
		}
	}

	if inference.TokenCount(text) <= budget {
		return text, nil
	}

	return cutContext(text, budget), nil
}

func shrinkFirstUser(messages []Message, fits func([]Message) bool) []Message {
	index := -1

	for i, message := range messages {
		if message.Role != "agent" {
			index = i
			break
		}
	}

	if index < 0 {
		return messages
	}

	out := append([]Message(nil), messages...)
	out[index].Body = shrinkBody(out[index].Body, func(body string) bool {
		out[index].Body = body
		return fits(out)
	})

	return out
}

func shrinkBody(body string, fits func(string) bool) string {
	if fits(body) {
		return body
	}

	runes := []rune(body)
	lo, hi := 0, len(runes)
	best := -1

	for lo <= hi {
		mid := (lo + hi) / 2

		candidate := string(runes[:mid]) + contextCutNote
		if fits(candidate) {
			best = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}

	if best < 0 {
		return contextCutNote
	}

	return string(runes[:best]) + contextCutNote
}

func cutContext(text string, maxTokens int) string {
	if maxTokens <= 0 || inference.TokenCount(text) <= maxTokens {
		return text
	}

	keep := maxTokens*4 - utf8.RuneCountInString(contextCutNote)
	if keep < 0 {
		keep = 0
	}

	runes := []rune(text)
	if keep > len(runes) {
		keep = len(runes)
	}

	return string(runes[:keep]) + contextCutNote
}
