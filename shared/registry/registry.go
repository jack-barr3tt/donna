// Package registry reads MCP server metadata from the mcp.tc catalogue.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultURL is the mcp.tc catalogue.
	DefaultURL = "https://mcp.tc"

	userAgent     = "Donna (+https://github.com/jack-barr3tt/donna)"
	homeLimit     = 6
	maxSearchPage = 40
	maxBody       = 8 << 20
	httpTimeout   = 20 * time.Second
	indexTTL      = 5 * time.Minute
	markdownTTL   = time.Minute
	listingTTL    = 10 * time.Minute
)

var (
	// ErrInvalid means the list or lookup request is not valid.
	ErrInvalid = errors.New("invalid registry request")
	// ErrNotFound means the registry has no matching server.
	ErrNotFound = errors.New("registry server not found")
	// ErrUnavailable means the registry could not be reached or returned an error.
	ErrUnavailable = errors.New("registry unavailable")
)

// Client calls one mcp.tc base URL and caches catalogue responses.
type Client struct {
	baseURL    string
	httpClient *http.Client
	mu         sync.Mutex
	cache      map[string]cacheEntry
}

type cacheEntry struct {
	body    []byte
	etag    string
	expires time.Time
}

// Home is every category with its most popular servers.
type Home struct {
	Categories []Category
}

// Category is one mcp.tc category and the servers shown for it.
type Category struct {
	Slug    string
	Name    string
	Servers []Server
	Total   int
}

// Server is one catalogue listing after Donna classifies how it can be added.
type Server struct {
	Name        string
	Title       string
	Description string
	Category    string
	ListingURL  string
	IconURL     string
	Remotes     []Remote
	Local       *Local
	Installable bool
	Reason      string
}

// Local is the command used to start a local MCP server.
type Local struct {
	Command     string
	Args        []string
	Env         []LocalEnv
	Installable bool
	Reason      string
}

// LocalEnv is one environment variable declared for a local server.
type LocalEnv struct {
	Name        string
	Description string
	Required    bool
	Secret      bool
	Placeholder string
}

// Remote is one published remote endpoint.
type Remote struct {
	Type        string
	URL         string
	Variables   []Variable
	Headers     []Header
	Installable bool
	Reason      string
	Bearer      bool
	BearerHint  string
}

// Variable is a value the user fills into a remote URL.
type Variable struct {
	Name        string
	Description string
	Required    bool
	Secret      bool
	Default     string
	Placeholder string
	Choices     []string
}

// Header is one HTTP header declared on a remote.
type Header struct {
	Name        string
	Description string
	Required    bool
	Secret      bool
	Value       string
}

type indexRow struct {
	Slug     string `json:"s"`
	Name     string `json:"n"`
	Tagline  string `json:"t"`
	Category string `json:"c"`
	Kind     string `json:"k"`
	Auth     string `json:"a"`
	Icon     string `json:"i"`
}

type listingJSON struct {
	Slug           string       `json:"slug"`
	Name           string       `json:"name"`
	Tagline        string       `json:"tagline"`
	Homepage       string       `json:"homepage"`
	Category       string       `json:"category"`
	Kind           string       `json:"kind"`
	Transport      string       `json:"transport"`
	Auth           string       `json:"auth"`
	Endpoint       string       `json:"endpoint"`
	Icon           string       `json:"icon"`
	Link           string       `json:"link"`
	InstallCommand string       `json:"install_command"`
	Package        *packageJSON `json:"package"`
	Add            []addJSON    `json:"add"`
}

// New returns a client for baseURL. An empty baseURL uses DefaultURL.
func New(baseURL string) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultURL
	}

	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: httpTimeout,
		},
		cache: map[string]cacheEntry{},
	}
}

// Home returns each category with its six most popular servers.
func (c *Client) Home(ctx context.Context) (Home, error) {
	index, err := c.index(ctx)
	if err != nil {
		return Home{}, err
	}

	nav, err := c.markdown(ctx, "/directory.md?sort=popular")
	if err != nil {
		return Home{}, err
	}

	cats := parseCategories(nav)
	if len(cats) == 0 {
		return Home{}, fmt.Errorf("%w: catalogue has no categories", ErrUnavailable)
	}

	out := Home{Categories: make([]Category, len(cats))}
	errCh := make(chan error, len(cats))

	var wg sync.WaitGroup
	for i, cat := range cats {
		wg.Add(1)
		go func() {
			defer wg.Done()

			servers, listErr := c.categoryServers(ctx, cat.Slug, index)
			if listErr != nil {
				errCh <- listErr
				return
			}

			servers = installableServers(servers)
			total := len(servers)

			if len(servers) > homeLimit {
				servers = servers[:homeLimit]
			}

			out.Categories[i] = Category{Slug: cat.Slug, Name: cat.Name, Servers: servers, Total: total}
		}()
	}

	wg.Wait()
	close(errCh)

	for listErr := range errCh {
		if listErr != nil {
			return Home{}, listErr
		}
	}

	kept := make([]Category, 0, len(out.Categories))
	for _, category := range out.Categories {
		if len(category.Servers) == 0 {
			continue
		}

		kept = append(kept, category)
	}

	out.Categories = kept

	return out, nil
}

// Category returns every server in slug, popularity order.
func (c *Client) Category(ctx context.Context, slug string) (Category, error) {
	slug = strings.TrimSpace(slug)
	if !validSlug(slug) {
		return Category{}, fmt.Errorf("%w: category is required", ErrInvalid)
	}

	index, err := c.index(ctx)
	if err != nil {
		return Category{}, err
	}

	nav, err := c.markdown(ctx, "/directory.md?sort=popular")
	if err != nil {
		return Category{}, err
	}

	name := slug
	found := false

	for _, cat := range parseCategories(nav) {
		if cat.Slug == slug {
			name = cat.Name
			found = true

			break
		}
	}

	if !found {
		return Category{}, ErrNotFound
	}

	servers, err := c.categoryServers(ctx, slug, index)
	if err != nil {
		return Category{}, err
	}

	servers = installableServers(servers)

	return Category{Slug: slug, Name: name, Servers: servers, Total: len(servers)}, nil
}

// Search returns matching servers in popularity order.
func (c *Client) Search(ctx context.Context, query string) ([]Server, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("%w: search is required", ErrInvalid)
	}

	index, err := c.index(ctx)
	if err != nil {
		return nil, err
	}

	path := "/directory.md?q=" + url.QueryEscape(query) + "&sort=popular"

	var slugs []string

	seen := map[string]struct{}{}

	for page := 1; page <= maxSearchPage; page++ {
		body, mdErr := c.markdown(ctx, path)
		if mdErr != nil {
			return nil, mdErr
		}

		for _, slug := range parseListingSlugs(body) {
			if _, ok := seen[slug]; ok {
				continue
			}

			seen[slug] = struct{}{}
			slugs = append(slugs, slug)
		}

		next := nextPagePath(body)
		if next == "" {
			break
		}

		path = next
	}

	return c.serversFromSlugs(ctx, slugs, index), nil
}

// Listing returns one catalogue listing, including the vendor endpoint.
func (c *Client) Listing(ctx context.Context, slug string) (Server, error) {
	slug = strings.TrimSpace(slug)
	if !validSlug(slug) {
		return Server{}, fmt.Errorf("%w: slug is required", ErrInvalid)
	}

	body, err := c.get(ctx, "/i/"+url.PathEscape(slug)+".json", "application/json", listingTTL)
	if err != nil {
		return Server{}, err
	}

	var raw listingJSON
	if err := json.Unmarshal(body, &raw); err != nil {
		return Server{}, fmt.Errorf("%w: decode listing: %w", ErrUnavailable, err)
	}

	if strings.TrimSpace(raw.Slug) == "" {
		raw.Slug = slug
	}

	return classifyListing(c.baseURL, raw), nil
}

func (c *Client) categoryServers(ctx context.Context, slug string, index map[string]indexRow) ([]Server, error) {
	body, err := c.markdown(ctx, "/c/"+url.PathEscape(slug)+".md?sort=popular")
	if err != nil {
		return nil, err
	}

	return c.serversFromSlugs(ctx, parseListingSlugs(body), index), nil
}

func installableServers(servers []Server) []Server {
	out := make([]Server, 0, len(servers))
	for _, server := range servers {
		if server.Installable {
			out = append(out, server)
		}
	}

	return out
}

func (c *Client) serversFromSlugs(ctx context.Context, slugs []string, index map[string]indexRow) []Server {
	out := make([]Server, len(slugs))

	var wg sync.WaitGroup
	for i, slug := range slugs {
		wg.Add(1)
		go func() {
			defer wg.Done()

			row, ok := index[slug]
			if !ok {
				row = indexRow{Slug: slug, Name: slug}
			}

			if strings.EqualFold(row.Kind, "local") {
				listing, err := c.Listing(ctx, slug)
				if err != nil {
					server := classifyIndex(c.baseURL, row)
					server.Installable = false
					server.Reason = "This listing has no local command Donna can run."
					out[i] = server

					return
				}

				out[i] = listing

				return
			}

			out[i] = classifyIndex(c.baseURL, row)
		}()
	}

	wg.Wait()

	kept := make([]Server, 0, len(out))
	for _, server := range out {
		if server.Name == "" {
			continue
		}

		kept = append(kept, server)
	}

	return kept
}

func (c *Client) index(ctx context.Context) (map[string]indexRow, error) {
	body, err := c.get(ctx, "/api/index.json", "application/json", indexTTL)
	if err != nil {
		return nil, err
	}

	var rows []indexRow
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("%w: decode catalogue index: %w", ErrUnavailable, err)
	}

	out := make(map[string]indexRow, len(rows))
	for _, row := range rows {
		slug := strings.TrimSpace(row.Slug)
		if slug == "" {
			continue
		}

		out[slug] = row
	}

	return out, nil
}

func (c *Client) markdown(ctx context.Context, path string) (string, error) {
	body, err := c.get(ctx, path, "text/markdown", markdownTTL)
	if err != nil {
		return "", err
	}

	return string(body), nil
}

func (c *Client) get(ctx context.Context, path, accept string, fallbackTTL time.Duration) ([]byte, error) {
	key := path
	now := time.Now()

	c.mu.Lock()
	entry, cached := c.cache[key]
	c.mu.Unlock()

	if cached && now.Before(entry.expires) {
		return entry.body, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", userAgent)

	if cached && entry.etag != "" {
		req.Header.Set("If-None-Match", entry.etag)
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	defer func() { _ = res.Body.Close() }()

	if res.StatusCode == http.StatusNotModified && cached {
		ttl := cacheTTL(res.Header.Get("Cache-Control"), fallbackTTL)
		c.store(key, cacheEntry{body: entry.body, etag: entry.etag, expires: now.Add(ttl)})

		return entry.body, nil
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	if len(body) > maxBody {
		return nil, fmt.Errorf("%w: response is too large", ErrUnavailable)
	}

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, ErrNotFound
	default:
		return nil, fmt.Errorf("%w: registry returned %d", ErrUnavailable, res.StatusCode)
	}

	etag := res.Header.Get("ETag")
	ttl := cacheTTL(res.Header.Get("Cache-Control"), fallbackTTL)
	c.store(key, cacheEntry{body: body, etag: etag, expires: now.Add(ttl)})

	return body, nil
}

func (c *Client) store(key string, entry cacheEntry) {
	c.mu.Lock()
	c.cache[key] = entry
	c.mu.Unlock()
}

func cacheTTL(header string, fallback time.Duration) time.Duration {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(strings.ToLower(part), "max-age=") {
			continue
		}

		seconds, err := strconv.Atoi(strings.TrimSpace(part[len("max-age="):]))
		if err != nil || seconds < 0 {
			continue
		}

		return time.Duration(seconds) * time.Second
	}

	return fallback
}

func validSlug(slug string) bool {
	if slug == "" {
		return false
	}

	for i, r := range slug {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '-' && i > 0 && i < len(slug)-1:
		default:
			return false
		}
	}

	return true
}
