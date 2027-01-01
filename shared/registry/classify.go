package registry

import (
	"net/url"
	"strings"
)

const streamableHTTP = "streamable-http"

func classifyIndex(baseURL string, row indexRow) Server {
	out := Server{
		Name:        row.Slug,
		Title:       row.Name,
		Description: row.Tagline,
		Category:    row.Category,
		ListingURL:  listingURL(baseURL, row.Slug),
		IconURL:     absoluteIcon(baseURL, row.Icon),
		Remotes:     []Remote{},
	}

	if strings.EqualFold(row.Kind, "local") {
		out.Installable = true
		return out
	}

	if strings.EqualFold(row.Kind, "remote") {
		out.Installable = true
		return out
	}

	out.Reason = "This listing has no remote HTTP URL."

	return out
}

func classifyListing(baseURL string, raw listingJSON) Server {
	out := Server{
		Name:        raw.Slug,
		Title:       raw.Name,
		Description: raw.Tagline,
		Category:    raw.Category,
		ListingURL:  listingURL(baseURL, raw.Slug),
		IconURL:     absoluteIcon(baseURL, raw.Icon),
		Remotes:     []Remote{},
	}
	if strings.TrimSpace(raw.Link) != "" {
		out.ListingURL = raw.Link
	}

	if strings.EqualFold(raw.Kind, "local") || strings.EqualFold(raw.Transport, "stdio") {
		local := classifyLocal(raw)
		out.Local = &local
		out.Installable = local.Installable
		out.Reason = local.Reason

		return out
	}

	remote := classifyRemote(raw)
	out.Remotes = append(out.Remotes, remote)
	out.Installable = remote.Installable
	out.Reason = remote.Reason

	return out
}

func classifyRemote(raw listingJSON) Remote {
	out := Remote{
		Type:      raw.Transport,
		URL:       strings.TrimSpace(raw.Endpoint),
		Variables: []Variable{},
		Headers:   []Header{},
	}

	if strings.EqualFold(raw.Kind, "local") {
		out.Reason = "This listing is a local server."
		return out
	}

	if raw.Transport != streamableHTTP && raw.Transport != "sse" {
		out.Reason = "This remote does not use streamable HTTP or SSE."
		return out
	}

	if out.URL == "" {
		out.Reason = "This remote has no URL."
		return out
	}

	if !urlInstallable(out.URL) {
		out.Reason = "This remote URL is not an HTTP URL Donna can use."
		return out
	}

	out.Installable = true
	if strings.EqualFold(raw.Auth, "api_key") {
		out.Bearer = true
		out.BearerHint = "API key"
	}

	return out
}

func listingURL(baseURL, slug string) string {
	return strings.TrimRight(baseURL, "/") + "/i/" + slug
}

func absoluteIcon(baseURL, icon string) string {
	icon = strings.TrimSpace(icon)
	if icon == "" {
		return ""
	}

	parsed, err := url.Parse(icon)
	if err == nil && parsed.Scheme != "" && parsed.Host != "" {
		if parsed.Scheme != "https" && parsed.Scheme != "http" {
			return ""
		}

		return icon
	}

	if strings.HasPrefix(icon, "/") {
		return strings.TrimRight(baseURL, "/") + icon
	}

	return ""
}

func urlInstallable(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}

	return parsed.Host != ""
}
