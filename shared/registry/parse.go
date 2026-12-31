package registry

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	categoryLink = regexp.MustCompile(`^- \[([^\]]+)\]\(([^)]+/c/([a-z0-9][a-z0-9-]*))\)`)
	listingLink  = regexp.MustCompile(`^- \[([^\]]+)\]\(([^)]+/i/([a-z0-9][a-z0-9-]*))\)`)
	nextLink     = regexp.MustCompile(`\[Next\]\(([^)]+)\)`)
	countSuffix  = regexp.MustCompile(`\s+\d+$`)
)

type categoryNav struct {
	Slug string
	Name string
}

func parseCategories(markdown string) []categoryNav {
	var out []categoryNav

	seen := map[string]struct{}{}
	inCategory := false

	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			inCategory = strings.EqualFold(strings.TrimSpace(trimmed[3:]), "Category")
			continue
		}

		if !inCategory {
			continue
		}

		match := categoryLink.FindStringSubmatch(trimmed)
		if match == nil {
			continue
		}

		slug := match[3]
		if _, ok := seen[slug]; ok {
			continue
		}

		seen[slug] = struct{}{}

		name := strings.TrimSpace(countSuffix.ReplaceAllString(match[1], ""))
		if name == "" {
			name = slug
		}

		out = append(out, categoryNav{Slug: slug, Name: name})
	}

	return out
}

func parseListingSlugs(markdown string) []string {
	var out []string

	seen := map[string]struct{}{}
	inResults := false
	sawResults := false

	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			heading := strings.TrimSpace(trimmed[3:])

			inResults = strings.EqualFold(heading, "Results")
			if inResults {
				sawResults = true
			}

			continue
		}

		if sawResults && !inResults {
			continue
		}

		match := listingLink.FindStringSubmatch(trimmed)
		if match == nil {
			continue
		}

		slug := match[3]
		if _, ok := seen[slug]; ok {
			continue
		}

		seen[slug] = struct{}{}
		out = append(out, slug)
	}

	return out
}

func nextPagePath(markdown string) string {
	match := nextLink.FindStringSubmatch(markdown)
	if match == nil {
		return ""
	}

	parsed, err := url.Parse(strings.TrimSpace(match[1]))
	if err != nil {
		return ""
	}

	path := parsed.Path
	if path == "" {
		return ""
	}

	if !strings.HasSuffix(path, ".md") {
		path += ".md"
	}

	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}

	return path
}
